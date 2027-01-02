package settings

import (
	"maps"
	"math"
	"runtime"
	"slices"
	"strings"
)

// Section identifies a navigation page in the Settings view.
type Section uint8

const (
	SectionGeneral Section = iota
	SectionShortcuts
	SectionAbout
)

// ShortcutCategory groups shortcut items in Settings.
type ShortcutCategory string

const (
	CategoryQuickCreate ShortcutCategory = "quick_create"
	CategoryHeading     ShortcutCategory = "heading"
	CategoryInline      ShortcutCategory = "inline"
	CategoryBlock       ShortcutCategory = "block"
	CategoryView        ShortcutCategory = "view"
)

// ShortcutCategoryMeta describes a display group for shortcuts.
type ShortcutCategoryMeta struct {
	ID    ShortcutCategory
	Label string
}

var shortcutCategories = []ShortcutCategoryMeta{
	{ID: CategoryQuickCreate, Label: "快速创建"},
	{ID: CategoryHeading, Label: "标题与段落"},
	{ID: CategoryInline, Label: "行内格式"},
	{ID: CategoryBlock, Label: "块级元素"},
	{ID: CategoryView, Label: "视图与阅读"},
}

// ShortcutCategories returns all shortcut groups in display order.
func ShortcutCategories() []ShortcutCategoryMeta {
	return slices.Clone(shortcutCategories)
}

// ActionID uniquely identifies a configurable shortcut action.
type ActionID string

const (
	// 标题与段落
	ActionHeading1  ActionID = "heading_1"
	ActionHeading2  ActionID = "heading_2"
	ActionHeading3  ActionID = "heading_3"
	ActionHeading4  ActionID = "heading_4"
	ActionHeading5  ActionID = "heading_5"
	ActionHeading6  ActionID = "heading_6"
	ActionParagraph ActionID = "paragraph"

	// 行内格式
	ActionBold          ActionID = "bold"
	ActionItalic        ActionID = "italic"
	ActionStrikethrough ActionID = "strikethrough"
	ActionInlineCode    ActionID = "inline_code"
	ActionLink          ActionID = "link"
	ActionImage         ActionID = "image"
	ActionInlineMath    ActionID = "inline_math"
	ActionFootnote      ActionID = "footnote"

	// 块级元素
	ActionUnorderedList  ActionID = "unordered_list"
	ActionOrderedList    ActionID = "ordered_list"
	ActionTaskList       ActionID = "task_list"
	ActionBlockquote     ActionID = "blockquote"
	ActionCodeBlock      ActionID = "code_block"
	ActionMathBlock      ActionID = "math_block"
	ActionTable          ActionID = "table"
	ActionHorizontalRule ActionID = "horizontal_rule"
	ActionAlert          ActionID = "alert"
	ActionMermaid        ActionID = "mermaid"
	ActionDetails        ActionID = "details"

	// 视图与阅读
	ActionImmersiveMode    ActionID = "immersive_mode"
	ActionTypewriterMode   ActionID = "typewriter_mode"
	ActionToggleReaderFold ActionID = "toggle_reader_fold"
)

// ShortcutSpec describes one configurable command and its default accelerator.
type ShortcutSpec struct {
	ID       ActionID
	Category ShortcutCategory
	Label    string
	Default  string
}

func defaultImageShortcut() string {
	if runtime.GOOS == "darwin" {
		return "CmdOrCtrl+Ctrl+I"
	}
	return "CmdOrCtrl+Shift+I"
}

