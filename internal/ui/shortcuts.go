package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/settings"
)

var uiKeyToToken = map[ui.Key]string{
	ui.KeyEnter:        "Enter",
	ui.KeyEscape:       "Escape",
	ui.KeyBackspace:    "Backspace",
	ui.KeyTab:          "Tab",
	ui.KeySpace:        "Space",
	ui.KeyDelete:       "Delete",
	ui.KeyHome:         "Home",
	ui.KeyEnd:          "End",
	ui.KeyPageUp:       "PageUp",
	ui.KeyPageDown:     "PageDown",
	ui.KeyLeft:         "Left",
	ui.KeyRight:        "Right",
	ui.KeyUp:           "Up",
	ui.KeyDown:         "Down",
	ui.KeyMinus:        "Minus",
	ui.KeyEqual:        "Equal",
	ui.KeyComma:        "Comma",
	ui.KeyPeriod:       "Period",
	ui.KeySlash:        "Slash",
	ui.KeySemicolon:    "Semicolon",
	ui.KeyQuote:        "Quote",
	ui.KeyBracketLeft:  "BracketLeft",
	ui.KeyBracketRight: "BracketRight",
	ui.KeyBackslash:    "Backslash",
	ui.KeyBackquote:    "Backquote",
	ui.KeyF1:           "F1",
	ui.KeyF2:           "F2",
	ui.KeyF3:           "F3",
	ui.KeyF4:           "F4",
	ui.KeyF5:           "F5",
	ui.KeyF6:           "F6",
	ui.KeyF7:           "F7",
	ui.KeyF8:           "F8",
	ui.KeyF9:           "F9",
	ui.KeyF10:          "F10",
	ui.KeyF11:          "F11",
	ui.KeyF12:          "F12",
}

var tokenToUIKey = func() map[string]ui.Key {
	m := make(map[string]ui.Key, len(uiKeyToToken)+36)
	for k, tok := range uiKeyToToken {
		m[tok] = k
	}
	for i := range 26 {
		k := ui.KeyA + ui.Key(i)
		m[string(rune('A'+i))] = k
	}
	for i := range 10 {
		k := ui.Key0 + ui.Key(i)
		m[string(rune('0'+i))] = k
	}
	return m
}()

func uiKeyToken(k ui.Key) string {
	if k >= ui.KeyA && k <= ui.KeyZ {
		return string(rune('A' + k - ui.KeyA))
	}
	if k >= ui.Key0 && k <= ui.Key9 {
		return string(rune('0' + k - ui.Key0))
	}
	return uiKeyToToken[k]
}

// parseShortcut parses a canonical accelerator into platform modifiers and key.
func parseShortcut(accel string) (ui.Modifiers, ui.Key, bool) {
	norm := settings.NormalizeAccelerator(accel)
	if norm == "" {
		return 0, ui.KeyUnknown, false
	}
	var mods ui.Modifiers
	var key ui.Key
	for _, part := range strings.Split(norm, "+") {
		switch part {
		case "CmdOrCtrl":
			mods |= ui.Cmd
		case "Ctrl":
			mods |= ui.Ctrl
		case "Alt":
			mods |= ui.Alt
		case "Shift":
			mods |= ui.Shift
		default:
			k, ok := tokenToUIKey[part]
			if !ok {
				return 0, ui.KeyUnknown, false
			}
			key = k
		}
	}
	if key == ui.KeyUnknown {
		return 0, ui.KeyUnknown, false
	}
	return mods, key, true
}

// isRecordableShortcut reports whether (mods, key) is a valid configurable shortcut.
func isRecordableShortcut(mods ui.Modifiers, key ui.Key) bool {
	if uiKeyToken(key) == "" {
		return false
	}
	mods &= ui.Super | ui.Ctrl | ui.Alt | ui.Shift
	if key >= ui.KeyF1 && key <= ui.KeyF12 {
		return true
	}
	return mods&^ui.Shift != 0
}

// formatShortcutKey serializes a key event into a canonical cross-platform accelerator.
func formatShortcutKey(mods ui.Modifiers, key ui.Key) string {
	tok := uiKeyToken(key)
	if tok == "" {
		return ""
	}
	mods &= ui.Super | ui.Ctrl | ui.Alt | ui.Shift
	parts := make([]string, 0, 5)
	if mods&ui.Cmd != 0 {
		parts = append(parts, "CmdOrCtrl")
	}
	if ui.Cmd != ui.Ctrl && mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	parts = append(parts, tok)
	return settings.NormalizeAccelerator(strings.Join(parts, "+"))
}

// shortcutDisplayText formats a canonical accelerator for display on the current OS.
func shortcutDisplayText(accel string) string {
	mods, key, ok := parseShortcut(accel)
	if !ok {
		return ""
	}
	if text := ui.ShortcutText(mods, key); text != "" {
		return text
	}
	keyLabel := shortcutKeyDisplay(key)
	if keyLabel == "" {
		return settings.MenuAccelerator(accel)
	}
	if ui.Cmd == ui.Super {
		var b strings.Builder
		if mods&ui.Ctrl != 0 {
			b.WriteString("⌃")
		}
		if mods&ui.Alt != 0 {
			b.WriteString("⌥")
		}
		if mods&ui.Shift != 0 {
			b.WriteString("⇧")
		}
		if mods&ui.Super != 0 {
			b.WriteString("⌘")
		}
		b.WriteString(keyLabel)
		return b.String()
	}
	parts := make([]string, 0, 5)
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if mods&ui.Super != 0 {
		parts = append(parts, "Super")
	}
	parts = append(parts, keyLabel)
	return strings.Join(parts, "+")
}

