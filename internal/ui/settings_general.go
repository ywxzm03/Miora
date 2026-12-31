package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/settings"
)

const (
	languageZhCNLabel           = "简体中文"
	languageEnLabel             = "English"
	settingsControlWidth        = 138
	settingsFontPickerMenuWidth = 236
)

var (
	generalFontSizeOptions     = []int{13, 14, 15, 16, 17, 18, 19, 20, 22, 24}
	generalLineHeightOptions   = []float32{1.4, 1.5, 1.6, 1.7, 1.8, 1.9, 2.0, 2.2}
	generalReadingWidthOptions = []int{600, 640, 680, 720, settings.DefaultReadingWidth, 820, 900, 980, 1060}

	loadSystemFontFamilies = ui.FontFamilies
)

func fontFamilySystemLabel() string { return l10n.T("系统默认") }
func fontFamilySerifLabel() string  { return l10n.T("衬线字体") }
func languageSystemLabel() string   { return l10n.T("跟随系统") }
func themeSystemLabel() string      { return l10n.T("跟随系统") }
func themeLightLabel() string       { return l10n.T("浅色") }
func themeDarkLabel() string        { return l10n.T("深色") }

func generalThemeOptions() []string {
	return []string{themeSystemLabel(), themeLightLabel(), themeDarkLabel()}
}

func themeLabel(code string) string {
	switch code {
	case settings.ThemeLight:
		return themeLightLabel()
	case settings.ThemeDark:
		return themeDarkLabel()
	default:
		return themeSystemLabel()
	}
}

func themeCode(label string) string {
	switch strings.TrimSpace(label) {
	case themeLightLabel(), "浅色", "Light":
		return settings.ThemeLight
	case themeDarkLabel(), "深色", "Dark":
		return settings.ThemeDark
	default:
		return settings.ThemeSystem
	}
}

func generalLanguageOptions() []string {
	return []string{languageSystemLabel(), languageZhCNLabel, languageEnLabel}
}

func languageLabel(code string) string {
	switch code {
	case settings.LanguageZhCN:
		return languageZhCNLabel
	case settings.LanguageEn:
		return languageEnLabel
	default:
		return languageSystemLabel()
	}
}

func languageCode(label string) string {
	switch label {
	case languageZhCNLabel:
		return settings.LanguageZhCN
	case languageEnLabel:
		return settings.LanguageEn
	default:
		return settings.LanguageSystem
	}
}

func fontFamilyLabel(family string) string {
	switch strings.TrimSpace(family) {
	case settings.FontFamilySystem:
		return fontFamilySystemLabel()
	case settings.FontFamilySerif:
		return fontFamilySerifLabel()
	default:
		return family
	}
}

func fontFamilyValue(label string) string {
	trimmed := strings.TrimSpace(label)
	switch trimmed {
	case "", fontFamilySystemLabel(), "系统默认", "System Default":
		return settings.FontFamilySystem
	case fontFamilySerifLabel(), "衬线字体", "Serif":
		return settings.FontFamilySerif
	default:
		return trimmed
	}
}

func buildFontFamilyOptions(current string, installed []ui.FontFamily) []string {
	sysLabel := fontFamilySystemLabel()
	serifLabel := fontFamilySerifLabel()
	opts := make([]string, 0, 2+len(installed)+1)
	seen := map[string]struct{}{
		sysLabel:   {},
		serifLabel: {},
	}
	opts = append(opts, sysLabel, serifLabel)

	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || strings.HasPrefix(name, ".") {
			return
		}
		if _, dup := seen[name]; dup {
			return
		}
		seen[name] = struct{}{}
		opts = append(opts, name)
	}

	if curLabel := fontFamilyLabel(current); curLabel != sysLabel && curLabel != serifLabel {
		add(curLabel)
	}
	for _, f := range installed {
		add(f.Name)
	}
	return opts
}

func formatPxOption(v int) string {
	return strconv.Itoa(v) + " px"
}

func parsePxOption(label string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(label, "px")))
	if err != nil {
		return fallback
	}
	return n
}

func formatLineHeightOption(v float32) string {
	return fmt.Sprintf("%.1f", v)
}

func parseLineHeightOption(label string, fallback float32) float32 {
	v, err := strconv.ParseFloat(strings.TrimSpace(label), 32)
	if err != nil {
		return fallback
	}
	return float32(v)
}

func intPxOptionLabels(values []int, current int) []string {
	out := make([]string, 0, len(values)+1)
	found := false
	for _, v := range values {
		if v == current {
			found = true
		}
		out = append(out, formatPxOption(v))
	}
	if !found && current > 0 {
		out = append([]string{formatPxOption(current)}, out...)
	}
	return out
}

