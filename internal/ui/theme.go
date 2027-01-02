package ui

import (
	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/syntax"
	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/markdownview"
	"github.com/ywxzm03/Miora/internal/settings"
)

const interfaceFontSize = 13

func ld(light, dark string) s.Color {
	return s.LightDark(s.Hex(light), s.Hex(dark))
}

// palette 定义应用浅色与深色双主题的语义配色与尺寸常量。
type palette struct {
	SidebarBg            s.Color
	EditorBg             s.Color
	CardBg               s.Color
	SurfaceElevated      s.Color
	ControlBg            s.Color
	ControlHoverBg       s.Color
	ControlPressedBg     s.Color
	PillBg               s.Color
	SelectionBg          s.Color
	HoverBg              s.Color
	PressedBg            s.Color
	RowHoverBg           s.Color
	TextPrimary          s.Color
	TextSecondary        s.Color
	TextMuted            s.Color
	SidebarText          s.Color
	SectionTitle         s.Color
	RowSubtitle          s.Color
	HeaderIcon           s.Color
	OutlineToggleIcon    s.Color
	Chevron              s.Color
	FolderIcon           s.Color
	GuideLine            s.Color
	OutlineTick          s.Color
	DirtyDot             s.Color
	BorderSubtle         s.Color
	CardBorder           s.Color
	HeaderDivider        s.Color
	SidebarDivider       s.Color
	Hairline             s.Color
	ButtonBorder         s.Color
	ButtonBorderHover    s.Color
	FocusBorder          s.Color
	BrandTileBg          s.Color
	PrimaryButtonHover   s.Color
	PrimaryButtonPressed s.Color
	PrimaryText          s.Color
	CodeBlockHeaderBg    s.Color
	ConflictBg           s.Color
	ConflictBorder       s.Color
	DangerBg             s.Color
	DangerBorder         s.Color
	DangerText           s.Color
	SuccessIcon          s.Color
	BackdropOverlay      s.Color
	PopoverBorder        s.Color
	PopoverShadow1       s.Color
	PopoverShadow2       s.Color
	InnerRimHighlight    s.Color
	ControlShadow        s.Color
	PopoverSeparator     s.Color
	PillRadius           float32
	CardRadius           float32
	RowRadius            float32
	PopoverRadius        float32
	TopBarMinHeight      float32
}