func shortcutKeyDisplay(k ui.Key) string {
	switch k {
	case ui.KeyBackslash:
		return `\`
	case ui.KeySlash:
		return "/"
	case ui.KeyMinus:
		return "-"
	case ui.KeyEqual:
		return "="
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySemicolon:
		return ";"
	case ui.KeyQuote:
		return "'"
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackquote:
		return "`"
	default:
		return uiKeyToken(k)
	}
}

var reservedAppShortcuts = map[string]string{
	"CmdOrCtrl+S":               "保存",
	"CmdOrCtrl+O":               "打开文件",
	"CmdOrCtrl+Shift+O":         "打开文件夹",
	"CmdOrCtrl+W":               "关闭标签页",
	"CmdOrCtrl+Comma":           "设置",
	"CmdOrCtrl+N":               "新建文件",
	"CmdOrCtrl+Z":               "撤销",
	"CmdOrCtrl+Shift+Z":         "重做",
	"CmdOrCtrl+Y":               "重做",
	"CmdOrCtrl+C":               "复制",
	"CmdOrCtrl+Shift+C":         "复制路径",
	"CmdOrCtrl+V":               "粘贴",
	"CmdOrCtrl+X":               "剪切",
	"CmdOrCtrl+A":               "全选",
	"CmdOrCtrl+F":               "查找",
	"CmdOrCtrl+R":               "替换",
	"CmdOrCtrl+Shift+Semicolon": "替换",
	"CmdOrCtrl+Shift+Quote":     "全部替换",
	"CmdOrCtrl+Q":               "退出",
}

func reservedAppShortcutLabel(accel string) (string, bool) {
	label, ok := reservedAppShortcuts[settings.NormalizeAccelerator(accel)]
	if !ok {
		return "", false
	}
	return l10n.T(label), true
}

type parsedShortcutSpec struct {
	id   settings.ActionID
	mods ui.Modifiers
	key  ui.Key
	ok   bool
}

var defaultParsedShortcuts = func() []parsedShortcutSpec {
	specs := settings.ShortcutSpecs()
	out := make([]parsedShortcutSpec, len(specs))
	for i, sp := range specs {
		mods, key, ok := parseShortcut(sp.Default)
		out[i] = parsedShortcutSpec{id: sp.ID, mods: mods, key: key, ok: ok}
	}
	return out
}()

func matchShortcutAction(st settings.Settings, mods ui.Modifiers, key ui.Key) (settings.ActionID, bool) {
	mods &= ui.Super | ui.Ctrl | ui.Alt | ui.Shift
	// 无修饰键的非功能键不可能匹配任何可配置快捷键，直接短路避免逐条解析
	if mods&^ui.Shift == 0 && (key < ui.KeyF1 || key > ui.KeyF12) {
		return "", false
	}
	if len(st.Shortcuts) == 0 {
		for _, sp := range defaultParsedShortcuts {
			if sp.ok && sp.mods == mods && sp.key == key {
				return sp.id, true
			}
		}
		return "", false
	}
	for _, sp := range defaultParsedShortcuts {
		if raw, custom := st.Shortcuts[sp.id]; custom {
			wantMods, wantKey, ok := parseShortcut(raw)
			if ok && wantMods == mods && wantKey == key {
				return sp.id, true
			}
			continue
		}
		if sp.ok && sp.mods == mods && sp.key == key {
			return sp.id, true
		}
	}
	return "", false
}

func isViewAction(id settings.ActionID) bool {
	switch id {
	case settings.ActionImmersiveMode, settings.ActionTypewriterMode, settings.ActionToggleReaderFold:
		return true
	}
	return false
}

func matchViewAction(st settings.Settings, mods ui.Modifiers, key ui.Key) (settings.ActionID, bool) {
	mods &= ui.Super | ui.Ctrl | ui.Alt | ui.Shift
	for _, id := range []settings.ActionID{
		settings.ActionImmersiveMode,
		settings.ActionTypewriterMode,
		settings.ActionToggleReaderFold,
	} {
		wantMods, wantKey, ok := parseShortcut(st.Shortcut(id))
		if ok && wantMods == mods && wantKey == key {
			return id, true
		}
	}
	return "", false
}

func runViewAction(a *app.App, id settings.ActionID) bool {
	switch id {
	case settings.ActionImmersiveMode:
		a.ToggleImmersiveMode()
		return true
	case settings.ActionTypewriterMode:
		a.ToggleTypewriterMode()
		return true
	case settings.ActionToggleReaderFold:
		a.ToggleSidebarOpen()
		return true
	default:
		return false
	}
}
