package media

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

const defaultMaxDiskBytes = 128 << 20

// DefaultCacheDir returns the cross-platform persistent directory for cached remote images.
func DefaultCacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "MDX", "images")
}

type diskMeta struct {
	ContentType string    `json:"contentType,omitempty"`
	CachedAt    time.Time `json:"cachedAt"`
}

type diskCache struct {
	dir          string
	maxBytes     int64
	mu           sync.Mutex
	pruneRunning bool
	pruneAgain   bool
}

func newDiskCache(dir string, maxBytes int64) *diskCache {
	if dir == "" {
		return nil
	}
	if maxBytes <= 0 {
		maxBytes = defaultMaxDiskBytes
	}
	return &diskCache{dir: dir, maxBytes: maxBytes}
}

func (c *diskCache) paths(url string) (bodyPath, metaPath string) {
	sum := sha256.Sum256([]byte(url))
	key := hex.EncodeToString(sum[:])
	return filepath.Join(c.dir, key+".bin"), filepath.Join(c.dir, key+".json")
}

func (c *diskCache) get(url string) ([]byte, diskMeta, bool) {
	if c == nil {
		return nil, diskMeta{}, false
	}
	bodyPath, metaPath := c.paths(url)
	data, err := os.ReadFile(bodyPath)
	if err != nil || len(data) == 0 {
		return nil, diskMeta{}, false
	}
	var meta diskMeta
	if raw, err := os.ReadFile(metaPath); err == nil {
		_ = json.Unmarshal(raw, &meta)
	}
	return data, meta, true
}

func (c *diskCache) put(url string, data []byte, meta diskMeta) {
	if c == nil || len(data) == 0 {
		return
	}
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return
	}
	bodyPath, metaPath := c.paths(url)
	if err := atomicWriteFile(bodyPath, data); err != nil {
		return
	}
	if raw, err := json.Marshal(meta); err == nil {
		_ = atomicWriteFile(metaPath, raw)
	}

	c.mu.Lock()
	if c.pruneRunning {
		c.pruneAgain = true
		c.mu.Unlock()
		return
	}
	c.pruneRunning = true
	c.mu.Unlock()
	go c.pruneLoop()
}

func (c *diskCache) remove(url string) {
	if c == nil {
		return
	}
	bodyPath, metaPath := c.paths(url)
	_ = os.Remove(bodyPath)
	_ = os.Remove(metaPath)
}

func (c *diskCache) pruneLoop() {
	for {
		c.prune()
		c.mu.Lock()
		if c.pruneAgain {
			c.pruneAgain = false
			c.mu.Unlock()
			continue
		}
		c.pruneRunning = false
		c.mu.Unlock()
		return
	}
}

func (c *diskCache) prune() {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	type item struct {
		path string
		mod  time.Time
		size int64
	}
	var files []item
	var total int64
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".bin" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, item{
			path: filepath.Join(c.dir, e.Name()),
			mod:  info.ModTime(),
			size: info.Size(),
		})
		total += info.Size()
	}
	if total <= c.maxBytes {
		return
	}
	slices.SortFunc(files, func(a, b item) int { return a.mod.Compare(b.mod) })
	target := c.maxBytes * 3 / 4
	for _, f := range files {
		if total <= target {
			break
		}
		_ = os.Remove(f.path)
		_ = os.Remove(f.path[:len(f.path)-4] + ".json")
		total -= f.size
	}
}

func atomicWriteFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "img-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
