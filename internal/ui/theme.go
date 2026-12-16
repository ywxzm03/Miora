package ui

import (
	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/syntax"
	"mdx/internal/app"
	"mdx/internal/markdownview"
	"mdx/internal/settings"
)

func ld(light, dark string) s.Color {
	return s.LightDark(s.Hex(light), s.Hex(dark))
}

// palette 定义应用浅色与深色双主题的语义配色与尺寸常量。
type palette struct {
	SidebarBg          s.Color
	EditorBg           s.Color
	CardBg             s.Color
	SurfaceElevated    s.Color
	ControlBg          s.Color
	ControlHoverBg     s.Color
	PillBg             s.Color
	SelectionBg        s.Color
	HoverBg            s.Color
	RowHoverBg         s.Color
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
	PrimaryText        s.Color
	PrimaryHint        s.Color
	EmptyBrandMark     s.Color
	RecentIcon         s.Color
	RecentIconHover    s.Color
	RecentTitle        s.Color
	RecentTitleHover   s.Color
	RecentPath         s.Color
	CodeBlockHeaderBg  s.Color
	ConflictBg         s.Color
	ConflictBorder     s.Color
	DangerBg           s.Color
	DangerBorder       s.Color
	DangerText         s.Color
	SuccessIcon        s.Color
	BackdropOverlay    s.Color
	PopoverBorder      s.Color
	PopoverShadow1     s.Color
	PopoverShadow2     s.Color
	PopoverSeparator   s.Color
	PillRadius         float32
	CardRadius         float32
	TopBarMinHeight    float32
}

var appPalette = palette{
	SidebarBg:          ld("#F8F8FA", "#151619"),
	EditorBg:           ld("#FFFFFF", "#1B1C1F"),
	CardBg:             ld("#FBFBFC", "#202125"),
	SurfaceElevated:    ld("#FFFFFF", "#232428"),
	ControlBg:          ld("#FFFFFF", "#24252A"),
	ControlHoverBg:     ld("#FAFAFC", "#2B2D34"),
	PillBg:             ld("#EAEAEF", "#2A2C32"),
	SelectionBg:        ld("#E4E4E9", "#2F3138"),
	HoverBg:            ld("#F1F1F4", "#26272C"),
	RowHoverBg:         ld("#F4F4F7", "#272930"),
	TextPrimary:        ld("#2C2C31", "#ECEEF2"),
	TextSecondary:      ld("#55555B", "#A8ACB6"),
	TextMuted:          ld("#84848A", "#7C808B"),
	HeaderIcon:         ld("#3C3C40", "#C8CCD5"),
	OutlineToggleIcon:  ld("#828288", "#8B909C"),
	Chevron:            ld("#3A3A3E", "#B4B8C2"),
	FolderIcon:         ld("#9CA1AF", "#7D8596"),
	GuideLine:          ld("#C8C7CC", "#383A42"),
	DirtyDot:           ld("#3B82F6", "#60A5FA"),
	BorderSubtle:       ld("#EAEAEF", "#2B2D33"),
	ButtonBorder:       ld("#E2E2E8", "#35373F"),
	ButtonBorderHover:  ld("#D4D4DC", "#474A54"),
	BrandTileBg:        ld("#2C2C31", "#ECEEF2"),
	PrimaryButtonHover: ld("#45454B", "#FFFFFF"),
	PrimaryText:        ld("#FFFFFF", "#1B1C1F"),
	PrimaryHint:        s.LightDark(s.RGBA(255, 255, 255, 0.55), s.RGBA(27, 28, 31, 0.55)),
	EmptyBrandMark:     s.LightDark(s.RGBA(44, 44, 49, 0.06), s.RGBA(236, 238, 242, 0.07)),
	RecentIcon:         ld("#B3B3B3", "#686C78"),
	RecentIconHover:    ld("#6B6B6B", "#C4C8D2"),
	RecentTitle:        ld("#6B6B6B", "#B8BCC6"),
	RecentTitleHover:   ld("#2E2E2E", "#F0F2F5"),
	RecentPath:         ld("#9E9E9E", "#767B87"),
	CodeBlockHeaderBg:  ld("#F2F2F5", "#1F2026"),
	ConflictBg:         ld("#FEF9E7", "#2D2514"),
	ConflictBorder:     ld("#F3DF99", "#5C481C"),
	DangerBg:           ld("#FEF2F2", "#2D1A1C"),
	DangerBorder:       ld("#FECACA", "#6B262B"),
	DangerText:         ld("#B91C1C", "#FCA5A5"),
	SuccessIcon:        ld("#16A34A", "#4ADE80"),
	BackdropOverlay:    s.LightDark(s.RGBA(18, 18, 24, 0.22), s.RGBA(0, 0, 0, 0.52)),
	PopoverBorder:      s.LightDark(s.RGBA(0, 0, 0, 0.12), s.RGBA(255, 255, 255, 0.12)),
	PopoverShadow1:     s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(0, 0, 0, 0.30)),
	PopoverShadow2:     s.LightDark(s.RGBA(0, 0, 0, 0.11), s.RGBA(0, 0, 0, 0.48)),
	PopoverSeparator:   ld("#E5E5E7", "#32343D"),
	PillRadius:         999,
	CardRadius:         8,
	TopBarMinHeight:    44,
}