var appPalette = palette{
	SidebarBg:            ld("#F8F8FA", "#262727"),
	EditorBg:             ld("#FFFFFF", "#1D1D1D"),
	CardBg:               ld("#FBFBFC", "#262626"),
	SurfaceElevated:      ld("#FFFFFF", "#262626"),
	ControlBg:            ld("#FFFFFF", "#303030"),
	ControlHoverBg:       ld("#FAFAFC", "#383838"),
	ControlPressedBg:     ld("#EFEFF3", "#404040"),
	PillBg:               ld("#EAEAEF", "#333333"),
	SelectionBg:          ld("#E4E4E9", "#363737"),
	HoverBg:              s.LightDark(s.Hex("#F1F1F4"), s.RGBA(255, 255, 255, 0.06)),
	PressedBg:            ld("#E4E4E9", "#404040"),
	RowHoverBg:           s.LightDark(s.Hex("#F4F4F7"), s.RGBA(255, 255, 255, 0.045)),
	TextPrimary:          ld("#2C2C31", "#FAFAFA"),
	TextSecondary:        ld("#55555B", "#A1A1A1"),
	TextMuted:            ld("#84848A", "#808080"),
	SidebarText:          ld("#55555B", "#FAFAFA"),
	SectionTitle:         ld("#84848A", "#FAFAFA"),
	RowSubtitle:          ld("#84848A", "#A1A1A1"),
	HeaderIcon:           ld("#3C3C40", "#FAFAFA"),
	OutlineToggleIcon:    ld("#828288", "#FAFAFA"),
	Chevron:              ld("#3A3A3E", "#FAFAFA"),
	FolderIcon:           ld("#9CA1AF", "#FAFAFA"),
	GuideLine:            ld("#C8C7CC", "#3A3B3C"),
	OutlineTick:          ld("#C6C6CC", "#525252"),
	DirtyDot:             ld("#3B82F6", "#60A5FA"),
	BorderSubtle:         s.LightDark(s.Hex("#EAEAEF"), s.RGBA(255, 255, 255, 0.10)),
	CardBorder:           ld("#EAEAEF", "#2D2D2D"),
	HeaderDivider:        ld("#EAEAEF", "#2A2A2A"),
	SidebarDivider:       ld("#EAEAEF", "#1F2020"),
	Hairline:             s.LightDark(s.Hex("#EAEAEF"), s.RGBA(255, 255, 255, 0.10)),
	ButtonBorder:         ld("#E2E2E8", "#464646"),
	ButtonBorderHover:    ld("#D4D4DC", "#585858"),
	FocusBorder:          ld("#D4D4DC", "#737373"),
	BrandTileBg:          ld("#2C2C31", "#E5E5E5"),
	PrimaryButtonHover:   ld("#45454B", "#D4D4D4"),
	PrimaryButtonPressed: ld("#1F1F24", "#BDBDBD"),
	PrimaryText:          ld("#FFFFFF", "#171717"),
	CodeBlockHeaderBg:    ld("#F2F2F5", "#262729"),
	ConflictBg:           ld("#FEF9E7", "#312918"),
	ConflictBorder:       ld("#F3DF99", "#695220"),
	DangerBg:             ld("#FEF2F2", "#332021"),
	DangerBorder:         ld("#FECACA", "#683335"),
	DangerText:           ld("#B91C1C", "#FF6467"),
	SuccessIcon:          ld("#16A34A", "#00C950"),
	BackdropOverlay:      s.LightDark(s.RGBA(18, 18, 24, 0.22), s.RGBA(0, 0, 0, 0.45)),
	PopoverBorder:        s.LightDark(s.RGBA(0, 0, 0, 0.12), s.RGBA(255, 255, 255, 0.14)),
	PopoverShadow1:       s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(0, 0, 0, 0.35)),
	PopoverShadow2:       s.LightDark(s.RGBA(0, 0, 0, 0.11), s.RGBA(0, 0, 0, 0.60)),
	InnerRimHighlight:    s.LightDark(s.RGBA(255, 255, 255, 0.72), s.RGBA(255, 255, 255, 0.04)),
	ControlShadow:        s.LightDark(s.RGBA(0, 0, 0, 0.04), s.RGBA(0, 0, 0, 0.28)),
	PopoverSeparator:     s.LightDark(s.Hex("#E5E5E7"), s.RGBA(255, 255, 255, 0.10)),
	PillRadius:           999,
	CardRadius:           8,
	RowRadius:            7,
	PopoverRadius:        12,
	TopBarMinHeight:      40,
}

var (
	selectionHoverBackground = s.Hover(s.Background(appPalette.HoverBg))
	selectionPressBackground = s.Pressed(s.Background(appPalette.PressedBg))
)

func selectablePillStyle(active bool, base s.Attr) s.Attr {
	if active {
		return s.Of(base, s.Background(appPalette.SelectionBg), s.TextColor(appPalette.TextPrimary), selectionPressBackground)
	}
	return s.Of(base, selectionHoverBackground, selectionPressBackground, s.TextColor(appPalette.TextSecondary))
}

func popoverElevation() s.Attr {
	return s.Shadow(
		s.BoxShadow{Y: 1, Blur: 0, Color: appPalette.InnerRimHighlight, Inset: true},
		s.BoxShadow{Y: 2, Blur: 8, Color: appPalette.PopoverShadow1},
		s.BoxShadow{Y: 10, Blur: 26, Color: appPalette.PopoverShadow2},
	)
}