var shortcutSpecs = []ShortcutSpec{
	// 快速创建
	{ID: ActionUnorderedList, Category: CategoryQuickCreate, Label: "无序列表"},
	{ID: ActionOrderedList, Category: CategoryQuickCreate, Label: "有序列表"},
	{ID: ActionTaskList, Category: CategoryQuickCreate, Label: "任务列表"},
	{ID: ActionTable, Category: CategoryQuickCreate, Label: "表格", Default: "CmdOrCtrl+Alt+T"},
	{ID: ActionCodeBlock, Category: CategoryQuickCreate, Label: "代码块", Default: "CmdOrCtrl+Alt+C"},
	{ID: ActionMathBlock, Category: CategoryQuickCreate, Label: "公式块", Default: "CmdOrCtrl+Alt+B"},
	{ID: ActionImage, Category: CategoryQuickCreate, Label: "图片", Default: defaultImageShortcut()},
	{ID: ActionBlockquote, Category: CategoryQuickCreate, Label: "引用块"},
	{ID: ActionHorizontalRule, Category: CategoryQuickCreate, Label: "水平分割线", Default: "CmdOrCtrl+Alt+Minus"},

	// 标题与段落
	{ID: ActionHeading1, Category: CategoryHeading, Label: "一级标题"},
	{ID: ActionHeading2, Category: CategoryHeading, Label: "二级标题"},
	{ID: ActionHeading3, Category: CategoryHeading, Label: "三级标题"},
	{ID: ActionHeading4, Category: CategoryHeading, Label: "四级标题"},
	{ID: ActionHeading5, Category: CategoryHeading, Label: "五级标题"},
	{ID: ActionHeading6, Category: CategoryHeading, Label: "六级标题"},
	{ID: ActionParagraph, Category: CategoryHeading, Label: "普通段落"},

	// 行内格式
	{ID: ActionBold, Category: CategoryInline, Label: "加粗", Default: "CmdOrCtrl+B"},
	{ID: ActionItalic, Category: CategoryInline, Label: "斜体", Default: "CmdOrCtrl+I"},
	{ID: ActionStrikethrough, Category: CategoryInline, Label: "删除线", Default: "CmdOrCtrl+U"},
	{ID: ActionInlineCode, Category: CategoryInline, Label: "行内代码", Default: "CmdOrCtrl+E"},
	{ID: ActionLink, Category: CategoryInline, Label: "链接"},
	{ID: ActionInlineMath, Category: CategoryInline, Label: "行内公式"},
	{ID: ActionFootnote, Category: CategoryInline, Label: "脚注"},

	// 块级元素
	{ID: ActionAlert, Category: CategoryBlock, Label: "提示框"},
	{ID: ActionMermaid, Category: CategoryBlock, Label: "Mermaid 图表"},
	{ID: ActionDetails, Category: CategoryBlock, Label: "折叠块"},

	// 视图与阅读
	{ID: ActionToggleReaderFold, Category: CategoryView, Label: "折叠 / 展开阅读页"},
	{ID: ActionImmersiveMode, Category: CategoryView, Label: "沉浸模式", Default: "CmdOrCtrl+Shift+Enter"},
	{ID: ActionTypewriterMode, Category: CategoryView, Label: "打字机模式", Default: "CmdOrCtrl+Shift+P"},
}

var shortcutSpecMap = func() map[ActionID]ShortcutSpec {
	m := make(map[ActionID]ShortcutSpec, len(shortcutSpecs))
	for _, sp := range shortcutSpecs {
		m[sp.ID] = sp
	}
	return m
}()

// ShortcutSpecs returns all configurable shortcut definitions in display order.
func ShortcutSpecs() []ShortcutSpec {
	return slices.Clone(shortcutSpecs)
}

// SpecByID returns the shortcut definition for id.
func SpecByID(id ActionID) (ShortcutSpec, bool) {
	sp, ok := shortcutSpecMap[id]
	return sp, ok
}

const (
	DefaultFontSize     = 15
	MinFontSize         = 12
	MaxFontSize         = 28
	DefaultLineHeight   = float32(1.7)
	MinLineHeight       = float32(1.2)
	MaxLineHeight       = float32(2.4)
	DefaultReadingWidth = 760
	MinReadingWidth     = 600
	MaxReadingWidth     = 1400

	DefaultSidebarTransparency = 0
	MinSidebarTransparency     = 0
	MaxSidebarTransparency     = 100

	FontFamilySystem = ""
	FontFamilySerif  = "serif"

	LanguageSystem = ""
	LanguageZhCN   = "zh-Hans"
	LanguageEn     = "en"

	ThemeSystem = ""
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

// GeneralConfig stores theme, language, typography, reading layout, and editing preferences.
type GeneralConfig struct {
	Theme               string  `json:"theme,omitempty"`
	SidebarTransparency int     `json:"sidebar_transparency,omitempty"`
	Language            string  `json:"language,omitempty"`
	FontSize            int     `json:"font_size,omitempty"`
	FontFamily          string  `json:"font_family"`
	LineHeight          float32 `json:"line_height,omitempty"`
	ReadingWidth        int     `json:"reading_width,omitempty"`
	CursorMotion        bool    `json:"cursor_motion"`
	AutoSave            bool    `json:"auto_save"`
	PersistNewItems     bool    `json:"persist_new_items"`
	TypewriterMode      bool    `json:"typewriter_mode"`
}

// DefaultGeneral returns the default General settings.
func DefaultGeneral() GeneralConfig {
	return GeneralConfig{
		Theme:               ThemeSystem,
		SidebarTransparency: DefaultSidebarTransparency,
		Language:            LanguageSystem,
		FontSize:            DefaultFontSize,
		FontFamily:          FontFamilySystem,
		LineHeight:          DefaultLineHeight,
		ReadingWidth:        DefaultReadingWidth,
		CursorMotion:        true,
		AutoSave:            false,
		PersistNewItems:     true,
		TypewriterMode:      false,
	}
}

// Normalized clamps and fills zero values in g from defaults.
func (g GeneralConfig) Normalized() GeneralConfig {
	out := g
	out.Theme = normalizeTheme(out.Theme)
	out.SidebarTransparency = min(MaxSidebarTransparency, max(MinSidebarTransparency, out.SidebarTransparency))
	out.Language = normalizeLanguage(out.Language)
	if out.FontSize == 0 {
		out.FontSize = DefaultFontSize
	} else {
		out.FontSize = min(MaxFontSize, max(MinFontSize, out.FontSize))
	}
	out.FontFamily = strings.TrimSpace(out.FontFamily)
	if out.LineHeight <= 0 {
		out.LineHeight = DefaultLineHeight
	} else {
		rounded := float32(math.Round(float64(out.LineHeight)*100) / 100)
		out.LineHeight = min(MaxLineHeight, max(MinLineHeight, rounded))
	}
	if out.ReadingWidth == 0 {
		out.ReadingWidth = DefaultReadingWidth
	} else {
		out.ReadingWidth = min(MaxReadingWidth, max(MinReadingWidth, out.ReadingWidth))
	}
	return out
}

func normalizeTheme(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ThemeLight:
		return ThemeLight
	case ThemeDark:
		return ThemeDark
	default:
		return ThemeSystem
	}
}