var selectionHoverBackground = s.Hover(s.Background(appPalette.HoverBg))

func selectablePillStyle(active bool, base s.Attr) s.Attr {
	if active {
		return s.Of(base, s.Background(appPalette.SelectionBg), s.TextColor(appPalette.TextPrimary))
	}
	return s.Of(base, selectionHoverBackground, s.TextColor(appPalette.TextSecondary))
}

const (
	markdownLetterSpacing float32 = 0.4
	listLineHeight        float32 = 1.58
	listLooseSpacing      float32 = 0.62
	listBulletSize        float32 = 8
)

var (
	listMarkerColor     = ld("#787878", "#9EA3B0")
	editorDarkBlue      = ld("#1554B3", "#7CB7FF")
	editorURLColor      = ld("#000000", "#E6E8EE")
	editorURLHoverColor = ld("#389BFF", "#60A5FA")
)

func markdownCodeColors() *markdown.CodeColors {
	cc := &markdown.CodeColors{Text: ld("#2C2C31", "#E4E6EC")}
	set := func(k syntax.TokenKind, light, dark string) {
		cc.Tokens[k].Color = ld(light, dark)
	}
	set(syntax.TokenKeyword, "#CF222E", "#FF7B72")
	set(syntax.TokenOperator, "#CF222E", "#FF7B72")
	set(syntax.TokenType, "#9A4B00", "#FFA657")
	set(syntax.TokenFunction, "#6F42C1", "#D2A8FF")
	set(syntax.TokenMeta, "#6F42C1", "#D2A8FF")
	set(syntax.TokenProperty, "#0550AE", "#79C0FF")
	set(syntax.TokenConstant, "#0550AE", "#79C0FF")
	set(syntax.TokenNumber, "#0550AE", "#79C0FF")
	set(syntax.TokenAttribute, "#6F42C1", "#D2A8FF")
	set(syntax.TokenString, "#116329", "#8CE99A")
	set(syntax.TokenEscape, "#0550AE", "#79C0FF")
	set(syntax.TokenRegexp, "#0D7A5F", "#7EE787")
	set(syntax.TokenTag, "#116329", "#7EE787")
	set(syntax.TokenComment, "#7A7F87", "#8B949E")
	set(syntax.TokenPunctuation, "#5E626A", "#A8B0BC")
	set(syntax.TokenHeading, "#0550AE", "#79C0FF")
	set(syntax.TokenLink, "#2563EB", "#60A5FA")
	set(syntax.TokenCode, "#0550AE", "#79C0FF")
	set(syntax.TokenInserted, "#116329", "#7EE787")
	set(syntax.TokenDeleted, "#A40E26", "#FF7B72")
	set(syntax.TokenInvalid, "#CF222E", "#FF7B72")
	cc.Tokens[syntax.TokenComment].Italic = true
	cc.Tokens[syntax.TokenHeading].Bold = true
	cc.Tokens[syntax.TokenStrong].Bold = true
	cc.Tokens[syntax.TokenEmphasis].Italic = true
	return cc
}

