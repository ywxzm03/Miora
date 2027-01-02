package icons

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

//go:embed svg/*.svg
var svgFS embed.FS

var registered = map[string]*ui.SVG{}

// mustLoad 从嵌入目录加载并解析指定名称的 SVG 图标
func mustLoad(name string) *ui.SVG {
	data, err := svgFS.ReadFile("svg/" + name + ".svg")
	if err != nil {
		panic("icons: missing embedded svg " + name + ": " + err.Error())
	}
	icon := ui.MustParseSVG(data)
	registered[name] = icon
	return icon
}

// 应用内统一的 SVG 图标，适配多端展示
var (
	SwitchToOutline = mustLoad("switch-to-outline")
	SwitchToFiles   = mustLoad("switch-to-files")
	Search          = mustLoad("search")

	Folder        = mustLoad("folder")
	FolderOutline = mustLoad("folder-outline")
	Import        = mustLoad("import")
	Plus          = mustLoad("plus")
	Minus         = mustLoad("minus")
	Hourglass     = mustLoad("hourglass")

	ChevronUp    = mustLoad("chevron-up")
	ChevronDown  = mustLoad("chevron-down")
	ChevronRight = mustLoad("chevron-right")
	FileActions  = mustLoad("file-actions")

	Doc   = mustLoad("doc")
	Close = mustLoad("close")

	ImmersiveEnter = mustLoad("immersive-enter")
	ImmersiveExit  = mustLoad("immersive-exit")

	TypewriterOff = mustLoad("typewriter-off")
	TypewriterOn  = mustLoad("typewriter-on")
	SidebarToggle = mustLoad("sidebar-toggle")

	Copy  = mustLoad("copy")
	Check = mustLoad("check")

	Image       = mustLoad("image")
	ImageBroken = mustLoad("image-broken")

	// 选区格式工具条图标
	FormatBold   = mustLoad("format-bold")
	FormatItalic = mustLoad("format-italic")
	FormatCode   = mustLoad("format-code")
	FormatStrike = mustLoad("format-strike")

	// 设置页图标
	Sliders      = mustLoad("sliders")
	Keyboard     = mustLoad("keyboard")
	Info         = mustLoad("info")
	Reset        = mustLoad("reset")
	GitHub       = mustLoad("github")
	ExternalLink = mustLoad("external-link")

	// GitHub Alert 图标 (Octicons 16px, MIT License, Copyright (c) GitHub Inc.)
	AlertNote      = mustLoad("alert-note")
	AlertTip       = mustLoad("alert-tip")
	AlertImportant = mustLoad("alert-important")
	AlertWarning   = mustLoad("alert-warning")
	AlertCaution   = mustLoad("alert-caution")
)