func lineHeightOptionLabels(values []float32, current float32) []string {
	curLabel := formatLineHeightOption(current)
	out := make([]string, 0, len(values)+1)
	found := false
	for _, v := range values {
		label := formatLineHeightOption(v)
		if label == curLabel {
			found = true
		}
		out = append(out, label)
	}
	if !found && current > 0 {
		out = append([]string{curLabel}, out...)
	}
	return out
}

func settingsGeneralView(a *app.App) {
	c := ui.Current()
	initial := a.Settings.Peek().General.Normalized()

	themeSignal := ui.NewSignal(themeLabel(initial.Theme))
	sidebarTransparencySignal := ui.NewSignal(float64(initial.SidebarTransparency))
	languageSignal := ui.NewSignal(languageLabel(initial.Language))
	fontFamilySignal := ui.NewSignal(fontFamilyLabel(initial.FontFamily))
	fontSizeSignal := ui.NewSignal(formatPxOption(initial.FontSize))
	lineHeightSignal := ui.NewSignal(formatLineHeightOption(initial.LineHeight))
	readingWidthSignal := ui.NewSignal(formatPxOption(initial.ReadingWidth))
	cursorMotionSignal := ui.NewSignal(initial.CursorMotion)
	autoSaveSignal := ui.NewSignal(initial.AutoSave)
	persistNewItemsSignal := ui.NewSignal(initial.PersistNewItems)
	fontOptionsSignal := ui.NewSignalFunc(buildFontFamilyOptions(initial.FontFamily, nil), nil)

	var closed atomic.Bool
	ui.OnCleanup(func() { closed.Store(true) })
	post := c.Post
	loadFonts := loadSystemFontFamilies
	go func() {
		families := loadFonts()
		if closed.Load() {
			return
		}
		post(func() {
			if closed.Load() {
				return
			}
			cur := a.Settings.Peek().General.FontFamily
			fontOptionsSignal.Set(buildFontFamilyOptions(cur, families))
		})
	}()

	ui.Watch(func() settings.GeneralConfig { return a.Settings.Get().General.Normalized() }, func(cfg, _ settings.GeneralConfig) {
		if want := themeLabel(cfg.Theme); themeSignal.Peek() != want {
			themeSignal.Set(want)
		}
		if int(math.Round(sidebarTransparencySignal.Peek())) != cfg.SidebarTransparency {
			sidebarTransparencySignal.Set(float64(cfg.SidebarTransparency))
		}
		if want := languageLabel(cfg.Language); languageSignal.Peek() != want {
			languageSignal.Set(want)
		}
		if want := fontFamilyLabel(cfg.FontFamily); fontFamilySignal.Peek() != want {
			fontFamilySignal.Set(want)
		}
		if want := formatPxOption(cfg.FontSize); fontSizeSignal.Peek() != want {
			fontSizeSignal.Set(want)
		}
		if want := formatLineHeightOption(cfg.LineHeight); lineHeightSignal.Peek() != want {
			lineHeightSignal.Set(want)
		}
		if want := formatPxOption(cfg.ReadingWidth); readingWidthSignal.Peek() != want {
			readingWidthSignal.Set(want)
		}
		if cursorMotionSignal.Peek() != cfg.CursorMotion {
			cursorMotionSignal.Set(cfg.CursorMotion)
		}
		if autoSaveSignal.Peek() != cfg.AutoSave {
			autoSaveSignal.Set(cfg.AutoSave)
		}
		if persistNewItemsSignal.Peek() != cfg.PersistNewItems {
			persistNewItemsSignal.Set(cfg.PersistNewItems)
		}
	})

	ui.Watch(themeSignal.Get, func(label, prev string) {
		if label == prev {
			return
		}
		val := themeCode(label)
		if val == a.Settings.Peek().General.Theme {
			return
		}
		a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.Theme = val })
	})
	ui.Watch(sidebarTransparencySignal.Get, func(v, prev float64) {
		if v == prev {
			return
		}
		val := int(math.Round(v))
		if val == a.Settings.Peek().General.SidebarTransparency {
			return
		}
		a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.SidebarTransparency = val })
	})
	ui.Watch(languageSignal.Get, func(label, prev string) {
		if label == prev {
			return
		}
		val := languageCode(label)
		if val == a.Settings.Peek().General.Language {
			return
		}
		a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.Language = val })
	})
	ui.Watch(fontFamilySignal.Get, func(label, prev string) {
		if label == prev {
			return
		}
		val := fontFamilyValue(label)
		if val == a.Settings.Peek().General.FontFamily {
			return
		}
		a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.FontFamily = val })
	})
	ui.Watch(fontSizeSignal.Get, func(label, prev string) {
		if label == prev {
			return
		}
		val := parsePxOption(label, a.Settings.Peek().General.FontSize)
		if val == a.Settings.Peek().General.FontSize {
			return
		}
		a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.FontSize = val })
	})
	ui.Watch(lineHeightSignal.Get, func(label, prev string) {
		if label == prev {
			return
		}
		val := parseLineHeightOption(label, a.Settings.Peek().General.LineHeight)
		if val == a.Settings.Peek().General.LineHeight {
			return
		}
		a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.LineHeight = val })
	})
	ui.Watch(readingWidthSignal.Get, func(label, prev string) {
		if label == prev {
			return
		}
		val := parsePxOption(label, a.Settings.Peek().General.ReadingWidth)
		if val == a.Settings.Peek().General.ReadingWidth {
			return
		}
		a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.ReadingWidth = val })
	})
	ui.Watch(cursorMotionSignal.Get, func(on, prev bool) {
		if on == prev || on == a.Settings.Peek().General.CursorMotion {
			return
		}
		a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.CursorMotion = on })
	})
	ui.Watch(autoSaveSignal.Get, func(on, prev bool) {
		if on == prev || on == a.Settings.Peek().General.AutoSave {
			return
		}
		a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.AutoSave = on })
	})
	ui.Watch(persistNewItemsSignal.Get, func(on, prev bool) {
		if on == prev || on == a.Settings.Peek().General.PersistNewItems {
			return
		}
		a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.PersistNewItems = on })
	})

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(10, 26, 16, 26),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			settingsCardGroup(l10n.T("外观与语言"), false, func() {
				settingsRow(l10n.T("主题"), "", false, func() {
					ui.Select(themeSignal, generalThemeOptions()).Label(l10n.T("主题")).Style(
						s.MinWidth(0),
						s.Width(settingsControlWidth),
						s.Height(30),
						s.Radius(appPalette.CardRadius),
						s.Background(appPalette.ControlBg),
						s.BorderColor(appPalette.ButtonBorder),
						s.FontSize(12.5),
					)
				})
				settingsRow(l10n.T("左侧栏透明度"), "", true, func() {
					ui.Row().Style(
						s.Width(settingsControlWidth),
						s.Align(s.Center),
						s.Gap(8),
					).Children(func() {
						ui.Slider(
							sidebarTransparencySignal,
							float64(settings.MinSidebarTransparency),
							float64(settings.MaxSidebarTransparency),
						).Label(l10n.T("左侧栏透明度")).Style(s.Grow(1), s.MinWidth(80))
						ui.Text(func() string {
							return fmt.Sprintf("%d%%", int(math.Round(sidebarTransparencySignal.Get())))
						}).Style(
							s.Width(34),
							s.TextAlign(s.End),
							s.FontSize(12.5),
							s.TextColor(appPalette.TextSecondary),
							s.NoWrap(true),
							s.NoShrink(true),
						)
					})
				})
				settingsRow(l10n.T("语言"), "", true, func() {
					ui.Select(languageSignal, generalLanguageOptions()).Label(l10n.T("语言")).Style(
						s.MinWidth(0),
						s.Width(settingsControlWidth),
						s.Height(30),
						s.Radius(appPalette.CardRadius),
						s.Background(appPalette.ControlBg),
						s.BorderColor(appPalette.ButtonBorder),
						s.FontSize(12.5),
					)
				})
			})

			settingsCardGroup(l10n.T("阅读与排版"), false, func() {
				settingsTypographyPreview(a)
				settingsRow(l10n.T("字体风格"), "", true, func() {
					settingsFontPicker(fontFamilySignal, fontOptionsSignal)
				})
				settingsRow(l10n.T("字体大小"), "", true, func() {
					ui.Select(fontSizeSignal, func() []string {
						return intPxOptionLabels(generalFontSizeOptions, a.Settings.Peek().General.FontSize)
					}).Label(l10n.T("字体大小")).Style(
						s.MinWidth(0),
						s.Width(settingsControlWidth),
						s.Height(30),
						s.Radius(appPalette.CardRadius),
						s.Background(appPalette.ControlBg),
						s.BorderColor(appPalette.ButtonBorder),
						s.FontSize(12.5),
					)
				})
				settingsRow(l10n.T("行高"), "", true, func() {
					ui.Select(lineHeightSignal, func() []string {
						return lineHeightOptionLabels(generalLineHeightOptions, a.Settings.Peek().General.LineHeight)
					}).Label(l10n.T("行高")).Style(
						s.MinWidth(0),
						s.Width(settingsControlWidth),
						s.Height(30),
						s.Radius(appPalette.CardRadius),
						s.Background(appPalette.ControlBg),
						s.BorderColor(appPalette.ButtonBorder),
						s.FontSize(12.5),
					)
				})
				settingsRow(l10n.T("阅读宽度"), "", true, func() {
					ui.Select(readingWidthSignal, func() []string {
						return intPxOptionLabels(generalReadingWidthOptions, a.Settings.Peek().General.ReadingWidth)
					}).Label(l10n.T("阅读宽度")).Style(
						s.MinWidth(0),
						s.Width(settingsControlWidth),
						s.Height(30),
						s.Radius(appPalette.CardRadius),
						s.Background(appPalette.ControlBg),
						s.BorderColor(appPalette.ButtonBorder),
						s.FontSize(12.5),
					)
				})
			})

			settingsCardGroup(l10n.T("编辑"), false, func() {
				settingsRow(l10n.T("光标动效"), l10n.T("移动光标时使用平滑过渡动效"), false, func() {
					ui.Switch(cursorMotionSignal, "").Label(l10n.T("光标动效"))
				})
				settingsRow(l10n.T("自动保存"), l10n.T("编辑、切出窗口或关闭时自动写入磁盘"), true, func() {
					ui.Switch(autoSaveSignal, "").Label(l10n.T("自动保存"))
				})
				settingsRow(l10n.T("新建项常驻"), l10n.T("新建的文件和文件夹直接加入笔记区"), true, func() {
					ui.Switch(persistNewItemsSignal, "").Label(l10n.T("新建项常驻"))
				})
			})
		})
	})
}