func normalizeLanguage(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "zh", "zh-cn", "zh-hans":
		return LanguageZhCN
	case "en", "en-us", "en-gb":
		return LanguageEn
	default:
		return LanguageSystem
	}
}

// UpdateConfig stores automatic update preferences.
type UpdateConfig struct {
	AutoCheck     bool  `json:"auto_check"`
	AutoDownload  bool  `json:"auto_download"`
	LastCheckUnix int64 `json:"last_check_unix,omitempty"`
}

// DefaultUpdates returns the default automatic update preferences.
func DefaultUpdates() UpdateConfig {
	return UpdateConfig{
		AutoCheck:    true,
		AutoDownload: true,
	}
}

// Settings holds all persisted user settings for Miora.
type Settings struct {
	General   GeneralConfig       `json:"general,omitempty"`
	Updates   UpdateConfig        `json:"updates"`
	Shortcuts map[ActionID]string `json:"shortcuts,omitempty"`
}

// Default returns the default Miora settings.
func Default() Settings {
	shortcuts := make(map[ActionID]string, len(shortcutSpecs))
	for _, sp := range shortcutSpecs {
		shortcuts[sp.ID] = NormalizeAccelerator(sp.Default)
	}
	return Settings{
		General:   DefaultGeneral(),
		Updates:   DefaultUpdates(),
		Shortcuts: shortcuts,
	}
}

// Clone returns a deep copy of s.
func (s Settings) Clone() Settings {
	out := s
	out.Shortcuts = maps.Clone(s.Shortcuts)
	return out
}

// Normalized returns a copy with missing shortcut keys and general fields filled from defaults.
// An explicit empty string for a known ActionID is preserved as intentionally unbound.
func (s Settings) Normalized() Settings {
	def := Default()
	out := Settings{
		General:   s.General.Normalized(),
		Updates:   s.Updates,
		Shortcuts: make(map[ActionID]string, len(shortcutSpecs)),
	}
	for _, sp := range shortcutSpecs {
		if raw, ok := s.Shortcuts[sp.ID]; ok {
			out.Shortcuts[sp.ID] = NormalizeAccelerator(raw)
		} else {
			out.Shortcuts[sp.ID] = def.Shortcuts[sp.ID]
		}
	}
	return out
}

// Shortcut returns the effective normalized accelerator for id.
func (s Settings) Shortcut(id ActionID) string {
	if v, ok := s.Shortcuts[id]; ok {
		return NormalizeAccelerator(v)
	}
	if sp, ok := shortcutSpecMap[id]; ok {
		return NormalizeAccelerator(sp.Default)
	}
	return ""
}

// IsShortcutModified reports whether id differs from its default binding.
func (s Settings) IsShortcutModified(id ActionID) bool {
	sp, ok := shortcutSpecMap[id]
	if !ok {
		return false
	}
	return s.Shortcut(id) != NormalizeAccelerator(sp.Default)
}

