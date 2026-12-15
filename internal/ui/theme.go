package ui

import (
	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/syntax"
	"mdx/internal/markdownview"
	"mdx/internal/settings"
)

// palette 定义应用配色与尺寸常量。
type palette struct {
	SidebarBg          s.Color
	EditorBg           s.Color
	PillBg             s.Color
	SelectionBg        s.Color
	HoverBg            s.Color
	TextPrimary        s.Color
	TextSecondary      s.Color
	TextMuted          s.Color
	HeaderIcon         s.Color
	OutlineToggleIcon  s.Color
	Chevron            s.Color
	FolderIcon         s.Color
	GuideLine          s.Color
	DirtyDot           s.Color
	BorderSubtle       s.Color
	ButtonBorder       s.Color
	ButtonBorderHover  s.Color
	BrandTileBg        s.Color
	PrimaryButtonHover s.Color
	RecentIcon         s.Color
	RecentIconHover    s.Color
	RecentTitle        s.Color
	RecentTitleHover   s.Color
	RecentPath         s.Color
	CodeBlockHeaderBg  s.Color
	ConflictBg         s.Color
	ConflictBorder     s.Color
	PillRadius         float32
	CardRadius         float32
	TopBarMinHeight    float32
}

var lightPalette = palette{
	SidebarBg:          s.Hex("#F8F8FA"),
	EditorBg:           s.Hex("#FFFFFF"),
	PillBg:             s.Hex("#EAEAEF"),
	SelectionBg:        s.Hex("#E4E4E9"),
	HoverBg:            s.Hex("#F1F1F4"),
	TextPrimary:        s.Hex("#2C2C31"),
	TextSecondary:      s.Hex("#55555B"),
	TextMuted:          s.Hex("#84848A"),
	HeaderIcon:         s.Hex("#3C3C40"),
	OutlineToggleIcon:  s.Hex("#828288"),
	Chevron:            s.Hex("#3A3A3E"),
	FolderIcon:         s.Hex("#9CA1AF"),
	GuideLine:          s.Hex("#C8C7CC"),
	DirtyDot:           s.Hex("#3B82F6"),
	BorderSubtle:       s.Hex("#EAEAEF"),
	ButtonBorder:       s.Hex("#E2E2E8"),
	ButtonBorderHover:  s.Hex("#D4D4DC"),
	BrandTileBg:        s.Hex("#2C2C31"),
	PrimaryButtonHover: s.Hex("#45454B"),
	RecentIcon:         s.Hex("#B3B3B3"),
	RecentIconHover:    s.Hex("#6B6B6B"),
	RecentTitle:        s.Hex("#6B6B6B"),
	RecentTitleHover:   s.Hex("#2E2E2E"),
	RecentPath:         s.Hex("#9E9E9E"),
	CodeBlockHeaderBg:  s.Hex("#F2F2F5"),
	ConflictBg:         s.Hex("#FEF9E7"),
	ConflictBorder:     s.Hex("#F3DF99"),
	PillRadius:         999,
	CardRadius:         8,
	TopBarMinHeight:    44,
}

var selectionHoverBackground = s.Hover(s.Background(lightPalette.HoverBg))

func selectablePillStyle(active bool, base s.Attr) s.Attr {
	if active {
		return s.Of(base, s.Background(lightPalette.SelectionBg), s.TextColor(lightPalette.TextPrimary))
	}
	return s.Of(base, selectionHoverBackground, s.TextColor(lightPalette.TextSecondary))
}

const (
	markdownLetterSpacing float32 = 0.4
	listLineHeight        float32 = 1.58
	listLooseSpacing      float32 = 0.62
	listBulletSize        float32 = 8
)

var (
	listMarkerColor     = s.Hex("#787878")
	editorDarkBlue      = s.Hex("#1554B3")
	editorURLColor      = s.Hex("#000000")
	editorURLHoverColor = s.Hex("#389BFF")
)

func markdownCodeColors() *markdown.CodeColors {
	// 固定浅色语法配色，不随系统深浅外观变化
	cc := &markdown.CodeColors{Text: lightPalette.TextPrimary}
	set := func(k syntax.TokenKind, hex string) {
		cc.Tokens[k].Color = s.Hex(hex)
	}
	set(syntax.TokenKeyword, "#CF222E")
	set(syntax.TokenOperator, "#CF222E")
	set(syntax.TokenType, "#9A4B00")
	set(syntax.TokenFunction, "#6F42C1")
	set(syntax.TokenMeta, "#6F42C1")
	set(syntax.TokenProperty, "#0550AE")
	set(syntax.TokenConstant, "#0550AE")
	set(syntax.TokenNumber, "#0550AE")
	set(syntax.TokenAttribute, "#6F42C1")
	set(syntax.TokenString, "#116329")
	set(syntax.TokenEscape, "#0550AE")
	set(syntax.TokenRegexp, "#0D7A5F")
	set(syntax.TokenTag, "#116329")
	set(syntax.TokenComment, "#7A7F87")
	set(syntax.TokenPunctuation, "#5E626A")
	set(syntax.TokenHeading, "#0550AE")
	set(syntax.TokenLink, "#2563EB")
	set(syntax.TokenCode, "#0550AE")
	set(syntax.TokenInserted, "#116329")
	set(syntax.TokenDeleted, "#A40E26")
	set(syntax.TokenInvalid, "#CF222E")
	cc.Tokens[syntax.TokenComment].Italic = true
	cc.Tokens[syntax.TokenHeading].Bold = true
	cc.Tokens[syntax.TokenStrong].Bold = true
	cc.Tokens[syntax.TokenEmphasis].Italic = true
	return cc
}