func matchesFontQuery(option, qLower string) bool {
	if qLower == "" {
		return true
	}
	if strings.Contains(strings.ToLower(option), qLower) {
		return true
	}
	if option == fontFamilySerifLabel() && (strings.Contains("serif", qLower) || strings.Contains("衬线字体", qLower)) {
		return true
	}
	if option == fontFamilySystemLabel() && (strings.Contains("system", qLower) || strings.Contains("系统默认", qLower)) {
		return true
	}
	return false
}

func settingsFontPicker(selected *ui.Signal[string], options *ui.Signal[[]string]) {
	open := ui.NewSignal(false)
	filter := ui.NewSignal("")
	ui.Watch(open.Get, func(on, prev bool) {
		if prev && !on && filter.Peek() != "" {
			filter.Set("")
		}
	})

	trigger := ui.Row().
		Role(ui.RoleButton).
		Label(l10n.T("字体风格")).
		Style(
			s.Width(settingsControlWidth),
			s.Height(30),
			s.Padding(0, 10),
			s.Gap(6),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Radius(appPalette.CardRadius),
			s.Background(appPalette.ControlBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.ButtonBorder),
			controlElevation(),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(appPalette.ControlHoverBg), s.BorderColor(appPalette.ButtonBorderHover)),
			s.Pressed(s.Background(appPalette.ControlPressedBg), s.Scale(0.98)),
		).
		OnClick(func() {
			open.Set(!open.Peek())
		})

	trigger.Children(func() {
		ui.Text(selected).Style(
			s.Grow(1),
			s.MinWidth(0),
			s.FontSize(12.5),
			s.TextColor(appPalette.TextPrimary),
			s.SingleLine(true),
			s.Ellipsis("..."),
		)
		ui.Icon(icons.ChevronDown).Style(s.Width(13), s.Height(13), s.TextColor(appPalette.TextMuted), s.NoShrink(true))
	})

	ui.PopoverBase(trigger, open, func(panel ui.Element) {
		panel.Style(
			s.Width(settingsFontPickerMenuWidth),
			s.Padding(6),
			s.Gap(6),
			s.Radius(appPalette.PopoverRadius),
			s.Background(appPalette.SurfaceElevated),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.PopoverBorder),
			popoverElevation(),
		)

		ui.Box().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
			ui.TextInput(filter).
				Placeholder(l10n.T("搜索字体…")).
				Label(l10n.T("搜索字体")).
				FocusRing(false).
				Style(
					s.Width(s.Fill),
					s.Height(30),
					s.Padding(0, 26, 0, 28),
					s.Radius(6),
					s.Background(appPalette.HoverBg),
					s.BorderWidth(1),
					s.BorderStyle(s.Solid),
					s.BorderColor(appPalette.BorderSubtle),
					s.Focused(s.Background(appPalette.ControlBg), s.BorderColor(appPalette.FocusBorder)),
					s.TextColor(appPalette.TextPrimary),
					s.CaretColor(appPalette.TextPrimary),
					s.FontSize(12.5),
				).Focus()
			ui.Row().Style(s.Position(s.Absolute), s.Left(8), s.Top(0), s.Bottom(0), s.Align(s.Center)).
				IgnoreInput(true).Children(func() {
				ui.Icon(icons.Search).Style(s.Width(13), s.Height(13), s.TextColor(appPalette.TextMuted))
			})
			ui.Show(func() bool { return filter.Get() != "" }, func() {
				ui.Row().Style(s.Position(s.Absolute), s.Right(5), s.Top(0), s.Bottom(0), s.Align(s.Center)).Children(func() {
					ui.Box().Label(l10n.T("清空字体搜索")).Role(ui.RoleButton).Style(
						s.Width(20), s.Height(20), s.Radius(999),
						s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
						s.TextColor(appPalette.TextMuted),
						s.Hover(s.Background(appPalette.SelectionBg), s.TextColor(appPalette.TextPrimary)),
					).OnClick(func() { filter.Set("") }).Children(func() {
						ui.Icon(icons.Close).Style(s.Width(10), s.Height(10))
					})
				})
			})
		})

		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.MaxHeight(220),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Dynamic(func() {
					qLower := strings.ToLower(strings.TrimSpace(filter.Get()))
					cur := selected.Get()
					all := options.Get()
					matched := 0
					for _, opt := range all {
						if !matchesFontQuery(opt, qLower) {
							continue
						}
						matched++
						choice := opt
						isSelected := choice == cur
						rowStyle := s.Of(
							s.Width(s.Fill),
							s.Height(28),
							s.Padding(0, 8),
							s.Gap(6),
							s.Radius(6),
							s.Align(s.Center),
							s.Cursor(s.CursorPointer),
							s.TextColor(appPalette.TextPrimary),
							s.Hover(s.Background(popoverMenuAccentBlue), s.TextColor(s.Hex("#FFFFFF"))),
						)
						weight := s.Weight(400)
						if isSelected {
							weight = s.Weight(600)
						}
						ui.Row().
							Role(ui.RoleOption).
							Label(choice).
							Style(rowStyle).
							OnClick(func() {
								selected.Set(choice)
								open.Set(false)
							}).
							Children(func() {
								ui.Box().Style(s.Width(13), s.Height(13), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
									if isSelected {
										ui.Icon(icons.Check).Style(s.Width(12), s.Height(12))
									}
								})
								ui.Text(choice).Style(
									s.Grow(1),
									s.MinWidth(0),
									s.FontSize(12.5),
									s.FontWeight(weight),
									s.SingleLine(true),
									s.Ellipsis("..."),
								).Unselectable()
							})
					}
					if matched == 0 {
						ui.Box().Style(s.Width(s.Fill), s.Padding(14, 8), s.Align(s.Center)).Children(func() {
							ui.Text(l10n.T("无匹配字体")).Style(s.FontSize(12), s.TextColor(appPalette.TextMuted)).Unselectable()
						})
					}
				})
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
}

func settingsTypographyPreview(a *app.App) {
	ui.Box().Label(l10n.T("排版预览")).Style(
		s.Width(s.Fill),
		s.Padding(10, 16),
		s.Background(appPalette.EditorBg),
		s.Radius(11, 11, 0, 0),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Text(l10n.T("以微笑之名，天使的请柬")).Unselectable().Style(s.Dynamic(func() s.Attr {
				gen := a.Settings.Get().General.Normalized()
				return s.Of(
					s.Font(editorFontFamily(gen.FontFamily)),
					s.FontSize(min(18, float32(gen.FontSize))),
					s.LineHeight(min(1.5, gen.LineHeight)),
					s.FontWeight(s.Weight(600)),
					s.TextColor(appPalette.TextPrimary),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
			}))
			ui.Text(l10n.T("愿你能够驱散所有不愿")).Unselectable().Style(s.Dynamic(func() s.Attr {
				gen := a.Settings.Get().General.Normalized()
				return s.Of(
					s.Font(editorFontFamily(gen.FontFamily)),
					s.FontSize(max(11.5, min(14, float32(gen.FontSize)-3))),
					s.LineHeight(min(1.45, gen.LineHeight)),
					s.TextColor(appPalette.TextSecondary),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
			}))
		})
	})
}
