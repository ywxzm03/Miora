package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/image/bmp"

	"github.com/egoist/mygo/ui"
)

func encodePNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestClassifyAndResolveLocalPaths(t *testing.T) {
	if k, norm := Classify("https://example.com/a.png"); k != KindRemote || norm != "https://example.com/a.png" {
		t.Fatalf("https: got (%v, %q)", k, norm)
	}
	if k, norm := Classify("//cdn.example.com/a.png"); k != KindRemote || norm != "https://cdn.example.com/a.png" {
		t.Fatalf("protocol-relative: got (%v, %q)", k, norm)
	}
	if k, _ := Classify("data:image/png;base64,abc"); k != KindData {
		t.Fatalf("data URI: got %v", k)
	}
	if k, _ := Classify("file:///tmp/a.png"); k != KindLocal {
		t.Fatalf("file URI: got %v", k)
	}
	if k, _ := Classify(`C:\Users\demo\pic.png`); k != KindLocal {
		t.Fatalf("windows drive path: got %v", k)
	}
	if k, _ := Classify("javascript:alert(1)"); k != KindUnsupported {
		t.Fatalf("javascript URI: got %v", k)
	}

	base := filepath.Join(t.TempDir(), "notes")
	got := ResolveLocalPaths(base, "sub%20dir/my%20pic.png?raw=true#gh-light")
	wantFirst := filepath.Join(base, "sub dir", "my pic.png")
	if len(got) < 2 || got[0] != wantFirst {
		t.Fatalf("ResolveLocalPaths = %v, want first %q", got, wantFirst)
	}
	winRel := ResolveLocalPaths(base, `assets\diagram.png`)
	wantWinRel := filepath.Join(base, "assets", "diagram.png")
	if len(winRel) == 0 || winRel[0] != wantWinRel {
		t.Fatalf("backslash relative = %v, want %q", winRel, wantWinRel)
	}
}

