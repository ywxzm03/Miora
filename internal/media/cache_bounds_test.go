package media

import (
	"context"
	"encoding/base64"
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUncachedImagesWaitForDecodePermitAndCancel(t *testing.T) {
	dir := t.TempDir()
	loader := NewLoader(Options{MaxConcurrency: 1, CacheDir: filepath.Join(dir, "cache")})
	data := encodePNG(t, 3, 3, color.RGBA{R: 255, A: 255})
	if err := os.WriteFile(filepath.Join(dir, "local.png"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	const remote = "https://example.com/cached.png"
	loader.disk.put(remote, data, diskMeta{ContentType: "image/png"})
	loader.sem <- struct{}{}
	t.Cleanup(func() { <-loader.sem })
	for _, fixture := range []struct{ name, url string }{
		{"local file", "local.png"},
		{"data URI", "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)},
		{"disk cache", remote},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() {
				_, err := loader.Load(ctx, dir, fixture.url)
				done <- err
			}()
			select {
			case err := <-done:
				t.Fatalf("image load bypassed an occupied permit: %v", err)
			case <-time.After(30 * time.Millisecond):
			}
			cancel()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("waiting load returned %v, want context.Canceled", err)
				}
			case <-time.After(time.Second):
				t.Fatal("waiting load did not observe cancellation")
			}
		})
	}
}

func TestDiskCachePrunesAgainAfterMoreWrites(t *testing.T) {
	const limit int64 = 64
	cache := newDiskCache(t.TempDir(), limit)
	size := func() int64 {
		t.Helper()
		entries, err := os.ReadDir(cache.dir)
		if err != nil {
			t.Fatal(err)
		}
		var total int64
		for _, e := range entries {
			if filepath.Ext(e.Name()) != ".bin" {
				continue
			}
			info, err := e.Info()
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			total += info.Size()
		}
		return total
	}
	awaitPrune := func(stage string) {
		t.Helper()
		for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
			if size() <= limit {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("cache %s is %d bytes, budget %d", stage, size(), limit)
	}
	cache.put("https://example.com/initial.png", make([]byte, limit+1), diskMeta{})
	awaitPrune("after initial write")
	cache.put("https://example.com/one.png", make([]byte, 40), diskMeta{})
	cache.put("https://example.com/two.png", make([]byte, 40), diskMeta{})
	awaitPrune("after later writes")
}
