package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	defaultMaxMemoryBytes = 16 << 20
	defaultMaxRemoteBytes = 25 << 20
	defaultMaxConcurrency = 2
	defaultHTTPTimeout    = 15 * time.Second
	defaultUserAgent      = "Miora/1.0 (+https://github.com/miora)"
)

// Options configures a Loader. Zero values take sensible defaults.
type Options struct {
	HTTPClient       *http.Client
	CacheDir         string
	DisableDiskCache bool
	MaxMemoryBytes   int64
	MaxDiskBytes     int64
	MaxRemoteBytes   int64
	MaxSide          int
	MaxConcurrency   int
}

type memEntry struct {
	src        ui.ImageSource
	bytes      int64
	usedSeq    uint64
	modTimeNS  int64
	fileSize   int64
	hasFileSig bool
}

type inflightCall struct {
	done chan struct{}
	src  ui.ImageSource
	err  error
}

// Loader loads and caches local, data-URI, and remote HTTP(S) images for Markdown rendering.
type Loader struct {
	client    *http.Client
	disk      *diskCache
	maxMemory int64
	maxRemote int64
	maxSide   int
	sem       chan struct{}
	mu       sync.Mutex
	mem      map[string]*memEntry
	memBytes int64
	useSeq   uint64
	clearGen uint64 // Clear 后递增，阻止已取消或过期的在途解码结果回填内存缓存
	inflight map[string]*inflightCall
}

func NewLoader(opts Options) *Loader {
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: defaultHTTPTimeout,
			CheckRedirect: func(_ *http.Request, via []*http.Request) error {
				if len(via) >= 8 {
					return errors.New("too many redirects")
				}
				return nil
			},
		}
	}
	cacheDir := opts.CacheDir
	if cacheDir == "" && !opts.DisableDiskCache {
		cacheDir = DefaultCacheDir()
	}
	var disk *diskCache
	if !opts.DisableDiskCache && cacheDir != "" {
		disk = newDiskCache(cacheDir, opts.MaxDiskBytes)
	}
	maxMem := opts.MaxMemoryBytes
	if maxMem <= 0 {
		maxMem = defaultMaxMemoryBytes
	}
	maxRemote := opts.MaxRemoteBytes
	if maxRemote <= 0 {
		maxRemote = defaultMaxRemoteBytes
	}
	maxSide := opts.MaxSide
	if maxSide <= 0 {
		maxSide = defaultMaxSide
	}
	conc := opts.MaxConcurrency
	if conc <= 0 {
		conc = defaultMaxConcurrency
	}
	return &Loader{
		client:    client,
		disk:      disk,
		maxMemory: maxMem,
		maxRemote: maxRemote,
		maxSide:   maxSide,
		sem:       make(chan struct{}, conc),
		mem:       make(map[string]*memEntry),
		inflight:  make(map[string]*inflightCall),
	}
}

func (l *Loader) MarkdownLoader(baseDir string) func(url string) (ui.ImageSource, error) {
	return func(rawURL string) (ui.ImageSource, error) {
		return l.Load(context.Background(), baseDir, rawURL)
	}
}

// Peek 同步返回缓存图片；本地文件会校验 mtime 与大小。
func (l *Loader) Peek(baseDir, rawURL string) (ui.ImageSource, bool) {
	kind, norm := Classify(rawURL)
	switch kind {
	case KindRemote:
		return l.getMem("remote:"+norm, false, 0, 0)
	case KindData:
		return l.getMem(dataKey(norm), false, 0, 0)
	case KindLocal:
		for _, p := range ResolveLocalPaths(baseDir, norm) {
			info, err := os.Stat(p)
			if err != nil || info.IsDir() {
				continue
			}
			if src, ok := l.getMem("local:"+p, true, info.ModTime().UnixNano(), info.Size()); ok {
				return src, true
			}
			return nil, false
		}
		return nil, false
	default:
		return nil, false
	}
}

// Load 解析、读取并解码图片；失败时返回无类型 nil。
func (l *Loader) Load(ctx context.Context, baseDir, rawURL string) (ui.ImageSource, error) {
	kind, norm := Classify(rawURL)
	switch kind {
	case KindLocal:
		return l.loadLocal(ctx, baseDir, norm)
	case KindData:
		return l.loadData(ctx, norm)
	case KindRemote:
		return l.loadRemote(ctx, norm)
	default:
		return nil, fmt.Errorf("unsupported image URL %q", rawURL)
	}
}

