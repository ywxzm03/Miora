package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type fakeUpdater struct {
	release   *UpdateRelease
	checkErr  error
	installFn func(ctx context.Context, rel *UpdateRelease, progress func(downloaded, total int64)) error
	relaunch  atomic.Int32
}

func (f *fakeUpdater) Check(_ context.Context, _ string) (*UpdateRelease, error) {
	return f.release, f.checkErr
}

func (f *fakeUpdater) Install(ctx context.Context, rel *UpdateRelease, onProgress func(downloaded, total int64)) error {
	if f.installFn != nil {
		return f.installFn(ctx, rel, onProgress)
	}
	return nil
}

func (f *fakeUpdater) Relaunch() {
	f.relaunch.Add(1)
}

func TestAppVersionFormatting(t *testing.T) {
	if got := FormatDisplayVersion("0.1.0"); got != "v0.1.0" {
		t.Fatalf("FormatDisplayVersion(0.1.0) = %q", got)
	}
	if got := FormatDisplayVersion("v0.3.0"); got != "v0.3.0" {
		t.Fatalf("FormatDisplayVersion(v0.3.0) = %q", got)
	}
	if got := FormatDisplayVersion(""); got != "dev" {
		t.Fatalf("FormatDisplayVersion('') = %q", got)
	}
}

func TestCheckForUpdatesStates(t *testing.T) {
	drainUntil := func(t *testing.T, posted chan func(), cond func() bool) {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for !cond() {
			select {
			case fn := <-posted:
				fn()
			case <-deadline:
				t.Fatal("timed out waiting for update state")
			}
		}
	}

	t.Run("detects newer release and records last check time", func(t *testing.T) {
		posted := make(chan func(), 16)
		up := &fakeUpdater{
			release: &UpdateRelease{
				Version:    "v0.3.0",
				ReleaseURL: "https://github.com/ywxzm03/Miora/releases/tag/v0.3.0",
			},
		}
		a := New(Config{
			AppVersion: "0.1.0",
			Updater:    up,
			Post:       func(fn func()) { posted <- fn },
		})
		t.Cleanup(a.Shutdown)

		a.CheckForUpdates(true)
		drainUntil(t, posted, func() bool { return a.UpdateState.Peek().Phase == UpdateAvailable })

		st := a.UpdateState.Peek()
		if st.LatestVersion != "v0.3.0" || a.Settings.Peek().Updates.LastCheckUnix == 0 {
			t.Fatalf("unexpected state=%+v lastCheck=%d", st, a.Settings.Peek().Updates.LastCheckUnix)
		}
	})

	t.Run("auto downloads self-applicable update to ready-to-restart", func(t *testing.T) {
		posted := make(chan func(), 32)
		up := &fakeUpdater{
			release: &UpdateRelease{
				Version:      "0.3.0",
				CanSelfApply: true,
			},
			installFn: func(_ context.Context, _ *UpdateRelease, progress func(downloaded, total int64)) error {
				progress(50, 100)
				progress(100, 100)
				return nil
			},
		}
		a := New(Config{
			AppVersion: "0.1.0",
			Updater:    up,
			Post:       func(fn func()) { posted <- fn },
		})
		t.Cleanup(a.Shutdown)

		a.CheckForUpdates(true)
		drainUntil(t, posted, func() bool { return a.UpdateState.Peek().Phase == UpdateReadyToRestart })

		a.RelaunchForUpdate()
		if up.relaunch.Load() != 1 {
			t.Fatalf("relaunch count = %d, want 1", up.relaunch.Load())
		}
	})

	t.Run("reports error instead of false up-to-date", func(t *testing.T) {
		posted := make(chan func(), 16)
		up := &fakeUpdater{checkErr: errors.New("network unreachable")}
		a := New(Config{
			AppVersion: "0.1.0",
			Updater:    up,
			Post:       func(fn func()) { posted <- fn },
		})
		t.Cleanup(a.Shutdown)

		a.CheckForUpdates(true)
		drainUntil(t, posted, func() bool { return a.UpdateState.Peek().Phase == UpdateError })

		if a.StatusMessage.Peek() == "当前已是最新版本" {
			t.Fatalf("must not report up-to-date on error: %q", a.StatusMessage.Peek())
		}
	})
}