func markdownTheme() *markdown.Theme {
	headingInk := s.Hex("#2C2C32")
	return &markdown.Theme{
		FontSize:       17,
		LineHeight:     1.7,
		CodeFont:       "monospace",
		CodeLineHeight: 1.55,
		Text:           s.Hex("#44444A"),
		Muted:          lightPalette.TextMuted,
		Link:           s.Hex("#2563EB"),
		Strong:         s.Hex("#29292E"),
		StrongWeight:   s.Bold,
		Code:           s.Hex("#3A3A40"),
		CodeBackground: s.Hex("#E6E6EB"),
		CodeSize:       0.875,
		InlineCodeSize: 0.88,
		BlockSpacing:   0.9,
		ItemSpacing:    0.22,
		ListIndent:     1.6,
		QuoteBar:       s.Hex("#DCDCE0"),
		QuoteText:      s.Hex("#6B6B72"),
		QuoteBarWidth:  3.5,
		Alerts: [5]markdown.Color{
			s.Hex("#0969DA"),
			s.Hex("#1A7F37"),
			s.Hex("#8250DF"),
			s.Hex("#9A6700"),
			s.Hex("#D1242F"),
		},
		Rule:                s.Hex("#EAEAEF"),
		CodeBlockBackground: s.Hex("#F7F7F9"),
		CodeBlockBorder:     s.Hex("#EAEAEF"),
		CodeBlockRadius:     8,
		CodeBlockPadding:    0.9,
		CodeColors:          markdownCodeColors(),
		TableBorder:         s.Hex("#E5E5EA"),
		TableHeader:         s.Hex("#F7F7F8"),
		TableCellPadding:    [2]float32{0.75, 0.5},
		Mark:                s.RGBA(250, 204, 21, 0.35),
		Checkbox:            s.Hex("#2563EB"),
		Headings: [6]markdown.HeadingStyle{
			{Size: 2.75, Weight: s.Bold, Color: headingInk, Top: 0.9, Bottom: 0.65},
			{Size: 2.15, Weight: s.Bold, Color: headingInk, Top: 1.4, Bottom: 0.55},
			{Size: 1.75, Weight: s.Bold, Color: headingInk, Top: 1.25, Bottom: 0.45},
			{Size: 1.55, Weight: s.Bold, Color: headingInk, Top: 1.15, Bottom: 0.4},
			{Size: 1.34, Weight: s.Weight(650), Color: s.Hex("#45454B"), Top: 1.05, Bottom: 0.34},
			{Size: 1.16, Weight: s.Weight(600), Color: lightPalette.TextSecondary, Top: 0.98, Bottom: 0.3},
		},
	}
}

func markdownThemeFor(gen settings.GeneralConfig) *markdown.Theme {
	gen = gen.Normalized()
	th := markdownTheme()
	th.Font = gen.FontFamily
	th.FontSize = float32(gen.FontSize)
	th.LineHeight = gen.LineHeight
	return th
}

func editorFontFamily(family string) string {
	if family == "" {
		return "system-ui"
	}
	return family
}