func controlElevation() s.Attr {
	return s.Shadow(
		s.BoxShadow{Y: 1, Blur: 0, Color: appPalette.InnerRimHighlight, Inset: true},
		s.BoxShadow{Y: 1, Blur: 2, Color: appPalette.ControlShadow},
	)
}

func cardElevation() s.Attr {
	return s.Shadow(
		s.BoxShadow{Y: 1, Blur: 0, Color: appPalette.InnerRimHighlight, Inset: true},
	)
}

// 无系统毛玻璃材质的平台保留最低底色不透明度，避免高透明度下文字难以辨认。
const sidebarMinOpaqueWithoutVibrancy float32 = 0.25

func sidebarColorForTransparency(transparency int, vibrant bool) s.Color {
	t := min(settings.MaxSidebarTransparency, max(settings.MinSidebarTransparency, transparency))
	if t == 0 {
		return appPalette.SidebarBg
	}
	ratio := float32(t) / float32(settings.MaxSidebarTransparency)
	if vibrant {
		if t >= settings.MaxSidebarTransparency {
			return s.Transparent
		}
		return appPalette.SidebarBg.Alpha(1 - ratio)
	}
	alpha := 1 - ratio*(1-sidebarMinOpaqueWithoutVibrancy)
	return appPalette.SidebarBg.Alpha(alpha)
}

func sidebarBackground(c *ui.Context, a *app.App) func() s.Color {
	vibrant := c.Vibrancy()
	return func() s.Color {
		return sidebarColorForTransparency(a.Settings.Get().General.SidebarTransparency, vibrant.Get())
	}
}

func settingsSidebarBackground(c *ui.Context) func() s.Color {
	vibrant := c.Vibrancy()
	return func() s.Color {
		if vibrant.Get() && c.Theme().Dark {
			return s.Transparent
		}
		return appPalette.SidebarBg
	}
}

func windowRootTransparent(c *ui.Context, a *app.App, followSidebarTransparency bool) func() bool {
	vibrant := c.Vibrancy()
	return func() bool {
		if vibrant.Get() {
			return true
		}
		return followSidebarTransparency && a.Settings.Get().General.SidebarTransparency > 0
	}
}

const (
	markdownLetterSpacing float32 = 0.15
	listLineHeight        float32 = 1.58
	listLooseSpacing      float32 = 0.62
	listBulletSize        float32 = 8
)

var (
	listMarkerColor     = ld("#787878", "#A1A1A1")
	editorDarkBlue      = ld("#1554B3", "#7CB7FF")
	editorURLColor      = ld("#000000", "#DCE0E8")
	editorURLHoverColor = ld("#389BFF", "#60A5FA")
)

func markdownCodeColors() *markdown.CodeColors {
	cc := &markdown.CodeColors{Text: ld("#2C2C31", "#DEDEDE")}
	set := func(k syntax.TokenKind, light, dark string) {
		cc.Tokens[k].Color = ld(light, dark)
	}
	set(syntax.TokenKeyword, "#CF222E", "#D87A7F")
	set(syntax.TokenOperator, "#CF222E", "#D87A7F")
	set(syntax.TokenType, "#9A4B00", "#6CA9E0")
	set(syntax.TokenFunction, "#6F42C1", "#90B471")
	set(syntax.TokenMeta, "#6F42C1", "#90B471")
	set(syntax.TokenProperty, "#0550AE", "#6CA9E0")
	set(syntax.TokenConstant, "#0550AE", "#BE82DC")
	set(syntax.TokenNumber, "#0550AE", "#BE82DC")
	set(syntax.TokenAttribute, "#6F42C1", "#6CA9E0")
	set(syntax.TokenString, "#116329", "#C5A869")
	set(syntax.TokenEscape, "#0550AE", "#6CA9E0")
	set(syntax.TokenRegexp, "#0D7A5F", "#7EC286")
	set(syntax.TokenTag, "#116329", "#D87A7F")
	set(syntax.TokenComment, "#7A7F87", "#82858B")
	set(syntax.TokenPunctuation, "#5E626A", "#9E9E9E")
	set(syntax.TokenHeading, "#0550AE", "#6CA9E0")
	set(syntax.TokenLink, "#2563EB", "#5A9BFF")
	set(syntax.TokenCode, "#0550AE", "#6CA9E0")
	set(syntax.TokenInserted, "#116329", "#7EC286")
	set(syntax.TokenDeleted, "#A40E26", "#D87A7F")
	set(syntax.TokenInvalid, "#CF222E", "#FF6467")
	cc.Tokens[syntax.TokenComment].Italic = true
	cc.Tokens[syntax.TokenHeading].Bold = true
	cc.Tokens[syntax.TokenStrong].Bold = true
	cc.Tokens[syntax.TokenEmphasis].Italic = true
	return cc
}

