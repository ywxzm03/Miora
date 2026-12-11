package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/fileio"
	mdxui "mdx/internal/ui"
)

type mygoDialogs struct {
	mu  sync.RWMutex
	win *mygo.Window
}

func (d *mygoDialogs) setWindow(w *mygo.Window) {
	d.mu.Lock()
	d.win = w
	d.mu.Unlock()
}

func (d *mygoDialogs) window() *mygo.Window {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.win
}

func (d *mygoDialogs) OpenFiles(_ context.Context) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:   d.window(),
		Title:    "打开 Markdown 文件",
		Multiple: true,
		Filters: []mygo.FileFilter{
			{Name: "Markdown", Extensions: []string{"md", "markdown"}},
		},
	})
}

func (d *mygoDialogs) OpenFolder(_ context.Context) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    d.window(),
		Title:     "打开文件夹",
		Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (d *mygoDialogs) ConfirmUnsaved(_ context.Context, titles []string) (app.ConfirmChoice, error) {
	msg := fmt.Sprintf("是否保存对“%s”的更改？", titles[0])
	detail := "如果不保存，未保存的更改将会丢失。"
	if len(titles) > 1 {
		msg = fmt.Sprintf("有 %d 个文档包含未保存的更改，是否在关闭前保存？", len(titles))
		detail = strings.Join(titles, "、")
	}
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:             d.window(),
		Type:               mygo.MessageWarning,
		Title:              "未保存的更改",
		Message:            msg,
		Detail:             detail,
		Buttons:            []string{"保存", "不保存", "取消"},
		DefaultButton:      0,
		CancelButton:       2,
		DestructiveButtons: []int{1},
	})
	if err != nil {
		return app.ChoiceCancel, err
	}
	switch res.Button {
	case 0:
		return app.ChoiceSave, nil
	case 1:
		return app.ChoiceDiscard, nil
	default:
		return app.ChoiceCancel, nil
	}
}

func (d *mygoDialogs) ConfirmOverwrite(_ context.Context, title string) (app.ConfirmChoice, error) {
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:             d.window(),
		Type:               mygo.MessageWarning,
		Title:              "文件已在磁盘变更",
		Message:            fmt.Sprintf("“%s”已被其他程序修改，是否覆盖保存？", title),
		Detail:             "覆盖保存将替换磁盘上的外部修改。",
		Buttons:            []string{"覆盖保存", "取消"},
		DefaultButton:      1,
		CancelButton:       1,
		DestructiveButtons: []int{0},
	})
	if err != nil {
		return app.ChoiceCancel, err
	}
	if res.Button == 0 {
		return app.ChoiceSave, nil
	}
	return app.ChoiceCancel, nil
}

type mygoWatchHandle struct {
	cancel context.CancelFunc
	w      *mygo.FileWatcher
}

func (h *mygoWatchHandle) Close() error {
	h.cancel()
	return h.w.Close()
}

type mygoWatcher struct{}

func (mygoWatcher) WatchDir(dirPath string, onEvent func(app.WatchEvent)) (app.WatchHandle, error) {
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
	return &mygoWatchHandle{cancel: cancel, w: w}, nil
}

func buildMenu(a *app.App) *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "打开文件…", Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.OpenFilesDialog()
			}},
			{Label: "打开文件夹…", Accelerator: "CmdOrCtrl+Shift+O", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.OpenFolderDialog()
			}},
			mygo.Separator(),
			{Label: "保存", Accelerator: "CmdOrCtrl+S", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.SaveActiveTab()
			}},
			mygo.Separator(),
			{Label: "关闭标签页", Accelerator: "CmdOrCtrl+W", Click: func(*mygo.MenuItem, *mygo.Window) {
				if id := a.ActiveTabID.Peek(); id != "" {
					a.RequestCloseTab(id)
				}
			}},
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "视图", Submenu: []*mygo.MenuItem{
			{Label: "切换编辑 / 预览", Accelerator: "CmdOrCtrl+E", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ToggleViewMode()
			}},
			{Label: "沉浸模式", Accelerator: "CmdOrCtrl+Shift+Enter", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ToggleImmersiveMode()
			}},
			{Label: "显示 / 隐藏侧边栏", Accelerator: "CmdOrCtrl+\\", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ToggleSidebarOpen()
			}},
			{Label: "切换文件 / 大纲", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ToggleSidebarMode()
			}},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
	})
}

func openArgPaths(a *app.App, args []string) {
	for _, arg := range args {
		if arg == "" || strings.HasPrefix(arg, "-") {
			continue
		}
		info, err := os.Stat(arg)
		if err != nil {
			continue
		}
		if info.IsDir() {
			a.OpenFolderPath(arg)
		} else {
			a.OpenFile(arg)
		}
	}
}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	dialogSvc, dialogs := newDialogService()
	controller := app.New(app.Config{
		Dialogs: dialogSvc,
		Watcher: mygoWatcher{},
		Recent:  fileio.NewRecentFileStore(fileio.DefaultRecentStorePath()),
	})

	var (
		win     *mygo.Window
		pending []string
	)

	mygo.App.OnOpenFile(func(path string) {
		if win == nil {
			pending = append(pending, path)
			return
		}
		win.Update(func() {
			openArgPaths(controller, []string{path})
		})
	})

	mygo.App.OnSecondInstance(func(args []string, _ string) {
		if win == nil {
			return
		}
		win.Focus()
		if len(args) > 1 {
			win.Update(func() {
				openArgPaths(controller, args[1:])
			})
		}
	})

	mygo.App.OnDidBecomeActive(func() {
		if win != nil {
			win.Update(func() {
				controller.RefreshWorkspace()
			})
		}
	})

	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(buildMenu(controller))

		win = mygo.NewWindow(mygo.WindowOptions{
			Title:         "MDX",
			Width:         1160,
			Height:        760,
			MinWidth:      680,
			MinHeight:     460,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHiddenInset,
			Content:       ui.View(mdxui.NewView(controller)),
		})
		dialogs.setWindow(win)

		win.OnClose(func(e *mygo.CloseEvent) {
			if !controller.HasDirtyTabs() {
				return
			}
			e.PreventDefault()
			controller.ConfirmCloseWindow(func() {
				win.Destroy()
			})
		})

		win.OnClosed(func() {
			controller.Shutdown()
		})

		initial := append(append([]string(nil), os.Args[1:]...), pending...)
		pending = nil
		if len(initial) > 0 {
			win.Update(func() {
				openArgPaths(controller, initial)
			})
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