func markdownTheme() *markdown.Theme {
	headingInk := ld("#2C2C32", "#F2F3F6")
	return &markdown.Theme{
		FontSize:       17,
		LineHeight:     1.7,
		CodeFont:       "monospace",
		CodeLineHeight: 1.55,
		Text:           ld("#44444A", "#D8DBE2"),
		Muted:          appPalette.TextMuted,
		Link:           ld("#2563EB", "#60A5FA"),
		Strong:         ld("#29292E", "#F4F5F7"),
		StrongWeight:   s.Bold,
		Code:           ld("#3A3A40", "#E6E8EE"),
		CodeBackground: ld("#E6E6EB", "#2B2D35"),
		CodeSize:       0.875,
		InlineCodeSize: 0.88,
		BlockSpacing:   0.9,
		ItemSpacing:    0.22,
		ListIndent:     1.6,
		QuoteBar:       ld("#DCDCE0", "#434652"),
		QuoteText:      ld("#6B6B72", "#A5AAB6"),
		QuoteBarWidth:  3.5,
		Alerts: [5]markdown.Color{
			ld("#0969DA", "#58A6FF"),
			ld("#1A7F37", "#3FB950"),
			ld("#8250DF", "#BC8CFF"),
			ld("#9A6700", "#E3B341"),
			ld("#D1242F", "#F85149"),
		},
		Rule:                ld("#EAEAEF", "#30323B"),
		CodeBlockBackground: ld("#F7F7F9", "#16171B"),
		CodeBlockBorder:     ld("#EAEAEF", "#2B2D33"),
		CodeBlockRadius:     8,
		CodeBlockPadding:    0.9,
		CodeColors:          markdownCodeColors(),
		TableBorder:         ld("#E5E5EA", "#33353E"),
		TableHeader:         ld("#F7F7F8", "#23252B"),
		TableCellPadding:    [2]float32{0.75, 0.5},
		Mark:                s.LightDark(s.RGBA(250, 204, 21, 0.35), s.RGBA(234, 179, 8, 0.28)),
		Checkbox:            ld("#2563EB", "#3B82F6"),
		Headings: [6]markdown.HeadingStyle{
			{Size: 2.75, Weight: s.Bold, Color: headingInk, Top: 0.9, Bottom: 0.65},
			{Size: 2.15, Weight: s.Bold, Color: headingInk, Top: 1.4, Bottom: 0.55},
			{Size: 1.75, Weight: s.Bold, Color: headingInk, Top: 1.25, Bottom: 0.45},
			{Size: 1.55, Weight: s.Bold, Color: headingInk, Top: 1.15, Bottom: 0.4},
			{Size: 1.34, Weight: s.Weight(650), Color: ld("#45454B", "#DCDFE6"), Top: 1.05, Bottom: 0.34},
			{Size: 1.16, Weight: s.Weight(600), Color: appPalette.TextSecondary, Top: 0.98, Bottom: 0.3},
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
	// 所有颜色采用 LightDark 双色对，窗口切换浅色/深色时自动解析
	th.Background = appPalette.EditorBg
	th.Text = appPalette.TextPrimary
	th.LineNumber = appPalette.TextMuted
	th.ActiveLineNumber = appPalette.TextPrimary
	th.ActiveLine = s.LightDark(s.RGBA(0, 0, 0, 0.03), s.RGBA(255, 255, 255, 0.04))
	th.Selection = s.LightDark(s.RGBA(59, 130, 246, 0.16), s.RGBA(96, 165, 250, 0.28))
	th.InactiveSelection = s.LightDark(s.RGBA(59, 130, 246, 0.09), s.RGBA(96, 165, 250, 0.16))
	th.Cursor = appPalette.TextPrimary
	th.MatchingBracket = s.LightDark(s.RGBA(0, 0, 0, 0.28), s.RGBA(255, 255, 255, 0.32))
	th.Match = ld("#FDD47E", "#124957")
	th.MatchBorder = s.LightDark(s.Transparent, s.Hex("#1E758A"))
	th.CurrentMatch = ld("#A6D2FF", "#214283")
	th.CurrentMatchBorder = ld("#080808", "#CED0D5")
	th.Occurrence = s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.09))
	th.IndentGuide = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.08))
	th.ActiveIndentGuide = s.LightDark(s.RGBA(0, 0, 0, 0.18), s.RGBA(255, 255, 255, 0.2))
	th.WrapGuide = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.08))
	th.Whitespace = s.LightDark(s.RGBA(0, 0, 0, 0.18), s.RGBA(255, 255, 255, 0.2))
	th.Error = ld("#D1242F", "#F85149")
	th.Warning = ld("#9A6700", "#E3B341")
	th.Info = editorDarkBlue
	th.Hint = ld("#6E7781", "#8B949E")

	set := func(k editor.TokenKind, c s.Color) {
		th.Tokens[k].Color = c
	}
	set(editor.TokenKeyword, ld("#CF222E", "#FF7B72"))
	set(editor.TokenOperator, ld("#CF222E", "#FF7B72"))
	set(editor.TokenType, ld("#9A4B00", "#FFA657"))
	set(editor.TokenFunction, ld("#6F42C1", "#D2A8FF"))
	set(editor.TokenMeta, ld("#6F42C1", "#D2A8FF"))
	set(editor.TokenProperty, editorDarkBlue)
	set(editor.TokenConstant, editorDarkBlue)
	set(editor.TokenNumber, editorDarkBlue)
	set(editor.TokenAttribute, editorDarkBlue)
	set(editor.TokenString, ld("#1554B3", "#8CE99A"))
	set(editor.TokenEscape, editorDarkBlue)
	set(editor.TokenRegexp, ld("#116329", "#7EE787"))
	set(editor.TokenTag, ld("#116329", "#7EE787"))
	set(editor.TokenComment, ld("#6E7781", "#8B949E"))
	set(editor.TokenPunctuation, ld("#5E626A", "#A8B0BC"))
	set(editor.TokenHeading, editorDarkBlue)
	set(editor.TokenLink, ld("#1554B3", "#60A5FA"))
	set(editor.TokenBoldLink, ld("#1554B3", "#60A5FA"))
	set(editor.TokenCode, editorDarkBlue)
	set(editor.TokenInserted, ld("#116329", "#7EE787"))
	set(editor.TokenDeleted, ld("#A40E26", "#FF7B72"))
	// URL 常态随正文高亮，悬停时为浅蓝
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
	return max(appPalette.TopBarMinHeight, bar.Height, bar.Bottom)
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
		s.TextColor(appPalette.TextSecondary),
		s.Hover(s.Background(appPalette.HoverBg), s.TextColor(appPalette.TextPrimary)),
	)
}