func TestDecodeFormatsAndUntypedNilOnFailure(t *testing.T) {
	// WebP 1x1 lossless sample.
	webpBytes, err := base64.StdEncoding.DecodeString("UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA=")
	if err != nil {
		t.Fatal(err)
	}
	src, _, err := Decode(webpBytes, "image/webp", ".webp", 0)
	if err != nil || src == nil {
		t.Fatalf("Decode WebP failed: src=%v err=%v", src, err)
	}

	// BMP sample.
	var bmpBuf bytes.Buffer
	if err := bmp.Encode(&bmpBuf, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	src, _, err = Decode(bmpBuf.Bytes(), "", ".bmp", 0)
	if err != nil || src == nil {
		t.Fatalf("Decode BMP failed: src=%v err=%v", src, err)
	}

	// Data URI (base64 PNG & percent-encoded SVG).
	pngB64 := base64.StdEncoding.EncodeToString(encodePNG(t, 4, 4, color.RGBA{255, 0, 0, 255}))
	src, _, err = DecodeDataURI("data:image/png;base64,"+pngB64, 0)
	if err != nil || src == nil {
		t.Fatalf("DecodeDataURI PNG failed: src=%v err=%v", src, err)
	}
	src, _, err = DecodeDataURI(`data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20width%3D%2210%22%20height%3D%2210%22%3E%3C%2Fsvg%3E`, 0)
	if err != nil || src == nil {
		t.Fatalf("DecodeDataURI SVG failed: src=%v err=%v", src, err)
	}

	// Corrupt bytes MUST return an untyped nil ui.ImageSource so mygo never panics on nil *Bitmap.
	badSrc, _, err := Decode([]byte("not an image"), "image/png", ".png", 0)
	if err == nil {
		t.Fatalf("expected error for corrupt image")
	}
	if badSrc != nil {
		t.Fatalf("expected untyped nil ImageSource on decode error, got %T", badSrc)
	}
}

func TestLoaderLocalAndDiskInvalidation(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub dir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	imgPath := filepath.Join(sub, "photo 1.png")
	if err := os.WriteFile(imgPath, encodePNG(t, 12, 8, color.RGBA{10, 20, 30, 255}), 0o644); err != nil {
		t.Fatal(err)
	}

	loader := NewLoader(Options{DisableDiskCache: true})
	src, err := loader.Load(context.Background(), dir, "sub%20dir/photo%201.png?v=1#light")
	if err != nil {
		t.Fatalf("load encoded local image: %v", err)
	}
	bmp1, ok := src.(*ui.Bitmap)
	if !ok {
		t.Fatalf("got %T, want *ui.Bitmap", src)
	}
	if w, h := bmp1.Size(); w != 12 || h != 8 {
		t.Fatalf("size = %dx%d, want 12x8", w, h)
	}

	// file:// URI loads the same file.
	fileURL := "file://" + filepath.ToSlash(imgPath)
	if _, err := loader.Load(context.Background(), dir, fileURL); err != nil {
		t.Fatalf("load file:// image: %v", err)
	}

	// Replacing file on disk with different dimensions invalidates cached entry.
	newData := encodePNG(t, 24, 16, color.RGBA{200, 100, 50, 255})
	if err := os.WriteFile(imgPath, newData, 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(imgPath, future, future)

	if _, ok := loader.Peek(dir, "sub%20dir/photo%201.png"); ok {
		t.Fatalf("expected Peek to miss after file modification")
	}
	src2, err := loader.Load(context.Background(), dir, "sub%20dir/photo%201.png")
	if err != nil {
		t.Fatalf("reload modified image: %v", err)
	}
	if w, h := src2.(*ui.Bitmap).Size(); w != 24 || h != 16 {
		t.Fatalf("reloaded size = %dx%d, want 24x16", w, h)
	}
}

func TestLoaderRemoteSingleflightMemoryAndDiskCache(t *testing.T) {
	pngBytes := encodePNG(t, 32, 16, color.RGBA{52, 211, 153, 255})
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="20"><rect width="80" height="20" fill="#2563EB"/></svg>`)

	var pngHits atomic.Int32
	gate := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hero.png":
			pngHits.Add(1)
			<-gate
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		case "/badge":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write(svgBytes)
		default:
			http.NotFound(w, r)
		}
	}))

	cacheDir := t.TempDir()
	loader := NewLoader(Options{CacheDir: cacheDir})

	// Concurrent loads for the same remote URL must coalesce into a single HTTP request.
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range 4 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = loader.Load(context.Background(), "", srv.URL+"/hero.png")
		}(i)
	}
	time.Sleep(25 * time.Millisecond)
	close(gate)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent load %d failed: %v", i, err)
		}
	}
	if got := pngHits.Load(); got != 1 {
		t.Fatalf("HTTP hits = %d, want 1 (singleflight dedup)", got)
	}

	// Memory cache Peek hits immediately.
	if src, ok := loader.Peek("", srv.URL+"/hero.png"); !ok || src == nil {
		t.Fatalf("expected memory cache hit on Peek")
	}

	// Extensionless SVG served with Content-Type: image/svg+xml decodes cleanly.
	badgeSrc, err := loader.Load(context.Background(), "", srv.URL+"/badge")
	if err != nil {
		t.Fatalf("load remote extensionless svg: %v", err)
	}
	if _, ok := badgeSrc.(*ui.SVG); !ok {
		t.Fatalf("badge decoded as %T, want *ui.SVG", badgeSrc)
	}

	// 404 returns untyped nil + error.
	badSrc, err := loader.Load(context.Background(), "", srv.URL+"/missing.png")
	if err == nil || badSrc != nil {
		t.Fatalf("404: got src=%v err=%v, want (nil, err)", badSrc, err)
	}

	// Close HTTP server: a fresh Loader with the same CacheDir still serves from persistent disk cache.
	srv.Close()
	loader2 := NewLoader(Options{CacheDir: cacheDir})
	cachedSrc, err := loader2.Load(context.Background(), "", srv.URL+"/hero.png")
	if err != nil || cachedSrc == nil {
		t.Fatalf("expected disk cache hit after server closed: src=%v err=%v", cachedSrc, err)
	}
}