func markdownTheme() *markdown.Theme {
	headingInk := ld("#2C2C32", "#DCE0E8")
	return &markdown.Theme{
		FontSize:       settings.DefaultFontSize,
		LineHeight:     settings.DefaultLineHeight,
		CodeFont:       "monospace",
		CodeLineHeight: 1.55,
		Text:           ld("#44444A", "#DCE0E8"),
		Muted:          appPalette.TextMuted,
		Link:           ld("#2563EB", "#60A5FA"),
		Strong:         ld("#29292E", "#E8ECF2"),
		StrongWeight:   s.Bold,
		Code:           ld("#3A3A40", "#DCE0E8"),
		CodeBackground: ld("#E6E6EB", "#252628"),
		CodeSize:       0.875,
		InlineCodeSize: 0.88,
		BlockSpacing:   0.9,
		ItemSpacing:    0.22,
		ListIndent:     1.6,
		QuoteBar:       ld("#DCDCE0", "#474A4F"),
		QuoteText:      ld("#6B6B72", "#A1A1A1"),
		QuoteBarWidth:  3.5,
		Alerts: [5]markdown.Color{
			ld("#0969DA", "#58A6FF"),
			ld("#1A7F37", "#3FB950"),
			ld("#8250DF", "#BC8CFF"),
			ld("#9A6700", "#E3B341"),
			ld("#D1242F", "#F85149"),
		},
		Rule:                ld("#EAEAEF", "#303234"),
		CodeBlockBackground: ld("#F7F7F9", "#222324"),
		CodeBlockBorder:     ld("#EAEAEF", "#303234"),
		CodeBlockRadius:     8,
		CodeBlockPadding:    0.9,
		CodeColors:          markdownCodeColors(),
		TableBorder:         ld("#E5E5EA", "#343434"),
		TableHeader:         ld("#F7F7F8", "#242424"),
		TableCellPadding:    [2]float32{0.75, 0.5},
		Mark:                s.LightDark(s.RGBA(250, 204, 21, 0.35), s.RGBA(245, 226, 49, 0.22)),
		Checkbox:            ld("#2563EB", "#3B82F6"),
		Headings: [6]markdown.HeadingStyle{
			{Size: 2.15, Weight: s.Bold, Color: headingInk, Top: 0.85, Bottom: 0.55},
			{Size: 1.60, Weight: s.Bold, Color: headingInk, Top: 1.3, Bottom: 0.45},
			{Size: 1.34, Weight: s.Weight(650), Color: headingInk, Top: 1.15, Bottom: 0.38},
			{Size: 1.18, Weight: s.Weight(620), Color: headingInk, Top: 1.05, Bottom: 0.34},
			{Size: 1.10, Weight: s.Weight(600), Color: ld("#45454B", "#DCE0E8"), Top: 0.95, Bottom: 0.28},
			{Size: 1.04, Weight: s.Weight(600), Color: appPalette.TextSecondary, Top: 0.9, Bottom: 0.26},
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
	th.Text = ld("#2C2C31", "#DCE0E8")
	th.LineNumber = appPalette.TextMuted
	th.ActiveLineNumber = appPalette.TextPrimary
	th.ActiveLine = s.LightDark(s.RGBA(0, 0, 0, 0.03), s.RGBA(255, 255, 255, 0.035))
	th.Selection = s.LightDark(s.RGBA(59, 130, 246, 0.16), s.RGBA(58, 133, 247, 0.26))
	th.InactiveSelection = s.LightDark(s.RGBA(59, 130, 246, 0.09), s.RGBA(58, 133, 247, 0.15))
	th.Cursor = appPalette.TextPrimary
	th.MatchingBracket = s.LightDark(s.RGBA(0, 0, 0, 0.28), s.RGBA(255, 255, 255, 0.30))
	th.Match = ld("#FDD47E", "#4A3F1A")
	th.MatchBorder = s.LightDark(s.Transparent, s.Hex("#786426"))
	th.CurrentMatch = ld("#A6D2FF", "#23497D")
	th.CurrentMatchBorder = ld("#080808", "#D4D4D4")
	th.Occurrence = s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.08))
	th.IndentGuide = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.08))
	th.ActiveIndentGuide = s.LightDark(s.RGBA(0, 0, 0, 0.18), s.RGBA(255, 255, 255, 0.2))
	th.WrapGuide = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.08))
	th.Whitespace = s.LightDark(s.RGBA(0, 0, 0, 0.18), s.RGBA(255, 255, 255, 0.2))
	th.Error = ld("#D1242F", "#FF6467")
	th.Warning = ld("#9A6700", "#FFB900")
	th.Info = editorDarkBlue
	th.Hint = ld("#6E7781", "#82858B")

	set := func(k editor.TokenKind, c s.Color) {
		th.Tokens[k].Color = c
	}
	set(editor.TokenKeyword, ld("#CF222E", "#D87A7F"))
	set(editor.TokenOperator, ld("#CF222E", "#D87A7F"))
	set(editor.TokenType, ld("#9A4B00", "#6CA9E0"))
	set(editor.TokenFunction, ld("#6F42C1", "#90B471"))
	set(editor.TokenMeta, ld("#6F42C1", "#90B471"))
	set(editor.TokenProperty, editorDarkBlue)
	set(editor.TokenConstant, ld("#1554B3", "#BE82DC"))
	set(editor.TokenNumber, ld("#1554B3", "#BE82DC"))
	set(editor.TokenAttribute, editorDarkBlue)
	set(editor.TokenString, ld("#1554B3", "#C5A869"))
	set(editor.TokenEscape, editorDarkBlue)
	set(editor.TokenRegexp, ld("#116329", "#7EC286"))
	set(editor.TokenTag, ld("#116329", "#D87A7F"))
	set(editor.TokenComment, ld("#6E7781", "#82858B"))
	set(editor.TokenPunctuation, ld("#5E626A", "#9E9E9E"))
	set(editor.TokenHeading, editorDarkBlue)
	set(editor.TokenLink, ld("#1554B3", "#60A5FA"))
	set(editor.TokenBoldLink, ld("#1554B3", "#60A5FA"))
	set(editor.TokenCode, editorDarkBlue)
	set(editor.TokenInserted, ld("#116329", "#7EC286"))
	set(editor.TokenDeleted, ld("#A40E26", "#D87A7F"))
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