func (l *Loader) loadLocal(ctx context.Context, baseDir, raw string) (ui.ImageSource, error) {
	candidates := ResolveLocalPaths(baseDir, raw)
	var (
		chosen string
		info   os.FileInfo
	)
	for _, p := range candidates {
		st, err := os.Stat(p)
		if err == nil && !st.IsDir() {
			chosen, info = p, st
			break
		}
	}
	if chosen == "" {
		return nil, os.ErrNotExist
	}

	key := "local:" + chosen
	modNS, size := info.ModTime().UnixNano(), info.Size()
	if src, ok := l.getMem(key, true, modNS, size); ok {
		return src, nil
	}
	gen := l.currentClearGen()

	select {
	case l.sem <- struct{}{}:
		defer func() { <-l.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if src, ok := l.getMem(key, true, modNS, size); ok {
		return src, nil
	}

	data, err := os.ReadFile(chosen)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	src, memSize, err := Decode(data, "", filepath.Ext(chosen), l.maxSide)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	l.putMemIfCurrent(key, gen, &memEntry{
		src:        src,
		bytes:      memSize,
		modTimeNS:  modNS,
		fileSize:   size,
		hasFileSig: true,
	})
	return src, nil
}

func (l *Loader) loadData(ctx context.Context, raw string) (ui.ImageSource, error) {
	key := dataKey(raw)
	if src, ok := l.getMem(key, false, 0, 0); ok {
		return src, nil
	}
	gen := l.currentClearGen()
	select {
	case l.sem <- struct{}{}:
		defer func() { <-l.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if src, ok := l.getMem(key, false, 0, 0); ok {
		return src, nil
	}
	src, memSize, err := DecodeDataURI(raw, l.maxSide)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	l.putMemIfCurrent(key, gen, &memEntry{src: src, bytes: memSize})
	return src, nil
}

func (l *Loader) loadRemote(ctx context.Context, rawURL string) (ui.ImageSource, error) {
	key := "remote:" + rawURL
	if src, ok := l.getMem(key, false, 0, 0); ok {
		return src, nil
	}

	l.mu.Lock()
	if call, ok := l.inflight[key]; ok {
		l.mu.Unlock()
		select {
		case <-call.done:
			return call.src, call.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	call := &inflightCall{done: make(chan struct{})}
	l.inflight[key] = call
	l.mu.Unlock()

	src, err := l.fetchRemote(ctx, rawURL, key)

	l.mu.Lock()
	call.src, call.err = src, err
	delete(l.inflight, key)
	close(call.done)
	l.mu.Unlock()

	return src, err
}

func (l *Loader) fetchRemote(ctx context.Context, rawURL, memKey string) (ui.ImageSource, error) {
	hintExt := urlPathExt(rawURL)
	gen := l.currentClearGen()

	select {
	case l.sem <- struct{}{}:
		defer func() { <-l.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// Try persistent disk cache first for instant offline/restart display.
	if data, meta, ok := l.disk.get(rawURL); ok {
		if src, memSize, err := Decode(data, meta.ContentType, hintExt, l.maxSide); err == nil {
			l.putMemIfCurrent(memKey, gen, &memEntry{src: src, bytes: memSize})
			return src, nil
		}
		l.disk.remove(rawURL)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/gif,image/svg+xml,image/*;q=0.8,*/*;q=0.5")

	resp, err := l.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, l.maxRemote+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > l.maxRemote {
		return nil, fmt.Errorf("remote image exceeds %d bytes", l.maxRemote)
	}

	contentType := resp.Header.Get("Content-Type")
	src, memSize, err := Decode(data, contentType, hintExt, l.maxSide)
	if err != nil {
		return nil, err
	}

	l.disk.put(rawURL, data, diskMeta{ContentType: contentType, CachedAt: time.Now()})
	l.putMemIfCurrent(memKey, gen, &memEntry{src: src, bytes: memSize})
	return src, nil
}

// Clear 释放全部已解码图片的内存缓存，不影响持久化磁盘缓存
func (l *Loader) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clearGen++
	clear(l.mem)
	l.memBytes = 0
}

func (l *Loader) currentClearGen() uint64 {
	l.mu.Lock()
	gen := l.clearGen
	l.mu.Unlock()
	return gen
}

func (l *Loader) putMemIfCurrent(key string, gen uint64, e *memEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.clearGen != gen {
		return
	}
	l.putMemLocked(key, e)
}

func (l *Loader) getMem(key string, checkFile bool, modNS, size int64) (ui.ImageSource, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.mem[key]
	if !ok {
		return nil, false
	}
	if checkFile && (!e.hasFileSig || e.modTimeNS != modNS || e.fileSize != size) {
		l.memBytes -= e.bytes
		delete(l.mem, key)
		return nil, false
	}
	l.useSeq++
	e.usedSeq = l.useSeq
	return e.src, true
}

func (l *Loader) putMemLocked(key string, e *memEntry) {
	if old, ok := l.mem[key]; ok {
		l.memBytes -= old.bytes
	}
	l.useSeq++
	e.usedSeq = l.useSeq
	l.mem[key] = e
	l.memBytes += e.bytes

	for l.memBytes > l.maxMemory && len(l.mem) > 1 {
		var oldestKey string
		var oldestSeq uint64
		for k, item := range l.mem {
			if k == key {
				continue
			}
			if oldestKey == "" || item.usedSeq < oldestSeq {
				oldestKey, oldestSeq = k, item.usedSeq
			}
		}
		if oldestKey == "" {
			break
		}
		l.memBytes -= l.mem[oldestKey].bytes
		delete(l.mem, oldestKey)
	}
}

func dataKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return "data:" + hex.EncodeToString(sum[:])
}

func urlPathExt(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return filepath.Ext(parsed.Path)
}
