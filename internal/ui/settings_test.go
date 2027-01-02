package ui

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/export"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/settings"
)

type settingsTestDialogs struct {
	savePath string
}

func (d *settingsTestDialogs) OpenFiles(context.Context) ([]string, error) { return nil, nil }
func (d *settingsTestDialogs) OpenFolder(context.Context) (string, error)  { return "", nil }
func (d *settingsTestDialogs) ConfirmOverwrite(context.Context, string) (app.ConfirmChoice, error) {
	return app.ChoiceCancel, nil
}
func (d *settingsTestDialogs) SaveFile(_ context.Context, _ app.SaveDialogOptions) (string, error) {
	return d.savePath, nil
}

type settingsTestExporter struct {
	reqs chan export.Request
}

func (e *settingsTestExporter) Export(_ context.Context, req export.Request) error {
	if e.reqs != nil {
		e.reqs <- req
	}
	return nil
}

type settingsTestUpdater struct {
	release *app.UpdateRelease
}

func (u *settingsTestUpdater) Check(_ context.Context, _ string) (*app.UpdateRelease, error) {
	return u.release, nil
}

func (u *settingsTestUpdater) Install(_ context.Context, _ *app.UpdateRelease, _ func(downloaded, total int64)) error {
	return nil
}

func (u *settingsTestUpdater) Relaunch() {}

func settingsScreenshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("MDX_SETTINGS_SCREENSHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, tt.Image()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGeneralSettingsFitWithoutScrolling(t *testing.T) {
	t.Cleanup(func() { l10n.Set(l10n.Zh) })
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewSettingsView(a), 520, SettingsWindowHeight)
	t.Cleanup(tt.Close)
	tt.SetTitleBar(ui.TitleBar{Height: 38, Left: 78, Bottom: 28})
	a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) {
		cfg.Language = settings.LanguageEn
		cfg.FontSize = settings.MaxFontSize
		cfg.LineHeight = settings.MaxLineHeight
	})
	tt.Advance(320 * time.Millisecond)

	last, ok := tt.AccessNamed(l10n.T("新建项常驻"))
	if !ok || last.Offscreen || last.Bounds.H == 0 || last.Bounds.Y+last.Bounds.H >= SettingsWindowHeight {
		t.Fatalf("last General control is clipped: %+v", last)
	}
	lastSub, ok := tt.AccessNamed(l10n.T("新建的文件和文件夹直接加入笔记区"))
	if !ok || lastSub.Offscreen || lastSub.Bounds.H == 0 || lastSub.Bounds.Y+lastSub.Bounds.H >= SettingsWindowHeight {
		t.Fatalf("last General subtitle is clipped: %+v", lastSub)
	}
	tt.Scroll(ui.Point{X: 400, Y: 380}, 0, 480)
	tt.Advance(320 * time.Millisecond)
	after, ok := tt.AccessNamed(l10n.T("新建项常驻"))
	if !ok || after.Bounds != last.Bounds {
		t.Fatalf("General settings moved after scrolling: %+v → %+v", last.Bounds, after.Bounds)
	}
	if _, ok := tt.AccessByRole(ui.RoleScroll, ""); ok {
		t.Fatal("General settings should have no page scroll container")
	}
}

