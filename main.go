package main

import (
	"log"
	"os"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/fileio"
	"mdx/internal/platform"
	mdxui "mdx/internal/ui"
)

func buildMenu(a *app.App, documentWindow func() *mygo.Window) *mygo.Menu {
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
			{Label: "关闭标签页", Accelerator: "CmdOrCtrl+W", Click: func(_ *mygo.MenuItem, focused *mygo.Window) {
				if focused != nil && focused != documentWindow() {
					focused.Close()
					return
				}
				if id := a.ActiveTabID.Peek(); id != "" {
					a.RequestCloseTab(id)
				}
			}},
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "视图", Submenu: []*mygo.MenuItem{
			{Label: "切换阅读模式", Click: func(*mygo.MenuItem, *mygo.Window) {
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
	paths := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "" || strings.HasPrefix(arg, "-") {
			continue
		}
		paths = append(paths, arg)
	}
	a.OpenPaths(paths, false)
}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	var (
		win     *mygo.Window
		pending []string
	)

	dialogs := platform.NewDialogs()
	controller := app.New(app.Config{
		Dialogs: dialogs,
		Watcher: platform.Watcher{},
		Recent:  fileio.NewRecentFileStore(fileio.DefaultRecentStorePath()),
		SetWindowButtonsHidden: func(hidden bool) {
			if win == nil {
				return
			}
			mygo.RunOnMain(func() {
				platform.SetWindowButtonsHidden(win.NativeHandle(), hidden)
			})
		},
	})

	mygo.App.OnOpenFile(func(path string) {
		if win == nil {
			pending = append(pending, path)
			return
		}
		win.Update(func() {
			controller.OpenPaths([]string{path}, false)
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
		mygo.App.SetMenu(buildMenu(controller, func() *mygo.Window { return win }))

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
		dialogs.SetWindow(win)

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
