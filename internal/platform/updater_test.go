package platform

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.3.0", "0.1.0", 1},
		{"0.1.1", "v0.1.0", 1},
		{"0.1.0", "v0.1.0", 0},
		{"0.1.0", "v0.3.0", -1},
		{"0.10.0", "0.2.0", 1},
		{"1.0.0-beta.10", "1.0.0-beta.2", 1},
		{"1.0.0", "1.0.0-beta.1", 1},
		{"v0.1.0", "", 1},
		{"", "", 0},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestUpdaterCheckGitHubRedirectAndFallback(t *testing.T) {
	t.Run("detects newer release via redirect", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/ywxzm03/Miora/releases/latest" {
				http.Redirect(w, r, "/ywxzm03/Miora/releases/tag/v0.3.0", http.StatusFound)
				return
			}
			http.NotFound(w, r)
		}))
		defer srv.Close()

		u := &Updater{repo: "ywxzm03/Miora", webBaseURL: srv.URL, apiBaseURL: srv.URL, transport: srv.Client().Transport}
		rel, err := u.Check(context.Background(), "0.1.0")
		if err != nil {
			t.Fatalf("Check failed: %v", err)
		}
		if rel == nil || rel.Version != "v0.3.0" || rel.ReleaseURL != srv.URL+"/ywxzm03/Miora/releases/tag/v0.3.0" {
			t.Fatalf("unexpected release: %+v", rel)
		}
	})

	t.Run("returns nil when already up to date", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/ywxzm03/Miora/releases/tag/v0.3.0", http.StatusFound)
		}))
		defer srv.Close()

		u := &Updater{repo: "ywxzm03/Miora", webBaseURL: srv.URL, apiBaseURL: srv.URL, transport: srv.Client().Transport}
		rel, err := u.Check(context.Background(), "0.3.0")
		if err != nil || rel != nil {
			t.Fatalf("Check = (%+v, %v), want (nil, nil)", rel, err)
		}
	})

	t.Run("falls back to API when redirect fails and propagates errors", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/repos/ywxzm03/Miora/releases/latest" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"tag_name":"v0.4.0","html_url":"https://github.com/ywxzm03/Miora/releases/tag/v0.4.0"}`))
				return
			}
			w.WriteHeader(http.StatusBadGateway)
		}))
		defer srv.Close()

		u := &Updater{repo: "ywxzm03/Miora", webBaseURL: srv.URL, apiBaseURL: srv.URL, transport: srv.Client().Transport}
		rel, err := u.Check(context.Background(), "0.1.0")
		if err != nil || rel == nil || rel.Version != "v0.4.0" {
			t.Fatalf("API fallback Check = (%+v, %v), want v0.4.0", rel, err)
		}

		errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer errSrv.Close()
		uErr := &Updater{repo: "ywxzm03/Miora", webBaseURL: errSrv.URL, apiBaseURL: errSrv.URL, transport: errSrv.Client().Transport}
		if rel, err := uErr.Check(context.Background(), "0.1.0"); err == nil || rel != nil {
			t.Fatalf("expected error on HTTP 503, got (%+v, %v)", rel, err)
		}
	})
}