func TestSettingsWindowNavigationRecordingAndExport(t *testing.T) {
	t.Cleanup(func() { l10n.Set(l10n.Zh) })
	origFonts := loadSystemFontFamilies
	loadSystemFontFamilies = func() []ui.FontFamily {
		return []ui.FontFamily{
			{Name: ".AppleSystemUIFont"},
			{Name: "Georgia"},
			{Name: "PingFang SC"},
			{Name: "Songti SC"},
		}
	}
	t.Cleanup(func() { loadSystemFontFamilies = origFonts })

	dir := t.TempDir()
	docPath := filepath.Join(dir, "sample.md")
	if err := os.WriteFile(docPath, []byte("# 示例文档\n\n第一段正文。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(dir, "sample.html")
	exp := &settingsTestExporter{
		reqs: make(chan export.Request, 2),
	}
	var windowEvents []bool
	var languageEvents []string
	a := app.New(app.Config{
		AppVersion: "0.1.0",
		Dialogs:    &settingsTestDialogs{savePath: outPath},
		Exporter:   exp,
		Updater: &settingsTestUpdater{
			release: &app.UpdateRelease{
				Version:    "v0.3.0",
				ReleaseURL: "https://github.com/ywxzm03/Miora/releases/tag/v0.3.0",
			},
		},
		OutlineDebounce: 5 * time.Millisecond,
		OnSettingsWindowChanged: func(open bool) {
			windowEvents = append(windowEvents, open)
		},
		OnLanguageChanged: func(lang string) {
			languageEvents = append(languageEvents, lang)
		},
	})
	t.Cleanup(a.Shutdown)
	mainTT := ui.NewTester(NewView(a), 1200, 760)
	t.Cleanup(mainTT.Close)

	a.OpenFolderPath(dir)
	a.OpenFile(docPath)
	waitApp(t, mainTT, func() bool { return a.ActiveTab() != nil })

	// 通过 Cmd+, 打开设置窗口（默认落在“通用”页），并验证主窗口被遮罩锁定、点击主窗口不会重发打开请求
	mainTT.Key(ui.Cmd, ui.KeyComma)
	mainTT.Advance(220 * time.Millisecond)
	if !a.SettingsOpen.Peek() || len(windowEvents) != 1 || !windowEvents[0] {
		t.Fatalf("Cmd+, did not request Settings window open: open=%v events=%v", a.SettingsOpen.Peek(), windowEvents)
	}
	if !mainTT.HasText("设置窗口遮罩") {
		t.Fatal("main window modal backdrop missing while Settings is open")
	}
	mainTT.ClickAt(ui.Point{X: 180, Y: 740})
	mainTT.Frame()
	if !a.SettingsOpen.Peek() || len(windowEvents) != 1 {
		t.Fatalf("clicking main window while Settings open should keep Settings open without refocusing: open=%v events=%v", a.SettingsOpen.Peek(), windowEvents)
	}

	// 启动独立设置窗口视图并模拟 macOS 隐藏标题栏红绿灯占位
	tt := ui.NewTester(NewSettingsView(a), 860, SettingsWindowHeight)
	t.Cleanup(tt.Close)
	tt.SetTitleBar(ui.TitleBar{Height: 38, Left: 78, Bottom: 28})
	tt.Advance(320 * time.Millisecond)

	// 验证设置窗口顶部不可拖拽、没有右侧 X 按钮、也没有“导出”栏
	tt.Drag(ui.Point{X: 300, Y: 20}, ui.Point{X: 380, Y: 60})
	if tt.WindowDrags() != 0 {
		t.Fatalf("Settings window should not be draggable, drags=%d", tt.WindowDrags())
	}
	if err := tt.Click("关闭设置"); err == nil {
		t.Fatal("right-side 关闭设置 button should not exist in standalone Settings window")
	}
	if err := tt.Click("导出"); err == nil {
		t.Fatal("Settings window should no longer have an 导出 tab")
	}

	// 验证通用页默认值
	if def := a.Settings.Peek().General; def.Language != "" || def.FontFamily != settings.FontFamilySystem || def.FontSize != 15 || def.LineHeight != settings.DefaultLineHeight || def.ReadingWidth != 760 || !def.CursorMotion || def.AutoSave {
		t.Fatalf("unexpected default general settings: %+v", def)
	}
	settingsScreenshot(t, tt, "01-settings-general-default")

	// 验证语言下拉仅包含 跟随系统、简体中文、English，切换 English 后设置页和主窗口整体切换为英文，再切回简体中文
	if err := tt.Click("语言"); err != nil {
		t.Fatalf("open language select: %v", err)
	}
	tt.Frame()
	if !tt.HasText("跟随系统") || !tt.HasText("简体中文") || !tt.HasText("English") {
		t.Fatalf("unexpected language options: %q", tt.Texts())
	}
	if err := tt.Click("English"); err != nil {
		t.Fatalf("select English language: %v", err)
	}
	tt.Advance(220 * time.Millisecond)
	mainTT.Frame()
	if len(languageEvents) != 1 || languageEvents[0] != settings.LanguageEn {
		t.Fatalf("language change events = %v, want [%q]", languageEvents, settings.LanguageEn)
	}
	if !tt.HasText("General") || !tt.HasText("Font Family") || !tt.HasText("Cursor Animation") || !mainTT.HasText("Files") {
		t.Fatalf("UI did not switch to English: settings=%q main=%q", tt.Texts(), mainTT.Texts())
	}
	settingsScreenshot(t, tt, "01b-settings-general-english")

	// 验证空工作区在 English 下翻译侧栏与底栏标签，且通用页展示 Persist New Items
	emptyApp := app.New(app.Config{})
	t.Cleanup(emptyApp.Shutdown)
	emptyApp.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.Language = settings.LanguageEn })
	emptyTT := ui.NewTester(NewView(emptyApp), 900, 620)
	t.Cleanup(emptyTT.Close)
	emptyTT.Frame()
	if !emptyTT.HasText("Files") || !emptyTT.HasText("No files") || !emptyTT.HasText("Recent") || !tt.HasText("Persist New Items") {
		t.Fatalf("UI not translated to English: empty=%q settings=%q", emptyTT.Texts(), tt.Texts())
	}

	// 切回简体中文继续后续中文交互验证
	if err := tt.Click("Language"); err != nil {
		t.Fatalf("open Language select in English: %v", err)
	}
	if err := tt.Click("简体中文"); err != nil {
		t.Fatalf("switch back to Simplified Chinese: %v", err)
	}
	tt.Advance(220 * time.Millisecond)
	mainTT.Frame()
	if !tt.HasText("外观与语言") || !mainTT.HasText("文件") {
		t.Fatalf("UI did not switch back to Chinese: settings=%q main=%q", tt.Texts(), mainTT.Texts())
	}

	// 打开字体风格下拉框，验证包含 系统默认、衬线字体 与本机已安装字体（并过滤隐藏 . 字体），并测试关键词搜索
	waitApp(t, tt, func() bool {
		return tt.HasText("系统默认")
	})
	if err := tt.Click("字体风格"); err != nil {
		t.Fatalf("open font family select: %v", err)
	}
	tt.Frame()
	if !tt.HasText("系统默认") || !tt.HasText("Songti SC") || tt.HasText(".AppleSystemUIFont") {
		t.Fatalf("unexpected font family dropdown options: %q", tt.Texts())
	}
	settingsScreenshot(t, tt, "02-settings-general-fonts")
	tt.Type("song")
	tt.Frame()
	if !tt.HasText("Songti SC") || tt.HasText("Georgia") {
		t.Fatalf("font search filter did not match Songti SC only: %q", tt.Texts())
	}
	settingsScreenshot(t, tt, "02b-settings-general-fonts-filtered")
	if err := tt.Click("清空字体搜索"); err != nil {
		t.Fatalf("clear font search: %v", err)
	}
	tt.Frame()
	if err := tt.Click("衬线字体"); err != nil {
		t.Fatalf("choose serif font: %v", err)
	}
	tt.Frame()

	// 修改字体大小、行高、阅读宽度、关闭光标动效并开启自动保存
	if err := tt.Click("字体大小"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("20 px"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("行高"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("1.9"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("阅读宽度"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("1060 px"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("光标动效"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("自动保存"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(240 * time.Millisecond)

	gotGen := a.Settings.Peek().General
	if gotGen.Language != settings.LanguageZhCN || gotGen.FontFamily != settings.FontFamilySerif || gotGen.FontSize != 20 || gotGen.LineHeight != 1.9 || gotGen.ReadingWidth != 1060 || gotGen.CursorMotion || !gotGen.AutoSave {
		t.Fatalf("general settings after edits = %+v", gotGen)
	}
	// 通用页不应出现“恢复默认”按钮
	if err := tt.Click("恢复默认"); err == nil {
		t.Fatal("General tab must not have a 恢复默认 button")
	}
	// 验证编辑器实时生效（含关闭光标动效）
	mainTT.Frame()
	tab := a.ActiveTab()
	if tab.Editor.Font.Family != settings.FontFamilySerif || tab.Editor.Font.Size != 20 || tab.Editor.LineHeight != 1.9 || tab.Editor.CursorMotion != nil {
		t.Fatalf("editor typography/cursor motion did not update live: font=%+v lh=%v motion=%v", tab.Editor.Font, tab.Editor.LineHeight, tab.Editor.CursorMotion)
	}
	settingsScreenshot(t, tt, "03-settings-general-modified")

	// 切换到“快捷键”页，验证“快速创建”位于最前面，“折叠 / 展开阅读页”位于“视图与阅读”第一项
	if err := tt.Click("快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	cats := settings.ShortcutCategories()
	if len(cats) == 0 || cats[0].ID != settings.CategoryQuickCreate || !tt.HasText("快速创建") {
		t.Fatalf("first shortcut category = %+v, texts=%q", cats, tt.Texts())
	}
	var viewActions []settings.ActionID
	for _, sp := range settings.ShortcutSpecs() {
		if sp.Category == settings.CategoryView {
			viewActions = append(viewActions, sp.ID)
		}
	}
	if len(viewActions) == 0 || viewActions[0] != settings.ActionToggleReaderFold {
		t.Fatalf("first CategoryView action = %v, want %q", viewActions, settings.ActionToggleReaderFold)
	}

	// 验证未预设的一级标题和折叠/展开阅读页默认为空白（显示“未设置”），已实现的加粗保持默认 CmdOrCtrl+B
	if got := a.Settings.Peek().Shortcut(settings.ActionHeading1); got != "" {
		t.Fatalf("heading1 default = %q, want empty", got)
	}
	if got := a.Settings.Peek().Shortcut(settings.ActionToggleReaderFold); got != "" {
		t.Fatalf("toggle_reader_fold default = %q, want empty", got)
	}
	if got := a.Settings.Peek().Shortcut(settings.ActionBold); got != "CmdOrCtrl+B" {
		t.Fatalf("bold default = %q, want CmdOrCtrl+B", got)
	}
	if !tt.HasText("未设置") {
		t.Fatalf("unset shortcuts should show 未设置, texts=%q", tt.Texts())
	}
	// 未悬浮快捷键时不应显示清空 X 按钮
	tt.MoveTo(ui.Point{X: 10, Y: 10})
	tt.Frame()
	if err := tt.Click("清空快捷键 加粗"); err == nil {
		t.Fatal("clear shortcut X button should stay hidden when pointer is not hovering shortcut")
	}
	settingsScreenshot(t, tt, "04-settings-shortcuts")

	// 点击“一级标题”快捷键按钮进入录制态
	if err := tt.Click("修改快捷键 一级标题"); err != nil {
		t.Fatalf("click shortcut recorder: %v", err)
	}
	tt.Advance(180 * time.Millisecond)
	if !tt.HasText("按下快捷键…") {
		t.Fatal("shortcut recorder did not enter recording state")
	}

	// 尝试录入已占用的 Cmd+I，应提示冲突并保持录制
	tt.Key(ui.Cmd, ui.KeyI)
	tt.Frame()
	if !tt.HasText("已被「斜体」占用") {
		t.Fatalf("expected conflict hint, texts=%q", tt.Texts())
	}

	// 按 Esc 只取消录制，不关闭设置窗口
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.SettingsOpen.Peek() {
		t.Fatal("Escape while recording closed Settings window")
	}

	// 重新点击录制并修改为 Cmd+Shift+1
	if err := tt.Click("修改快捷键 一级标题"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.Key1)
	tt.Frame()
	if got := a.Settings.Peek().Shortcut(settings.ActionHeading1); got != "CmdOrCtrl+Shift+1" {
		t.Fatalf("rebound heading1 = %q, want CmdOrCtrl+Shift+1", got)
	}

	tt.MoveTo(ui.Point{X: 10, Y: 10})
	tt.Frame()
	if tt.HasExactText("清空快捷键 一级标题") || tt.HasExactText("恢复默认 一级标题") {
		t.Fatal("shortcut actions appeared while the pointer was away from the binding")
	}
	settingsScreenshot(t, tt, "04a-settings-shortcuts-no-hover")

	// 悬浮在一级标题快捷键上才会出现清空 X 和回滚箭头
	if err := tt.Hover("修改快捷键 一级标题"); err != nil {
		t.Fatalf("hover heading1 shortcut: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText("清空快捷键 一级标题") || !tt.HasExactText("恢复默认 一级标题") {
		t.Fatal("hovering the customized shortcut did not reveal both actions")
	}
	settingsScreenshot(t, tt, "04b-settings-shortcuts-hover")
	if err := tt.Click("清空快捷键 一级标题"); err != nil {
		t.Fatalf("click clear shortcut button: %v", err)
	}
	tt.Frame()
	if got := a.Settings.Peek().Shortcut(settings.ActionHeading1); got != "" {
		t.Fatalf("after clear heading1 = %q, want empty", got)
	}

	// 向下滚动到“行内格式”，录制已绑定项（加粗）时点击“无快捷键”按钮置空，悬浮后点击回滚箭头恢复默认
	tt.Scroll(ui.Point{X: 520, Y: 360}, 0, 480)
	tt.Frame()
	if err := tt.Click("修改快捷键 加粗"); err != nil {
		t.Fatalf("click bold recorder: %v", err)
	}
	tt.Frame()
	if !tt.HasText("无快捷键") {
		t.Fatal("recording a bound shortcut should show 无快捷键 button")
	}
	if err := tt.Click("清空快捷键 加粗"); err != nil {
		t.Fatalf("click clear bold while recording: %v", err)
	}
	tt.Frame()
	if got := a.Settings.Peek().Shortcut(settings.ActionBold); got != "" {
		t.Fatalf("after clear bold = %q, want empty", got)
	}
	if err := tt.Hover("修改快捷键 加粗"); err != nil {
		t.Fatalf("hover bold shortcut after clear: %v", err)
	}
	tt.Frame()
	if err := tt.Click("恢复默认 加粗"); err != nil {
		t.Fatalf("restore default bold: %v", err)
	}
	tt.Frame()
	if got := a.Settings.Peek().Shortcut(settings.ActionBold); got != "CmdOrCtrl+B" {
		t.Fatalf("after restore bold = %q, want CmdOrCtrl+B", got)
	}

	// 验证关于页真实版本号、更新开关、检查更新与 GitHub 链接跳转
	if err := tt.Click("关于"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("一款简约，轻量，且优雅的本地 Markdown 编辑器") {
		t.Fatalf("About tab is missing the app description: %q", tt.Texts())
	}
	if !tt.HasText("Miora") || !tt.HasText("自动检查更新") || !tt.HasText("自动下载并安装") || !tt.HasText("当前版本 v0.1.0") || !tt.HasText("检查更新") || !tt.HasText("GitHub") {
		t.Fatalf("About tab missing expected content: %q", tt.Texts())
	}
	settingsScreenshot(t, tt, "05-settings-about-light")

	if upd := a.Settings.Peek().Updates; !upd.AutoCheck || !upd.AutoDownload {
		t.Fatalf("default update settings = %+v, want both enabled", upd)
	}
	if err := tt.Click("自动检查更新"); err != nil {
		t.Fatalf("toggle auto check updates: %v", err)
	}
	if err := tt.Click("自动下载并安装"); err != nil {
		t.Fatalf("toggle auto download updates: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	if upd := a.Settings.Peek().Updates; upd.AutoCheck || upd.AutoDownload {
		t.Fatalf("update settings after toggle = %+v, want both disabled", upd)
	}
	// 恢复开启态，确保后续截图展示默认开启状态
	if err := tt.Click("自动检查更新"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("自动下载并安装"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("click check for updates: %v", err)
	}
	waitApp(t, mainTT, func() bool { return a.UpdateState.Peek().Phase == app.UpdateAvailable })
	tt.Frame()
	if !tt.HasText("发现新版本 v0.3.0") || !tt.HasText("前往下载") || !tt.HasText("每天检查一次是否有新版本；上次检查：刚刚") {
		t.Fatalf("About tab did not show available update: %q", tt.Texts())
	}
	if err := tt.Click("前往下载"); err != nil {
		t.Fatalf("click download update: %v", err)
	}
	if err := tt.Click("GitHub"); err != nil {
		t.Fatalf("click GitHub link: %v", err)
	}
	tt.Frame()
	if urls := tt.OpenedURLs(); len(urls) != 2 || urls[0] != "https://github.com/ywxzm03/Miora/releases/tag/v0.3.0" || urls[1] != aboutGitHubURL {
		t.Fatalf("opened URLs = %v", urls)
	}

	// 通过 Cmd+W 关闭设置窗口
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if a.SettingsOpen.Peek() || len(windowEvents) != 2 || windowEvents[1] {
		t.Fatalf("Cmd+W did not close Settings window: open=%v events=%v", a.SettingsOpen.Peek(), windowEvents)
	}
	mainTT.Advance(220 * time.Millisecond)

	// 通过底部文件操作（⋮）菜单：悬浮“导出”展开二级菜单（PDF / HTML）并导出 HTML
	mainTT.MoveTo(ui.Point{X: 180, Y: 740})
	waitApp(t, mainTT, func() bool { return mainTT.HasText("文件操作") })
	if err := mainTT.Click("文件操作"); err != nil {
		t.Fatal(err)
	}
	if err := mainTT.Hover("导出"); err != nil {
		t.Fatalf("hover 导出 menu item: %v", err)
	}
	mainTT.Advance(220 * time.Millisecond)
	if !mainTT.HasText("PDF") || !mainTT.HasText("HTML") {
		t.Fatalf("expected PDF and HTML submenu items, texts=%q", mainTT.Texts())
	}

	if err := mainTT.Click("HTML"); err != nil {
		t.Fatalf("click HTML submenu item: %v", err)
	}
	select {
	case req := <-exp.reqs:
		if req.Format != export.FormatHTML || req.OutputPath != outPath || req.Title != "sample" || !strings.Contains(req.Markdown, "第一段正文") {
			t.Fatalf("unexpected export request: %+v", req)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for HTML export")
	}
	waitApp(t, mainTT, func() bool { return !a.Exporting.Peek() })

	// 通过底部文件操作（⋮）菜单重新打开设置窗口
	mainTT.MoveTo(ui.Point{X: 180, Y: 740})
	waitApp(t, mainTT, func() bool { return mainTT.HasText("文件操作") })
	if err := mainTT.Click("文件操作"); err != nil {
		t.Fatal(err)
	}
	if err := mainTT.Click("设置"); err != nil {
		t.Fatal(err)
	}
	mainTT.Frame()
	if !a.SettingsOpen.Peek() || len(windowEvents) != 3 || !windowEvents[2] {
		t.Fatalf("footer actions Settings item did not open Settings window: open=%v events=%v", a.SettingsOpen.Peek(), windowEvents)
	}
	assertNoReactiveIssues(t, tt)
	assertNoReactiveIssues(t, mainTT)
}

func TestCustomShortcutsExecuteMarkdownAndViewActions(t *testing.T) {
	a, tt := openLiveReader(t, "正文行\n")
	tab := a.ActiveTab()
	st := tab.Editor

	// 1. 重绑一级标题为 Cmd+Shift+1，验证生效
	if err := a.SetShortcut(settings.ActionHeading1, "CmdOrCtrl+Shift+1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	st.Select(0, 0)
	tt.Key(ui.Cmd|ui.Shift, ui.Key1)
	tt.Frame()
	if got := st.Buffer.String(); got != "# 正文行\n" {
		t.Fatalf("after custom H1 shortcut text = %q, want %q", got, "# 正文行\n")
	}

	// 2. 配置段落快捷键后恢复正文
	if err := a.SetShortcut(settings.ActionParagraph, "CmdOrCtrl+0"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key0)
	tt.Frame()
	if got := st.Buffer.String(); got != "正文行\n" {
		t.Fatalf("after paragraph shortcut text = %q, want %q", got, "正文行\n")
	}

	// 3. 配置链接快捷键，选中文字后触发
	if err := a.SetShortcut(settings.ActionLink, "CmdOrCtrl+K"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	st.Select(0, len("正文行"))
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if got := st.Buffer.String(); got != "[正文行](url)\n" {
		t.Fatalf("after link shortcut text = %q", got)
	}

	// 4. 配置任务列表快捷键后触发
	if err := a.SetShortcut(settings.ActionTaskList, "CmdOrCtrl+Shift+X"); err != nil {
		t.Fatal(err)
	}
	st.Buffer.Edit(editor.Edit{Start: 0, End: st.Buffer.Len(), Text: "待办事项\n"})
	st.Select(0, 0)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyX)
	tt.Frame()
	if got := st.Buffer.String(); got != "- [ ] 待办事项\n" {
		t.Fatalf("after task list shortcut text = %q", got)
	}

	// 5. 配置代码块快捷键后触发
	if err := a.SetShortcut(settings.ActionCodeBlock, "CmdOrCtrl+Alt+C"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	st.Select(st.Buffer.Len(), st.Buffer.Len())
	tt.Key(ui.Cmd|ui.Alt, ui.KeyC)
	tt.Frame()
	if !strings.Contains(st.Buffer.String(), "```\n\n```") {
		t.Fatalf("after code block shortcut text = %q", st.Buffer.String())
	}

	// 6. 重绑折叠/展开阅读页（侧边栏）并验证实时生效
	if err := a.SetShortcut(settings.ActionToggleReaderFold, "CmdOrCtrl+Shift+L"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	wasOpen := a.SidebarOpen.Peek()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyL)
	tt.Frame()
	if a.SidebarOpen.Peek() == wasOpen {
		t.Fatal("rebound reader fold shortcut did not toggle sidebar")
	}
}

func TestThemeSettingAndDarkModeRendering(t *testing.T) {
	t.Cleanup(func() {
		l10n.SetSystemLocale("")
		l10n.ApplyPreference(settings.LanguageSystem)
	})
	l10n.SetSystemLocale("zh-Hans")

	var themeEvents []string
	a := app.New(app.Config{
		OutlineDebounce: 5 * time.Millisecond,
		OnThemeChanged:  func(mode string) { themeEvents = append(themeEvents, mode) },
	})
	t.Cleanup(a.Shutdown)

	// 1. 空工作区深色模式渲染
	mainTT := ui.NewTester(NewView(a), 1160, 760)
	settingsTT := ui.NewTester(NewSettingsView(a), 860, SettingsWindowHeight)
	mainTT.Frame()
	settingsTT.Frame()

	if !settingsTT.HasText("主题") || !settingsTT.HasText("跟随系统") {
		t.Fatalf("General settings missing Theme selector: %q", settingsTT.Texts())
	}

	// 通过设置页下拉框切换至“深色”
	if err := settingsTT.Click("主题"); err != nil {
		t.Fatalf("open Theme select: %v", err)
	}
	if err := settingsTT.Click("深色"); err != nil {
		t.Fatalf("choose Dark theme: %v", err)
	}
	settingsTT.Frame()
	mainTT.Frame()

	if got := a.Settings.Peek().General.Theme; got != settings.ThemeDark {
		t.Fatalf("theme = %q, want %q", got, settings.ThemeDark)
	}
	if len(themeEvents) != 1 || themeEvents[0] != settings.ThemeDark {
		t.Fatalf("OnThemeChanged events = %v, want [%q]", themeEvents, settings.ThemeDark)
	}

	darkBg := mioraDarkUITheme.Resolve(appPalette.EditorBg)
	darkSidebarBg := mioraDarkUITheme.Resolve(appPalette.SidebarBg)
	if px := mainTT.Image().RGBAAt(10, 10); px.R != darkSidebarBg.R || px.G != darkSidebarBg.G || px.B != darkSidebarBg.B {
		t.Fatalf("sidebar dark bg = %v, want %v", px, darkSidebarBg)
	}
	if px := mainTT.Image().RGBAAt(600, 10); px.R != darkBg.R || px.G != darkBg.G || px.B != darkBg.B {
		t.Fatalf("editor canvas dark bg = %v, want %v", px, darkBg)
	}
	if px := settingsTT.Image().RGBAAt(600, 20); px.R != darkBg.R || px.G != darkBg.G || px.B != darkBg.B {
		t.Fatalf("settings dark bg = %v, want %v", px, darkBg)
	}
	settingsScreenshot(t, mainTT, "dark-01-empty-workspace")
	settingsScreenshot(t, settingsTT, "dark-02-settings-general")

	if err := settingsTT.Click("快捷键"); err != nil {
		t.Fatal(err)
	}
	settingsTT.Advance(300 * time.Millisecond)
	settingsScreenshot(t, settingsTT, "dark-03-settings-shortcuts")

	if err := settingsTT.Click("关于"); err != nil {
		t.Fatal(err)
	}
	settingsTT.Advance(300 * time.Millisecond)
	settingsScreenshot(t, settingsTT, "dark-03b-settings-about")

	// 2. 全元素 Markdown 文档深色渲染验收
	dir := t.TempDir()
	docPath := filepath.Join(dir, "dark-showcase.md")
	docContent := strings.Join([]string{
		"# Miora 深色主题渲染验收",
		"",
		"这是一段包含 **加粗文字**、*斜体文字*、~~删除线~~、`行内代码 fmt.Println()`、[Markdown 链接](https://example.com) 与裸链接 https://example.com/docs 以及行内公式 $E = mc^2 + \\alpha$ 的正文段落。",
		"",
		"## 引用与任务列表",
		"",
		"> 简约自然的深色设计，应保持柔和的对比度与清晰的层次，避免纯黑刺眼或灰蒙蒙看不清。",
		"",
		"- 无序列表项一",
		"  - 嵌套无序列表项",
		"1. 有序列表第一项",
		"2. 有序列表第二项",
		"- [x] 已完成：全界面深色主题",
		"- [ ] 待验收：截图核对每个元素",
		"",
		"## 表格与代码块",
		"",
		"| 元素类型 | 深色主色 | 清晰度 |",
		"| :--- | :---: | ---: |",
		"| 正文与标题 | `#D8DBE2` / `#F2F3F6` | 高对比 |",
		"| 代码与链接 | 语法高亮 + `#60A5FA` | 清晰可辨 |",
		"",
		"```go",
		"package main",
		"",
		"// Hello demonstrates syntax highlighting in dark mode.",
		"func main() {",
		"\tconst answer = 42",
		"\tprintln(\"Miora Dark Mode:\", answer)",
		"}",
		"```",
		"",
		"## 数学公式、Mermaid 与折叠块",
		"",
		"$$",
		"\\int_{-\\infty}^{\\infty} e^{-x^2}\\,dx = \\sqrt{\\pi}",
		"$$",
		"",
		"```mermaid",
		"graph LR",
		"  A[Markdown 原文] --> B{主题切换}",
		"  B -->|浅色| C([浅色渲染])",
		"  B -->|深色| D([深色渲染])",
		"```",
		"",
		"---",
		"",
		"<details open>",
		"<summary>展开查看详细信息</summary>",
		"",
		"折叠块内的 `行内代码` 与 **加粗正文** 也清晰可见。",
		"</details>",
		"",
	}, "\n")
	if err := os.WriteFile(docPath, []byte(docContent), 0o644); err != nil {
		t.Fatal(err)
	}
	a.OpenFolderPath(dir)
	a.OpenFile(docPath)
	waitApp(t, mainTT, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) >= 4
	})
	mainTT.Advance(240 * time.Millisecond)

	// 验证深色阅读区既有深色底也有大量明亮清晰的前景像素
	topImg := mainTT.Image()
	brightPixels := 0
	for y := 60; y < 700; y += 2 {
		for x := 300; x < 1100; x += 2 {
			p := topImg.RGBAAt(x, y)
			if p.R > 180 || p.G > 180 || p.B > 180 {
				brightPixels++
			}
		}
	}
	if brightPixels < 500 {
		t.Fatalf("dark reader has too few legible foreground pixels: %d", brightPixels)
	}
	settingsScreenshot(t, mainTT, "dark-04-reader-top")

	// 向下滚动展示代码块、公式、Mermaid 与折叠块
	mainTT.Scroll(ui.Point{X: 700, Y: 400}, 0, 620)
	mainTT.Frame()
	mainTT.Frame()
	settingsScreenshot(t, mainTT, "dark-05-reader-mid")

	mainTT.Scroll(ui.Point{X: 700, Y: 400}, 0, 700)
	mainTT.Frame()
	mainTT.Frame()
	settingsScreenshot(t, mainTT, "dark-06-reader-bottom")

	// 专门打开以块级公式、Mermaid、提示框与折叠块开头的文档，确保在首屏完整渲染
	blocksPath := filepath.Join(dir, "dark-blocks.md")
	blocksContent := strings.Join([]string{
		"$$",
		"\\int_{-\\infty}^{\\infty} e^{-x^2}\\,dx = \\sqrt{\\pi}",
		"$$",
		"",
		"```mermaid",
		"graph LR",
		"  A[Markdown 原文] --> B{主题切换}",
		"  B -->|浅色| C([浅色渲染])",
		"  B -->|深色| D([深色渲染])",
		"```",
		"",
		"> [!NOTE]",
		"> 这是一条深色模式下的提示框（Callout），包含 `行内代码` 与 **加粗文字**。",
		"",
		"---",
		"",
		"<details open>",
		"<summary>展开查看详细信息</summary>",
		"",
		"折叠块内的 `行内代码` 与 **加粗正文** 也清晰可见。",
		"</details>",
		"",
	}, "\n")
	if err := os.WriteFile(blocksPath, []byte(blocksContent), 0o644); err != nil {
		t.Fatal(err)
	}
	a.OpenFile(blocksPath)
	waitApp(t, mainTT, func() bool {
		tab := a.ActiveTab()
		return tab != nil && tab.Title == "dark-blocks.md" && mainTT.HasText("Mermaid 图表")
	})
	mainTT.Advance(240 * time.Millisecond)
	mainTT.Frame()
	var blockHeights []float64
	for _, n := range mainTT.Access().Nodes {
		if n.Label == "渲染内容" && n.Bounds.H > 0 {
			blockHeights = append(blockHeights, n.Bounds.H)
		}
	}
	if len(blockHeights) < 4 || blockHeights[0] < 50 || blockHeights[1] < 100 {
		t.Fatalf("expected math & mermaid blocks to measure full height, got %v", blockHeights)
	}
	settingsScreenshot(t, mainTT, "dark-07-reader-blocks")

	// 3. 切回浅色主题验证即时恢复
	if err := settingsTT.Click("通用"); err != nil {
		t.Fatal(err)
	}
	settingsTT.Advance(300 * time.Millisecond)
	if err := settingsTT.Click("主题"); err != nil {
		t.Fatal(err)
	}
	if err := settingsTT.Click("浅色"); err != nil {
		t.Fatal(err)
	}
	settingsTT.Frame()
	mainTT.Frame()
	if got := a.Settings.Peek().General.Theme; got != settings.ThemeLight {
		t.Fatalf("theme = %q, want %q", got, settings.ThemeLight)
	}
	if px := settingsTT.Image().RGBAAt(600, 20); px.R != 255 || px.G != 255 || px.B != 255 {
		t.Fatalf("settings light bg = %v, want white", px)
	}
	assertNoReactiveIssues(t, mainTT)
	assertNoReactiveIssues(t, settingsTT)
}

func TestSidebarTransparencySettingOnlyAffectsSidebar(t *testing.T) {
	t.Cleanup(func() { l10n.Set(l10n.Zh) })
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)

	mainTT := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(mainTT.Close)
	settingsTT := ui.NewTester(NewSettingsView(a), 860, SettingsWindowHeight)
	t.Cleanup(settingsTT.Close)
	mainTT.SetVibrancy(true)
	mainTT.Frame()
	settingsTT.Frame()

	// 默认透明度为 0%，侧栏与阅读页均保持不透明（含深色毛玻璃开启时）
	if got := a.Settings.Peek().General.SidebarTransparency; got != 0 {
		t.Fatalf("default SidebarTransparency = %d, want 0", got)
	}
	if !settingsTT.HasText("左侧栏透明度") || !settingsTT.HasText("0%") {
		t.Fatalf("General settings missing sidebar transparency control: %q", settingsTT.Texts())
	}
	lightSidebar := mioraLightUITheme.Resolve(appPalette.SidebarBg)
	lightEditor := mioraLightUITheme.Resolve(appPalette.EditorBg)
	if px := mainTT.Image().RGBAAt(10, 10); px.R != lightSidebar.R || px.G != lightSidebar.G || px.B != lightSidebar.B || px.A != 255 {
		t.Fatalf("default light sidebar px = %v, want opaque %v", px, lightSidebar)
	}
	if px := mainTT.Image().RGBAAt(600, 10); px.R != lightEditor.R || px.G != lightEditor.G || px.B != lightEditor.B || px.A != 255 {
		t.Fatalf("default light reader px = %v, want opaque %v", px, lightEditor)
	}

	// 深色模式下透明度=0 时侧栏也保持不透明
	a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.Theme = settings.ThemeDark })
	mainTT.Frame()
	darkSidebar := mioraDarkUITheme.Resolve(appPalette.SidebarBg)
	darkEditor := mioraDarkUITheme.Resolve(appPalette.EditorBg)
	if px := mainTT.Image().RGBAAt(10, 10); px.R != darkSidebar.R || px.G != darkSidebar.G || px.B != darkSidebar.B || px.A != 255 {
		t.Fatalf("default dark sidebar px = %v, want opaque %v", px, darkSidebar)
	}

	// 通过滑块设置透明度为 50%：左侧栏半透明，阅读页完全不受影响
	slider, ok := settingsTT.AccessByRole(ui.RoleSlider, "左侧栏透明度")
	if !ok {
		t.Fatal("missing 左侧栏透明度 slider")
	}
	settingsTT.ClickAt(slider.Bounds.Center())
	settingsTT.Frame()
	mainTT.Frame()
	if got := a.Settings.Peek().General.SidebarTransparency; got < 45 || got > 55 {
		t.Fatalf("after clicking slider center, SidebarTransparency = %d, want ~50", got)
	}
	if px := mainTT.Image().RGBAAt(10, 10); px.A == 0 || px.A == 255 {
		t.Fatalf("translucent sidebar pixel alpha = %d, want 0 < A < 255", px.A)
	}
	if px := mainTT.Image().RGBAAt(600, 10); px.R != darkEditor.R || px.G != darkEditor.G || px.B != darkEditor.B || px.A != 255 {
		t.Fatalf("reader pixel changed at 50%% sidebar transparency: %v, want %v", px, darkEditor)
	}

	// 按 End 键拉到 100%：侧栏全透明（无 vibrancy 的跨平台透明窗口同样生效），阅读页仍完全不透明
	settingsTT.Key(0, ui.KeyEnd)
	settingsTT.Frame()
	mainTT.Frame()
	if got := a.Settings.Peek().General.SidebarTransparency; got != 100 || !settingsTT.HasText("100%") {
		t.Fatalf("after End key, SidebarTransparency = %d, texts = %q", got, settingsTT.Texts())
	}
	if px := mainTT.Image().RGBAAt(10, 10); px.A != 0 {
		t.Fatalf("100%% transparent sidebar pixel = %v, want A=0", px)
	}
	if px := mainTT.Image().RGBAAt(600, 10); px.R != darkEditor.R || px.G != darkEditor.G || px.B != darkEditor.B || px.A != 255 {
		t.Fatalf("reader pixel changed at 100%% sidebar transparency: %v, want %v", px, darkEditor)
	}

	mainTT.SetVibrancy(false)
	mainTT.Frame()
	if px := mainTT.Image().RGBAAt(10, 10); px.A == 0 || px.A == 255 {
		t.Fatalf("non-vibrant transparent window 100%% sidebar pixel = %v, want bounded translucent alpha", px)
	}
	if px := mainTT.Image().RGBAAt(600, 10); px.R != darkEditor.R || px.G != darkEditor.G || px.B != darkEditor.B || px.A != 255 {
		t.Fatalf("non-vibrant reader pixel = %v, want opaque %v", px, darkEditor)
	}

	assertNoReactiveIssues(t, mainTT)
	assertNoReactiveIssues(t, settingsTT)
}

func TestLanguageSwitchingPreservesLiveRenderingAndFollowSystem(t *testing.T) {
	t.Cleanup(func() {
		l10n.SetSystemLocale("")
		l10n.ApplyPreference(settings.LanguageSystem)
	})
	l10n.SetSystemLocale("en")

	dir := t.TempDir()

	var langEvents []string
	var mainTT, settingsTT *ui.Tester
	a := app.New(app.Config{
		OutlineDebounce: 5 * time.Millisecond,
		OnLanguageChanged: func(lang string) {
			langEvents = append(langEvents, lang)
			loc := lang
			if loc == settings.LanguageSystem {
				loc = "en"
			}
			if mainTT != nil {
				mainTT.SetLocale(loc)
			}
			if settingsTT != nil {
				settingsTT.SetLocale(loc)
			}
		},
	})
	t.Cleanup(a.Shutdown)
	a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.Language = settings.LanguageZhCN })
	langEvents = nil

	mdPath := filepath.Join(dir, "lang.md")
	mdContent := strings.Join([]string{
		"# Title Heading",
		"",
		"Body with `inline` and **bold** text.",
		"",
		"> Quoted paragraph",
		"",
		"| Col A | Col B |",
		"| --- | --- |",
		"| v1 | v2 |",
		"",
		"## Second Heading",
		"",
		"End line",
	}, "\n")
	if err := os.WriteFile(mdPath, []byte(mdContent), 0o644); err != nil {
		t.Fatal(err)
	}

	mainTT = ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(mainTT.Close)
	settingsTT = ui.NewTester(NewSettingsView(a), 860, SettingsWindowHeight)
	t.Cleanup(settingsTT.Close)

	a.OpenFile(mdPath)
	waitApp(t, mainTT, func() bool {
		tab := a.ActiveTab()
		return tab != nil && tab.Title == "lang.md"
	})
	mainTT.Frame()
	settingsTT.Frame()

	assertLiveHealthy := func(stage string) {
		t.Helper()
		tab := a.ActiveTab()
		if tab == nil || tab.Editor == nil {
			t.Fatalf("%s: missing active tab editor", stage)
		}
		ed := tab.Editor
		if len(ed.Replacements()) == 0 {
			t.Fatalf("%s: live replacements wiped", stage)
		}
		if len(ed.LineStyles()) == 0 {
			t.Fatalf("%s: live line styles wiped", stage)
		}
		if len(ed.TextBackgrounds()) == 0 {
			t.Fatalf("%s: live text backgrounds wiped", stage)
		}
		if !ed.CursorTextHeight {
			t.Fatalf("%s: CursorTextHeight reset to false", stage)
		}
		if ed.OnInput == nil || ed.OnContextMenu == nil || ed.OnScroll == nil || ed.InputPrefix == nil || ed.TransformTypedText == nil || ed.CompositionRange == nil {
			t.Fatalf("%s: editor callbacks wiped (OnInput=%v OnContextMenu=%v OnScroll=%v InputPrefix=%v Transform=%v Composition=%v)",
				stage, ed.OnInput != nil, ed.OnContextMenu != nil, ed.OnScroll != nil, ed.InputPrefix != nil, ed.TransformTypedText != nil, ed.CompositionRange != nil)
		}
		if ed.Buffer.Language() == nil || ed.Buffer.Language().Name != "Markdown" {
			t.Fatalf("%s: markdown language lost: %v", stage, ed.Buffer.Language())
		}
	}

	assertLiveHealthy("initial zh-Hans")

	// 1. 简体中文 -> English
	if err := settingsTT.Click("语言"); err != nil {
		t.Fatalf("open language select (zh): %v", err)
	}
	if err := settingsTT.Click("English"); err != nil {
		t.Fatalf("pick English: %v", err)
	}
	settingsTT.Frame()
	mainTT.Frame()
	if got := a.Lang.Peek(); got != l10n.En {
		t.Fatalf("after English: lang = %v, want En", got)
	}
	assertLiveHealthy("after zh-Hans -> English")

	// 2. English -> Follow System (系统语言为 en，仍应保持英文)
	if err := settingsTT.Click("Language"); err != nil {
		t.Fatalf("open language select (en): %v", err)
	}
	if err := settingsTT.Click("Follow System"); err != nil {
		t.Fatalf("pick Follow System: %v", err)
	}
	settingsTT.Frame()
	mainTT.Frame()
	if got := a.Settings.Peek().General.Language; got != settings.LanguageSystem {
		t.Fatalf("after Follow System: pref = %q, want empty", got)
	}
	if got := a.Lang.Peek(); got != l10n.En {
		t.Fatalf("after Follow System with en system locale: lang = %v, want En", got)
	}
	assertLiveHealthy("after English -> Follow System")

	// 3. Follow System -> 简体中文
	if err := settingsTT.Click("Language"); err != nil {
		t.Fatalf("open language select (en system): %v", err)
	}
	if err := settingsTT.Click("简体中文"); err != nil {
		t.Fatalf("pick 简体中文: %v", err)
	}
	settingsTT.Frame()
	mainTT.Frame()
	if got := a.Lang.Peek(); got != l10n.Zh {
		t.Fatalf("after 简体中文: lang = %v, want Zh", got)
	}
	assertLiveHealthy("after Follow System -> 简体中文")

	// 4. 简体中文 -> 跟随系统（系统语言为 en，应切回英文且渲染保持正常）
	if err := settingsTT.Click("语言"); err != nil {
		t.Fatalf("open language select (zh again): %v", err)
	}
	if err := settingsTT.Click("跟随系统"); err != nil {
		t.Fatalf("pick 跟随系统: %v", err)
	}
	settingsTT.Frame()
	mainTT.Frame()
	if got := a.Lang.Peek(); got != l10n.En {
		t.Fatalf("after 跟随系统 with en system locale: lang = %v, want En", got)
	}
	assertLiveHealthy("after 简体中文 -> 跟随系统")

	if len(langEvents) != 4 {
		t.Fatalf("OnLanguageChanged events = %v, want 4", langEvents)
	}

	// 验证切换语言后输入和表格块等交互仍生效
	ed := a.ActiveTab().Editor
	end := ed.Buffer.Len()
	ed.Select(end, end)
	mainTT.Frame()
	mainTT.Type(" ok")
	mainTT.Frame()
	if !strings.HasSuffix(ed.Buffer.String(), "End line ok") {
		t.Fatalf("editor input broken after language switch: %q", ed.Buffer.String())
	}
	assertLiveHealthy("after typing post language switch")

	assertNoReactiveIssues(t, mainTT)
	assertNoReactiveIssues(t, settingsTT)
}

func TestWindowFontTracksSettingsAndAppearance(t *testing.T) {
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	var ctx *ui.Context
	tt := ui.NewTester(func() {
		ctx = ui.Current()
		bindWindowTheme(ctx, a, func() bool { return false })
		ui.Text("文件")
	}, 400, 300)
	t.Cleanup(tt.Close)
	for _, tc := range []struct{ family, mode, want string }{
		{settings.FontFamilySystem, settings.ThemeSystem, "system-ui"},
		{settings.FontFamilySerif, settings.ThemeLight, "serif"},
		{"Songti SC", settings.ThemeLight, "Songti SC"},
		{"Songti SC", settings.ThemeDark, "Songti SC"},
		{settings.FontFamilySystem, settings.ThemeDark, "system-ui"},
	} {
		a.UpdateGeneralConfig(func(g *settings.GeneralConfig) { g.FontFamily, g.Theme = tc.family, tc.mode })
		tt.Frame()
		if got := ctx.Theme().Font; got != tc.want {
			t.Fatalf("window font = %q, want %q (%s)", got, tc.want, tc.mode)
		}
	}
	assertNoReactiveIssues(t, tt)
}
