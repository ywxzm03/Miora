package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/settings"
)

// SettingsWindowHeight is the fixed height that fits General settings without scrolling.
const SettingsWindowHeight = 712

const (
	settingsNavRowHeight  = 34
	settingsNavPillHeight = 32
	settingsNavGap        = 3
)

var (
	settingsNavPillMotion = ui.Animate(&ui.Transition{
		Position:  true,
		Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.18}},
	})
	settingsSectionMotion = s.Of(
		ui.Animate(&ui.Transition{
			Pose:      true,
			Opacity:   true,
			Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.1}},
		}),
		s.Enter(s.Translate(0, 6), s.Opacity(0)),
	)
)

type settingsNavItem struct {
	section settings.Section
	label   string
	icon    *ui.SVG
}

var settingsNavItems = []settingsNavItem{
	{section: settings.SectionGeneral, label: "通用", icon: icons.Sliders},
	{section: settings.SectionShortcuts, label: "快捷键", icon: icons.Keyboard},
	{section: settings.SectionAbout, label: "关于", icon: icons.Info},
}

func settingsNavMeta(sec settings.Section) settingsNavItem {
	for _, it := range settingsNavItems {
		if it.section == sec {
			return it
		}
	}
	return settingsNavItems[0]
}

func settingsNavIndex(sec settings.Section) int {
	for i, it := range settingsNavItems {
		if it.section == sec {
			return i
		}
	}
	return 0
}

// NewSettingsView returns the root native UI view for the standalone Settings window.
func NewSettingsView(a *app.App) func() {
	return func() {
		c := ui.Current()
		a.EnsurePost(c.Post)
		rootTransparent := windowRootTransparent(c, a, false)
		bindWindowTheme(c, a, rootTransparent)

		ui.OnCleanup(func() {
			a.SetRecordingShortcut(false)
		})

		ui.Shortcut(ui.Cmd, ui.KeyW, a.CloseSettings)

		ui.ToastViewportBase(func(v ui.Element) {
			v.Style(s.AlignSelf(s.Center), s.Margin(s.AutoMargin, 16, 22, 16))
		}, renderWorkspaceToast)
		initialStatusSeq := a.StatusSeq.Peek()
		ui.Watch(a.StatusSeq.Get, func(seq, prev uint64) {
			if seq == 0 || seq == prev || seq == initialStatusSeq {
				return
			}
			initialStatusSeq = 0
			msg := a.StatusMessage.Peek()
			if msg == "" {
				return
			}
			toast := ui.Toast{
				ID:      "mdx-settings-status",
				Title:   msg,
				Timeout: 2200 * time.Millisecond,
			}
			if a.StatusModeChange.Peek() {
				toast.Type = modeChangeToast
			}
			c.AddToast(toast)
		})

		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(func() s.Color {
				if rootTransparent() {
					return s.Transparent
				}
				return appPalette.EditorBg
			}),
		).Children(func() {
			ui.DynamicOn(a.Lang.Get, func(_ l10n.Lang) {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Height(s.Fill),
				).Children(func() {
					settingsSidebarView(a)
					settingsContentPaneView(a)
				})
			})
		})
	}
}

func settingsSidebarView(a *app.App) {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Column().Style(
		s.Width(196),
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Background(settingsSidebarBackground(c)),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderStyle(s.Solid),
		s.BorderColor(appPalette.SidebarDivider),
	).Children(func() {
		// macOS 隐藏标题栏时为红绿灯预留占位；设置窗口固定居中，不开启拖拽
		ui.Show(func() bool { return bar.Get().Left > 0 }, func() {
			ui.Box().Style(s.Dynamic(func() s.Attr {
				b := bar.Get()
				h := max(b.Bottom+6, 36)
				return s.Of(s.Width(s.Fill), s.Height(h), s.NoShrink(true))
			}))
		})

		ui.Row().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			if b.Left > 0 {
				return s.Of(
					s.Width(s.Fill),
					s.Padding(6, 24, 10, 24),
					s.Align(s.Center),
					s.NoShrink(true),
				)
			}
			return s.Of(
				s.Width(s.Fill),
				s.Height(max(float32(52), topBarHeight(b))),
				s.Padding(0, 24),
				s.Align(s.Center),
				s.NoShrink(true),
			)
		})).Children(func() {
			ui.Text(l10n.T("设置")).Style(
				s.FontSize(15.5),
				s.FontWeight(s.Weight(600)),
				s.TextColor(appPalette.TextPrimary),
				s.NoWrap(true),
			)
		})

		ui.Column().Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.Padding(4, 12, 16, 12),
		).Children(func() {
			ui.Box().Style(s.Width(s.Fill)).Children(func() {
				// 弹性滑动的当前项胶囊背景
				ui.Box().PassThrough(true).Style(
					s.Position(s.Absolute),
					s.Left(0),
					s.Right(0),
					s.Top(func() float32 {
						idx := settingsNavIndex(a.SettingsSection.Get())
						return float32(idx*(settingsNavRowHeight+settingsNavGap) + (settingsNavRowHeight-settingsNavPillHeight)/2)
					}),
					s.Height(settingsNavPillHeight),
					s.Radius(appPalette.RowRadius),
					s.Background(appPalette.SelectionBg),
					settingsNavPillMotion,
				)

				ui.Column().Role(ui.RoleTabList).Style(s.Width(s.Fill), s.Gap(settingsNavGap)).Children(func() {
					for _, item := range settingsNavItems {
						it := item
						label := l10n.T(it.label)
						active := func() bool { return a.SettingsSection.Get() == it.section }
						ui.Row().Role(ui.RoleTab).Label(label).AccessSelected(active).Style(
							s.Width(s.Fill),
							s.Height(settingsNavRowHeight),
							s.Padding(0, 10),
							s.Gap(9),
							s.Align(s.Center),
							s.Radius(appPalette.RowRadius),
							s.Cursor(s.CursorPointer),
							s.Pressed(s.Background(appPalette.PressedBg)),
							s.Dynamic(func() s.Attr {
								if active() {
									return s.TextColor(appPalette.TextPrimary)
								}
								return s.Of(s.TextColor(appPalette.SidebarText), selectionHoverBackground)
							}),
						).OnClick(func() {
							a.SelectSettingsSection(it.section)
						}).Children(func() {
							ui.Icon(it.icon).Style(s.Width(15), s.Height(15), s.NoShrink(true))
							ui.Text(label).Style(s.Dynamic(func() s.Attr {
								w := s.Weight(450)
								if active() {
									w = s.Weight(600)
								}
								return s.Of(s.FontSize(13), s.FontWeight(w), s.NoWrap(true))
							}))
						})
					}
				})
			})
		})
	})
}

