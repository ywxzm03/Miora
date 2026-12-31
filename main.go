package main

import (
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/export"
	"github.com/ywxzm03/Miora/internal/fileio"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/platform"
	"github.com/ywxzm03/Miora/internal/settings"
	mdxui "github.com/ywxzm03/Miora/internal/ui"
)

func buildMenu(a *app.App, documentWindow func() *mygo.Window) (*mygo.Menu, map[settings.ActionID]*mygo.MenuItem) {
	documentAction := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			if !a.SettingsOpen.Peek() && a.UnsavedPrompt.Peek() == nil {
				fn()
			}
		}
	}
	st := a.Settings.Peek()
	immersiveItem := &mygo.MenuItem{
		Label:       l10n.T("沉浸模式"),
		Accelerator: settings.MenuAccelerator(st.Shortcut(settings.ActionImmersiveMode)),
		Click:       documentAction(func() { a.ToggleImmersiveMode() }),
	}
	typewriterItem := &mygo.MenuItem{
		Label:       l10n.T("打字机模式"),
		Accelerator: settings.MenuAccelerator(st.Shortcut(settings.ActionTypewriterMode)),
		Click:       documentAction(func() { a.ToggleTypewriterMode() }),
	}
	readerFoldItem := &mygo.MenuItem{
		Label:       l10n.T("折叠 / 展开阅读页"),
		Accelerator: settings.MenuAccelerator(st.Shortcut(settings.ActionToggleReaderFold)),
		Click:       documentAction(func() { a.ToggleSidebarOpen() }),
	}
	dynamicItems := map[settings.ActionID]*mygo.MenuItem{
		settings.ActionImmersiveMode:    immersiveItem,
		settings.ActionTypewriterMode:   typewriterItem,
		settings.ActionToggleReaderFold: readerFoldItem,
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: l10n.T("文件"), Submenu: []*mygo.MenuItem{
			{Label: l10n.T("打开文件…"), Accelerator: "CmdOrCtrl+O", Click: documentAction(func() { a.OpenFilesDialog() })},
			{Label: l10n.T("打开文件夹…"), Accelerator: "CmdOrCtrl+Shift+O", Click: documentAction(func() { a.OpenFolderDialog() })},
			mygo.Separator(),
			{Label: l10n.T("导入文件夹…"), Click: documentAction(func() { a.ImportFolderDialog() })},
			{Label: l10n.T("导入文件…"), Click: documentAction(func() { a.ImportFilesDialog() })},
			mygo.Separator(),
			{Label: l10n.T("保存"), Accelerator: "CmdOrCtrl+S", Click: documentAction(func() { a.SaveActiveTab() })},
			{Label: l10n.T("导出"), Submenu: []*mygo.MenuItem{
				{Label: l10n.T("导出为 PDF…"), Click: documentAction(func() { a.ExportActiveTab(export.FormatPDF) })},
				{Label: l10n.T("导出为 HTML…"), Click: documentAction(func() { a.ExportActiveTab(export.FormatHTML) })},
			}},
			mygo.Separator(),
			{Label: l10n.T("设置…"), Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) {
				if a.UnsavedPrompt.Peek() != nil {
					return
				}
				a.OpenSettings(settings.SectionGeneral)
			}},
			mygo.Separator(),
			{Label: l10n.T("关闭标签页"), Accelerator: "CmdOrCtrl+W", Click: func(_ *mygo.MenuItem, focused *mygo.Window) {
				if focused != nil && focused != documentWindow() {
					focused.Close()
					return
				}
				if a.UnsavedPrompt.Peek() != nil {
					return
				}
				if id := a.ActiveTabID.Peek(); id != "" {
					a.RequestCloseTab(id)
				}
			}},
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: l10n.T("视图"), Submenu: []*mygo.MenuItem{
			readerFoldItem,
			immersiveItem,
			typewriterItem,
			{Label: l10n.T("切换文件 / 大纲"), Click: documentAction(func() { a.ToggleSidebarMode() })},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
	})
	return menu, dynamicItems
}