func editorTheme(base *ui.Theme) *editor.Theme {
	th := editor.DefaultTheme(base)
	// 固定浅色编辑器配色，URL 高亮由 Markdown 控制器接管
	th.Background = lightPalette.EditorBg
	th.Text = lightPalette.TextPrimary
	th.LineNumber = lightPalette.TextMuted
	th.ActiveLineNumber = lightPalette.TextPrimary
	th.ActiveLine = s.RGBA(0, 0, 0, 0.03)
	th.Selection = s.RGBA(59, 130, 246, 0.16)
	th.InactiveSelection = s.RGBA(59, 130, 246, 0.09)
	th.Cursor = lightPalette.TextPrimary
	th.MatchingBracket = s.RGBA(0, 0, 0, 0.28)
	th.Match = s.RGBA(255, 200, 0, 0.3)
	th.CurrentMatch = s.RGBA(255, 140, 0, 0.45)
	th.Occurrence = s.RGBA(0, 0, 0, 0.06)
	th.IndentGuide = s.RGBA(0, 0, 0, 0.08)
	th.ActiveIndentGuide = s.RGBA(0, 0, 0, 0.18)
	th.WrapGuide = s.RGBA(0, 0, 0, 0.08)
	th.Whitespace = s.RGBA(0, 0, 0, 0.18)
	th.Error = s.Hex("#D1242F")
	th.Warning = s.Hex("#9A6700")
	th.Info = editorDarkBlue
	th.Hint = s.Hex("#6E7781")

	set := func(k editor.TokenKind, c s.Color) {
		th.Tokens[k].Color = c
	}
	set(editor.TokenKeyword, s.Hex("#CF222E"))
	set(editor.TokenOperator, s.Hex("#CF222E"))
	set(editor.TokenType, s.Hex("#9A4B00"))
	set(editor.TokenFunction, s.Hex("#6F42C1"))
	set(editor.TokenMeta, s.Hex("#6F42C1"))
	set(editor.TokenProperty, editorDarkBlue)
	set(editor.TokenConstant, editorDarkBlue)
	set(editor.TokenNumber, editorDarkBlue)
	set(editor.TokenAttribute, editorDarkBlue)
	set(editor.TokenString, editorDarkBlue)
	set(editor.TokenEscape, editorDarkBlue)
	set(editor.TokenRegexp, s.Hex("#116329"))
	set(editor.TokenTag, s.Hex("#116329"))
	set(editor.TokenComment, s.Hex("#6E7781"))
	set(editor.TokenPunctuation, s.Hex("#5E626A"))
	set(editor.TokenHeading, editorDarkBlue)
	set(editor.TokenLink, editorDarkBlue)
	set(editor.TokenBoldLink, editorDarkBlue)
	set(editor.TokenCode, editorDarkBlue)
	set(editor.TokenInserted, s.Hex("#116329"))
	set(editor.TokenDeleted, s.Hex("#A40E26"))
	// URL 常态为黑色，悬停时为浅蓝
	set(editor.TokenVariable, editorURLColor)
	set(editor.TokenInvalid, editorURLHoverColor)
	th.Tokens[editor.TokenComment].Italic = true
	th.Tokens[editor.TokenHeading].Bold = true
	th.Tokens[editor.TokenBoldLink].Bold = true
	th.Tokens[editor.TokenStrong].Bold = true
	th.Tokens[editor.TokenEmphasis].Italic = true
	return th
}

func topBarHeight(bar ui.TitleBar) float32 {
	return max(lightPalette.TopBarMinHeight, bar.Height, bar.Bottom)
}

const readerHeaderMinHeight float32 = 32

func readerHeaderHeight(bar ui.TitleBar) float32 {
	return max(readerHeaderMinHeight, bar.Height, bar.Bottom)
}

const iconButtonSize = 28

func iconButtonStyle() s.Attr {
	return s.Of(
		s.Width(iconButtonSize),
		s.Height(iconButtonSize),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		s.TextColor(lightPalette.TextSecondary),
		s.Hover(s.Background(lightPalette.HoverBg), s.TextColor(lightPalette.TextPrimary)),
	)
}

var popoverMenuAccentBlue = s.Hex("#007AFF")

// popoverMenuTheme 统一白底弹出菜单的配色，不随系统深浅外观变化。
func popoverMenuTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = s.Hex("#FFFFFF")
	t.Border = s.Hex("#E4E4E7")
	t.Text = s.Hex("#1D1D1F")
	t.TextMuted = lightPalette.TextMuted
	t.Accent = popoverMenuAccentBlue
	t.AccentHover = s.Hex("#006CE6")
	t.AccentPressed = s.Hex("#005FCC")
	t.AccentText = s.Hex("#FFFFFF")
	t.InactiveAccent = popoverMenuAccentBlue
	t.Danger = s.Hex("#D92D20")
	return t
}

func stylePopoverMenu(m *ui.Menu) {
	m.Style(
		s.MinWidth(176),
		s.Padding(5),
		s.Radius(12),
		s.Background(s.Hex("#FFFFFF")),
		s.BorderWidth(1),
		s.BorderColor(s.RGBA(0, 0, 0, 0.12)),
		s.Shadow(
			s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.06)},
			s.BoxShadow{Y: 10, Blur: 24, Color: s.RGBA(0, 0, 0, 0.11)},
		),
	)
	m.ItemStyle(
		s.Padding(3, 12),
		s.MinHeight(25),
		s.Radius(7),
		s.FontSize(13),
		s.FontWeight(s.Weight(400)),
	)
	m.SeparatorStyle(
		s.Height(1),
		s.Margin(5, 12),
		s.Background(s.Hex("#E5E5E7")),
	)
}