var (
	popoverMenuAccentBlue = s.Hex("#007AFF")
	mdxLightUITheme       = newMDXLightTheme()
	mdxDarkUITheme        = newMDXDarkTheme()
)

func newMDXLightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = s.Hex("#FFFFFF")
	t.Surface = s.Hex("#FFFFFF")
	t.SurfaceHover = s.Hex("#F1F1F4")
	t.SurfacePressed = s.Hex("#E4E4E9")
	t.Border = s.Hex("#E2E2E8")
	t.Text = s.Hex("#1D1D1F")
	t.TextMuted = s.Hex("#84848A")
	t.Accent = popoverMenuAccentBlue
	t.AccentHover = s.Hex("#006CE6")
	t.AccentPressed = s.Hex("#005FCC")
	t.AccentText = s.Hex("#FFFFFF")
	t.InactiveAccent = popoverMenuAccentBlue
	t.Danger = s.Hex("#D92D20")
	return t
}

func newMDXDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#1B1C1F")
	t.Surface = s.Hex("#24252A")
	t.SurfaceHover = s.Hex("#2C2E35")
	t.SurfacePressed = s.Hex("#353841")
	t.Border = s.Hex("#35373F")
	t.Text = s.Hex("#ECEEF2")
	t.TextMuted = s.Hex("#888C98")
	t.Accent = popoverMenuAccentBlue
	t.AccentHover = s.Hex("#1E88FF")
	t.AccentPressed = s.Hex("#0066D6")
	t.AccentText = s.Hex("#FFFFFF")
	t.InactiveAccent = popoverMenuAccentBlue
	t.Danger = s.Hex("#F87171")
	t.Selection = s.RGBA(96, 165, 250, 0.32)
	t.Focus = s.RGBA(59, 130, 246, 0.6)
	t.Scrollbar = s.RGBA(255, 255, 255, 0.28)
	return t
}

func applyWindowTheme(c *ui.Context, mode string) {
	c.SetThemes(mdxLightUITheme, mdxDarkUITheme)
	switch mode {
	case settings.ThemeLight:
		c.SetTheme(mdxLightUITheme)
	case settings.ThemeDark:
		c.SetTheme(mdxDarkUITheme)
	}
}

func bindWindowTheme(c *ui.Context, a *app.App) {
	applyWindowTheme(c, a.Settings.Peek().General.Theme)
	ui.Watch(func() string { return a.Settings.Get().General.Theme }, func(mode, prev string) {
		if mode == prev {
			return
		}
		applyWindowTheme(c, mode)
	})
}

func stylePopoverMenu(m *ui.Menu) {
	m.Style(
		s.MinWidth(176),
		s.Padding(5),
		s.Radius(12),
		s.Background(appPalette.SurfaceElevated),
		s.BorderWidth(1),
		s.BorderColor(appPalette.PopoverBorder),
		s.Shadow(
			s.BoxShadow{Y: 2, Blur: 8, Color: appPalette.PopoverShadow1},
			s.BoxShadow{Y: 10, Blur: 24, Color: appPalette.PopoverShadow2},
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
		s.Background(appPalette.PopoverSeparator),
	)
}
