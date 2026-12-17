package platform

import (
	"context"
	"time"

	"github.com/egoist/mygo"

	"github.com/ywxzm03/Miora/internal/app"
)

type watchHandle struct {
	cancel context.CancelFunc
	w      *mygo.FileWatcher
}

func (h *watchHandle) Close() error {
	h.cancel()
	return h.w.Close()
}

// Watcher adapts MyGo's non-recursive file watcher to app.WatchService.
type Watcher struct{}

func (Watcher) WatchDir(dirPath string, onEvent func(app.WatchEvent)) (app.WatchHandle, error) {
	ctx, cancel := context.WithCancel(context.Background())
	w, err := mygo.WatchFiles(ctx, dirPath, mygo.FileWatchOptions{
		Recursive: false,
		HintsOnly: true,
		Debounce:  120 * time.Millisecond,
	})
	if err != nil {
		cancel()
		return nil, err
	}
	go func() {
		for {
			events, err := w.Next(ctx)
			if err != nil {
				return
			}
			if len(events) > 0 {
				onEvent(app.WatchEvent{DirPath: dirPath})
			}
		}
	}()
	return &watchHandle{cancel: cancel, w: w}, nil
}