// HasModifiedShortcuts reports whether any shortcut differs from defaults.
func (s Settings) HasModifiedShortcuts() bool {
	for _, sp := range shortcutSpecs {
		if s.IsShortcutModified(sp.ID) {
			return true
		}
	}
	return false
}

// ConflictWith checks whether another configurable action already binds accel.
func (s Settings) ConflictWith(id ActionID, accel string) (ShortcutSpec, bool) {
	norm := NormalizeAccelerator(accel)
	if norm == "" {
		return ShortcutSpec{}, false
	}
	for _, sp := range shortcutSpecs {
		if sp.ID == id {
			continue
		}
		if s.Shortcut(sp.ID) == norm {
			return sp, true
		}
	}
	return ShortcutSpec{}, false
}

// NormalizeAccelerator canonicalizes modifier order and key names (e.g. "CmdOrCtrl+Shift+Enter").
func NormalizeAccelerator(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, "+")
	var hasCmd, hasCtrl, hasAlt, hasShift bool
	var key string
	for _, part := range parts {
		tok := strings.TrimSpace(part)
		if tok == "" {
			continue
		}
		switch strings.ToLower(tok) {
		case "cmdorctrl", "commandorcontrol", "cmd", "command", "super", "meta":
			hasCmd = true
		case "ctrl", "control":
			hasCtrl = true
		case "alt", "option", "opt":
			hasAlt = true
		case "shift":
			hasShift = true
		default:
			key = normalizeKeyToken(tok)
		}
	}
	if key == "" {
		return ""
	}
	out := make([]string, 0, 5)
	if hasCmd {
		out = append(out, "CmdOrCtrl")
	}
	if hasCtrl {
		out = append(out, "Ctrl")
	}
	if hasAlt {
		out = append(out, "Alt")
	}
	if hasShift {
		out = append(out, "Shift")
	}
	out = append(out, key)
	return strings.Join(out, "+")
}

func normalizeKeyToken(tok string) string {
	if len(tok) == 1 {
		c := tok[0]
		if c >= 'a' && c <= 'z' {
			return strings.ToUpper(tok)
		}
		if c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			return tok
		}
		switch c {
		case '\\':
			return "Backslash"
		case '.':
			return "Period"
		case ',':
			return "Comma"
		case '/':
			return "Slash"
		case ';':
			return "Semicolon"
		case '\'':
			return "Quote"
		case '[':
			return "BracketLeft"
		case ']':
			return "BracketRight"
		case '`':
			return "Backquote"
		case '-':
			return "Minus"
		case '=':
			return "Equal"
		}
	}
	switch strings.ToLower(tok) {
	case "enter", "return":
		return "Enter"
	case "escape", "esc":
		return "Escape"
	case "backspace":
		return "Backspace"
	case "tab":
		return "Tab"
	case "space":
		return "Space"
	case "delete", "del":
		return "Delete"
	case "home":
		return "Home"
	case "end":
		return "End"
	case "pageup":
		return "PageUp"
	case "pagedown":
		return "PageDown"
	case "left", "arrowleft":
		return "Left"
	case "right", "arrowright":
		return "Right"
	case "up", "arrowup":
		return "Up"
	case "down", "arrowdown":
		return "Down"
	case "minus":
		return "Minus"
	case "equal", "plus":
		return "Equal"
	case "comma":
		return "Comma"
	case "period":
		return "Period"
	case "slash":
		return "Slash"
	case "semicolon":
		return "Semicolon"
	case "quote":
		return "Quote"
	case "bracketleft":
		return "BracketLeft"
	case "bracketright":
		return "BracketRight"
	case "backslash":
		return "Backslash"
	case "backquote":
		return "Backquote"
	case "f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12":
		return strings.ToUpper(tok)
	default:
		return ""
	}
}

// MenuAccelerator converts a normalized accelerator into Electron/MyGo menu accelerator syntax.
func MenuAccelerator(accel string) string {
	norm := NormalizeAccelerator(accel)
	if norm == "" {
		return ""
	}
	parts := strings.Split(norm, "+")
	last := len(parts) - 1
	switch parts[last] {
	case "Minus":
		parts[last] = "-"
	case "Equal":
		parts[last] = "="
	case "Comma":
		parts[last] = ","
	case "Period":
		parts[last] = "."
	case "Slash":
		parts[last] = "/"
	case "Semicolon":
		parts[last] = ";"
	case "Quote":
		parts[last] = "'"
	case "BracketLeft":
		parts[last] = "["
	case "BracketRight":
		parts[last] = "]"
	case "Backslash":
		parts[last] = `\`
	case "Backquote":
		parts[last] = "`"
	}
	return strings.Join(parts, "+")
}