const readerHeaderMinHeight float32 = 38

func readerHeaderHeight(bar ui.TitleBar) float32 {
	if bar.Left > 0 {
		return readerHeaderMinHeight
	}
	return max(readerHeaderMinHeight, bar.Height, bar.Bottom)
}

func windowDragInset(bar ui.TitleBar) float32 {
	if bar.Left > 0 {
		return max(bar.Bottom+4, 28)
	}
	return 0
}

const iconButtonSize = 28

func iconButtonStyle() s.Attr {
	return s.Of(
		s.Width(iconButtonSize),
		s.Height(iconButtonSize),
		s.Radius(appPalette.RowRadius),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		s.TextColor(appPalette.TextSecondary),
		s.Hover(s.Background(appPalette.HoverBg), s.TextColor(appPalette.TextPrimary)),
		s.Pressed(s.Background(appPalette.PressedBg), s.TextColor(appPalette.TextPrimary), s.Scale(0.95)),
	)
}

var (
	popoverMenuAccentBlue = s.Hex("#007AFF")
	mioraLightUITheme     = newMioraLightTheme()
	mioraDarkUITheme      = newMioraDarkTheme()
)

func newMioraLightTheme() *ui.Theme {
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

func newMioraDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#1D1D1D")
	t.Surface = s.Hex("#262626")
	t.SurfaceHover = s.Hex("#333333")
	t.SurfacePressed = s.Hex("#404040")
	t.Border = s.Hex("#363636")
	t.Text = s.Hex("#FAFAFA")
	t.TextMuted = s.Hex("#A1A1A1")
	t.Accent = popoverMenuAccentBlue
	t.AccentHover = s.Hex("#1E88FF")
	t.AccentPressed = s.Hex("#0066D6")
	t.AccentText = s.Hex("#FFFFFF")
	t.InactiveAccent = popoverMenuAccentBlue
	t.Danger = s.Hex("#FF6467")
	t.Selection = s.RGBA(96, 165, 250, 0.32)
	t.Focus = s.RGBA(59, 130, 246, 0.6)
	t.Scrollbar = s.RGBA(255, 255, 255, 0.22)
	t.Inverse = s.Hex("#FAFAFA")
	t.InverseText = s.Hex("#1D1D1D")
	return t
}