// normalizeFileArg 将桌面环境传入的 file:// URI 转为本地路径，普通路径原样返回
func normalizeFileArg(arg string) string {
	if arg == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(arg), "file://") {
		u, err := url.Parse(arg)
		if err == nil && strings.EqualFold(u.Scheme, "file") {
			if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
				if runtime.GOOS == "windows" {
					return `\\` + u.Host + filepath.FromSlash(u.Path)
				}
				return ""
			}
			p := filepath.FromSlash(u.Path)
			if runtime.GOOS == "windows" {
				p = strings.TrimPrefix(p, `\`)
			}
			return p
		}
	}
	return arg
}

// resolveArgPaths 过滤命令行选项并将 file:// URI 及相对路径解析为待打开路径
func resolveArgPaths(args []string, workingDir string) []string {
	paths := make([]string, 0, len(args))
	afterDoubleDash := false
	for _, arg := range args {
		if arg == "" {
			continue
		}
		if !afterDoubleDash {
			if arg == "--" {
				afterDoubleDash = true
				continue
			}
			if strings.HasPrefix(arg, "-") {
				continue
			}
		}
		p := normalizeFileArg(arg)
		if p == "" {
			continue
		}
		if workingDir != "" && !filepath.IsAbs(p) {
			p = filepath.Join(workingDir, p)
		}
		paths = append(paths, p)
	}
	return paths
}

func mygoThemeSource(pref string) mygo.ThemeSource {
	switch pref {
	case settings.ThemeLight:
		return mygo.ThemeLight
	case settings.ThemeDark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

func settingsWindowRect(parent *mygo.Window) mygo.Rectangle {
	const (
		idealW = 860
		idealH = mdxui.SettingsWindowHeight
		minW   = 520
		margin = 56
	)
	if parent == nil || parent.IsDestroyed() {
		return mygo.Rectangle{Width: idealW, Height: idealH}
	}
	b := parent.Bounds()
	w := min(idealW, max(minW, b.Width-margin))
	return mygo.Rectangle{
		X:      b.X + (b.Width-w)/2,
		Y:      b.Y + (b.Height-idealH)/2,
		Width:  w,
		Height: idealH,
	}
}

func main() {
	// 桌面端读多写少，未显式指定 GOGC 时适当收紧 GC 比例以压低常驻物理内存
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	var (
		win          *mygo.Window
		settingsWin  *mygo.Window
		pending      []string
		dynamicMenus map[settings.ActionID]*mygo.MenuItem
		menuReady    bool
		quitResolved bool
	)
	syncSettingsBounds := func() {
		if settingsWin == nil || settingsWin.IsDestroyed() || win == nil || win.IsDestroyed() {
			return
		}
		rect := settingsWindowRect(win)
		if settingsWin.Bounds() != rect {
			settingsWin.SetBounds(rect)
		}
	}
	setModalLock := func(parent, modal *mygo.Window) {
		var pHandle, mHandle uintptr
		if parent != nil && !parent.IsDestroyed() {
			pHandle = parent.NativeHandle()
		}
		if modal != nil && !modal.IsDestroyed() {
			mHandle = modal.NativeHandle()
		}
		mygo.RunOnMain(func() {
			platform.SetParentModalLock(pHandle, mHandle)
		})
	}
	revealMainWindow := func() {
		if win == nil || win.IsDestroyed() {
			return
		}
		if win.IsMinimized() {
			win.Restore()
		}
		win.Show()
		win.Focus()
	}

	dialogs := platform.NewDialogs()
	var controller *app.App
	syncSystemLocale := func() {
		tag := l10n.MatchPreferredLocale(mygo.App.PreferredLanguages())
		if tag == "" {
			tag = "en"
		}
		l10n.SetSystemLocale(tag)
	}
	syncSystemLocale()
	refreshMenu := func() {
		if !menuReady || controller == nil {
			return
		}
		menu, items := buildMenu(controller, func() *mygo.Window { return win })
		dynamicMenus = items
		if controller.RecordingShortcut.Peek() {
			for _, item := range dynamicMenus {
				item.SetAccelerator("")
			}
		}
		mygo.App.SetMenu(menu)
	}
	controller = app.New(app.Config{
		AppVersion:  mygo.App.Version(),
		Dialogs:     dialogs,
		Watcher:     platform.Watcher{},
		FileManager: platform.FileManager{},
		Recent:      fileio.NewRecentFileStore(fileio.DefaultRecentStorePath()),
		Notes:       fileio.NewNotesFileStore(fileio.DefaultNotesStorePath()),
		Settings:    settings.NewFileStore(settings.DefaultStorePath()),
		Exporter:    export.New(platform.NewPDFPrinter()),
		Updater:     platform.NewUpdater("ywxzm03/Miora"),
		SetWindowButtonsHidden: func(hidden bool) {
			if win == nil {
				return
			}
			mygo.RunOnMain(func() {
				platform.SetWindowButtonsHidden(win.NativeHandle(), hidden)
			})
		},
		OnShortcutsChanged: func(st settings.Settings, paused bool) {
			for id, item := range dynamicMenus {
				if paused {
					item.SetAccelerator("")
				} else {
					item.SetAccelerator(settings.MenuAccelerator(st.Shortcut(id)))
				}
			}
		},
		OnLanguageChanged: func(lang string) {
			syncSystemLocale()
			controller.SyncLanguage()
			mygo.App.SetLocale(lang)
			refreshMenu()
			if settingsWin != nil && !settingsWin.IsDestroyed() {
				settingsWin.SetTitle(l10n.T("设置"))
			}
		},
		OnThemeChanged: func(theme string) {
			mygo.Theme.SetSource(mygoThemeSource(theme))
		},
		OnRevealWindow: func() {
			mygo.RunOnMain(revealMainWindow)
		},
		OnSettingsWindowChanged: func(open bool) {
			if !open {
				if win != nil && !win.IsDestroyed() {
					win.SetActiveAppearance(false)
				}
				setModalLock(nil, nil)
				if settingsWin != nil && !settingsWin.IsDestroyed() {
					w := settingsWin
					settingsWin = nil
					w.Close()
				}
				return
			}
			if settingsWin != nil && !settingsWin.IsDestroyed() {
				if !settingsWin.IsFocused() {
					settingsWin.Focus()
				}
				return
			}
			rect := settingsWindowRect(win)
			var pos *mygo.Point
			if win != nil && !win.IsDestroyed() {
				pos = &mygo.Point{X: rect.X, Y: rect.Y}
			}
			w := mygo.NewWindow(mygo.WindowOptions{
				Title:             l10n.T("设置"),
				Hidden:            true,
				Parent:            win,
				Modal:             runtime.GOOS != "darwin", // A macOS sheet has no traffic lights
				Position:          pos,
				Width:             rect.Width,
				Height:            rect.Height,
				DisableResize:     true,
				DisableMove:       true,
				DisableMinimize:   true,
				DisableMaximize:   true,
				DisableFullScreen: true,
				TitleBarStyle:     mygo.TitleBarHiddenInset,
				Transparent:       true,
				Vibrancy:          mygo.VibrancySidebar,
				BackgroundColor:   "light-dark(#FFFFFF, #1D1D1D)",
				Content:           ui.View(mdxui.NewSettingsView(controller)),
			})
			settingsWin = w
			w.OnClosed(func() {
				if settingsWin == w {
					settingsWin = nil
					controller.CloseSettings()
				}
			})
			if win != nil && !win.IsDestroyed() {
				// 保持主窗口活跃外观，使调整侧栏透明度时 macOS 毛玻璃实时生效
				win.SetActiveAppearance(true)
			}
			w.Show()
			setModalLock(win, w)
		},
	})

	mygo.Theme.SetSource(mygoThemeSource(controller.Settings.Peek().General.Theme))

	mygo.App.OnOpenFile(func(path string) {
		path = normalizeFileArg(path)
		if path == "" {
			return
		}
		if win == nil {
			pending = append(pending, path)
			return
		}
		if win.IsDestroyed() {
			return
		}
		revealMainWindow()
		win.Update(func() {
			controller.OpenPaths([]string{path}, false)
		})
	})

	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		paths := resolveArgPaths(args, workingDir)
		if win == nil {
			pending = append(pending, paths...)
			return
		}
		if win.IsDestroyed() {
			return
		}
		revealMainWindow()
		if len(paths) > 0 {
			win.Update(func() {
				controller.OpenPaths(paths, false)
			})
		}
	})

	flushAutoSave := func() {
		if win != nil && !win.IsDestroyed() {
			win.Update(func() {
				controller.FlushAutoSave()
			})
		}
	}

	mygo.App.OnDidResignActive(flushAutoSave)

	mygo.App.OnDidBecomeActive(func() {
		syncSystemLocale()
		if controller.Settings.Peek().General.Language == settings.LanguageSystem {
			prev := controller.Lang.Peek()
			controller.SyncLanguage()
			if controller.Lang.Peek() != prev {
				refreshMenu()
				if settingsWin != nil && !settingsWin.IsDestroyed() {
					settingsWin.SetTitle(l10n.T("设置"))
				}
			}
		}
		if win != nil {
			win.Update(func() {
				controller.RefreshWorkspace()
			})
		}
	})

	mygo.App.WhenReady(func() {
		mygo.App.SetLanguages("en", "zh-Hans")
		mygo.App.OnLocaleChanged(func(_ string) {
			syncSystemLocale()
			if controller.Settings.Peek().General.Language == settings.LanguageSystem {
				controller.SyncLanguage()
				refreshMenu()
				if settingsWin != nil && !settingsWin.IsDestroyed() {
					settingsWin.SetTitle(l10n.T("设置"))
				}
			}
		})
		pref := controller.Settings.Peek().General.Language
		mygo.App.SetLocale(pref)
		controller.SyncLanguage()

		win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Miora",
			Width:           mdxui.DefaultWindowWidth,
			Height:          760,
			MinWidth:        680,
			MinHeight:       460,
			StateKey:        "main",
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			Transparent:     true,
			Vibrancy:        mygo.VibrancyGlass,
			BackgroundColor: "light-dark(#FFFFFF, #1D1D1D)",
			Content:         ui.View(mdxui.NewView(controller)),
		})
		dialogs.SetWindow(win)
		menuReady = true
		mygo.RunOnMain(refreshMenu)

		win.OnMove(syncSettingsBounds)
		win.OnResize(syncSettingsBounds)
		win.OnEnterFullScreen(syncSettingsBounds)
		win.OnLeaveFullScreen(syncSettingsBounds)
		win.OnFocus(func() {
			if settingsWin != nil && !settingsWin.IsDestroyed() {
				settingsWin.Focus()
			}
		})
		win.OnBlur(flushAutoSave)
		win.OnHide(flushAutoSave)
		win.OnMinimize(flushAutoSave)

		promptCloseApp := func(proceed func()) {
			if win == nil || win.IsDestroyed() {
				proceed()
				return
			}
			win.Update(func() {
				controller.ConfirmCloseWindow(func() {
					mygo.RunOnMain(func() {
						quitResolved = true
						proceed()
					})
				})
			})
		}

		mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			if quitResolved || e.SessionEnding || !controller.HasDirtyTabs() {
				return
			}
			e.PreventDefault()
			promptCloseApp(func() {
				mygo.App.Quit()
			})
		})

		mygo.App.OnQuitCanceled(func() {
			quitResolved = false
		})

		win.OnClose(func(e *mygo.CloseEvent) {
			if quitResolved || !controller.HasDirtyTabs() {
				return
			}
			e.PreventDefault()
			promptCloseApp(func() {
				win.Destroy()
			})
		})

		win.OnClosed(func() {
			setModalLock(nil, nil)
			if settingsWin != nil && !settingsWin.IsDestroyed() {
				w := settingsWin
				settingsWin = nil
				w.Destroy()
			}
			controller.Shutdown()
		})

		initial := append(resolveArgPaths(os.Args[1:], ""), pending...)
		pending = nil
		if len(initial) > 0 {
			win.Update(func() {
				controller.OpenPaths(initial, false)
			})
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