func settingsContentPaneView(a *app.App) {
	bar := ui.Current().TitleBar()
	ui.Column().Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Background(appPalette.EditorBg),
	).Children(func() {
		// 顶部标题栏（右侧避让 Windows/Linux 系统窗口按钮，固定窗口不可拖拽）
		ui.Row().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			rightPad := max(b.Right+12, 20)
			return s.Of(
				s.Width(s.Fill),
				s.Height(max(float32(52), topBarHeight(b))),
				s.Padding(0, rightPad, 0, 26),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderStyle(s.Solid),
				s.BorderColor(appPalette.HeaderDivider),
				s.NoShrink(true),
			)
		})).Children(func() {
			ui.Text(func() string {
				return l10n.T(settingsNavMeta(a.SettingsSection.Get()).label)
			}).Style(
				s.FontSize(15.5),
				s.FontWeight(s.Weight(600)),
				s.TextColor(appPalette.TextPrimary),
				s.NoWrap(true),
			)

			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
				ui.Show(func() bool {
					return a.SettingsSection.Get() == settings.SectionShortcuts && a.Settings.Get().HasModifiedShortcuts()
				}, func() {
					settingsSecondaryButton(l10n.T("恢复全部默认"), icons.Reset, a.ResetAllShortcuts)
				})
			})
		})

		// 内容主体
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			ui.DynamicOn(a.SettingsSection.Get, func(sec settings.Section) {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), settingsSectionMotion).Children(func() {
					switch sec {
					case settings.SectionGeneral:
						settingsGeneralView(a)
					case settings.SectionShortcuts:
						settingsShortcutsView(a)
					case settings.SectionAbout:
						settingsAboutView(a)
					}
				})
			})
		})
	})
}

func settingsCardGroup(title string, clip bool, rows func()) {
	cardStyle := s.Of(
		s.Width(s.Fill),
		s.Radius(12),
		s.Background(appPalette.CardBg),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(appPalette.CardBorder),
		cardElevation(),
	)
	if clip {
		cardStyle = s.Of(cardStyle, s.Overflow(s.Clip))
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(title).Style(
			s.Padding(0, 4),
			s.FontSize(12),
			s.FontWeight(s.Weight(600)),
			s.LetterSpacing(0.2),
			s.TextColor(appPalette.SectionTitle),
		)
		ui.Column().Style(cardStyle).Children(rows)
	})
}

func settingsRow(title, subtitle string, divider bool, control func()) {
	rowStyle := s.Of(
		s.Width(s.Fill),
		s.Padding(0, 16),
		s.Gap(14),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
	)
	if subtitle != "" {
		rowStyle = s.Of(rowStyle, s.MinHeight(46), s.Padding(7, 16))
	} else {
		rowStyle = s.Of(rowStyle, s.Height(40))
	}
	if divider {
		rowStyle = s.Of(
			rowStyle,
			s.BorderWidth(1, 0, 0, 0),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.Hairline),
		)
	}
	ui.Row().Style(rowStyle).Children(func() {
		if subtitle != "" {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(title).Style(
					s.FontSize(13.5),
					s.FontWeight(s.Weight(500)),
					s.TextColor(appPalette.TextPrimary),
				)
				ui.Text(subtitle).Style(
					s.FontSize(12),
					s.TextColor(appPalette.RowSubtitle),
				)
			})
		} else {
			ui.Text(title).Style(
				s.Grow(1),
				s.MinWidth(0),
				s.FontSize(13.5),
				s.FontWeight(s.Weight(500)),
				s.TextColor(appPalette.TextPrimary),
			)
		}
		ui.Row().Style(s.Align(s.Center), s.NoShrink(true)).Children(control)
	})
}

func settingsSecondaryButton(label string, icon *ui.SVG, onClick func()) {
	ui.Row().Label(label).Role(ui.RoleButton).Style(
		s.Height(30),
		s.Padding(0, 12),
		s.Gap(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(appPalette.CardRadius),
		s.Background(appPalette.ControlBg),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(appPalette.ButtonBorder),
		controlElevation(),
		s.TextColor(appPalette.TextPrimary),
		s.Cursor(s.CursorPointer),
		s.NoShrink(true),
		s.Hover(s.Background(appPalette.ControlHoverBg), s.BorderColor(appPalette.ButtonBorderHover)),
		s.Pressed(s.Background(appPalette.ControlPressedBg), s.Scale(0.97)),
	).OnClick(onClick).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(13), s.Height(13))
		}
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Weight(500)), s.NoWrap(true))
	})
}