type windowAppearance struct {
	mode, font string
}

func applyWindowTheme(c *ui.Context, appearance windowAppearance) {
	light, dark := *mioraLightUITheme, *mioraDarkUITheme
	light.Font = editorFontFamily(appearance.font)
	dark.Font = light.Font
	c.SetThemes(&light, &dark)
	switch appearance.mode {
	case settings.ThemeLight:
		c.SetTheme(&light)
	case settings.ThemeDark:
		c.SetTheme(&dark)
	}
}

func bindWindowTheme(c *ui.Context, a *app.App, rootTransparent func() bool) {
	c.Root().Style(s.Dynamic(func() s.Attr {
		if rootTransparent() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))
	c.SetTooltipStyle(s.Of(
		s.Background(ld("#FFFFFF", "#2E2E2E")),
		s.TextColor(appPalette.TextPrimary),
		s.Radius(7),
		s.BorderWidth(1), s.BorderStyle(s.Solid), s.BorderColor(appPalette.PopoverBorder),
		s.Shadow(
			s.BoxShadow{Y: 1, Blur: 0, Color: appPalette.InnerRimHighlight, Inset: true},
			s.BoxShadow{Y: 3, Blur: 10, Color: appPalette.PopoverShadow2},
		),
	))
	read := func() windowAppearance {
		gen := a.Settings.Get().General
		return windowAppearance{mode: gen.Theme, font: gen.FontFamily}
	}
	initial := a.Settings.Peek().General
	applyWindowTheme(c, windowAppearance{mode: initial.Theme, font: initial.FontFamily})
	ui.Watch(read, func(next, prev windowAppearance) {
		if next != prev {
			applyWindowTheme(c, next)
		}
	})
}

func stylePopoverMenu(m *ui.Menu) {
	m.Style(
		s.MinWidth(176),
		s.Padding(5),
		s.Radius(appPalette.PopoverRadius),
		s.Background(appPalette.SurfaceElevated),
		s.BorderWidth(1),
		s.BorderColor(appPalette.PopoverBorder),
		popoverElevation(),
	)
	m.ItemStyle(
		s.Padding(3, 12),
		s.MinHeight(26),
		s.Radius(appPalette.RowRadius),
		s.FontSize(interfaceFontSize),
		s.FontWeight(s.Weight(400)),
	)
	m.SeparatorStyle(
		s.Height(1),
		s.Margin(5, 10),
		s.Background(appPalette.PopoverSeparator),
	)
}
