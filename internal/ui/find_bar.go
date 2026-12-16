package ui

import (
	"fmt"
	"time"

	editor "github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/l10n"
)

const (
	findBarInputWidth  float32 = 228
	findBarInputHeight float32 = 30
	findBarIconBtnSize float32 = 26
)

var findBarEnterMotion = s.Of(
	ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 180 * time.Millisecond, Bounce: 0.12}}}),
	s.Enter(s.Translate(0, -6), s.Opacity(0)),
)

func renderEditorFindBar(bar ui.Element, f *editor.FindBar) {
	// 仅保留关键词字面量匹配（不区分大小写）
	if f.Regexp().Peek() {
		f.Regexp().Set(false)
	}
	if f.CaseSensitive().Peek() {
		f.CaseSensitive().Set(false)
	}
	if f.WholeWord().Peek() {
		f.WholeWord().Set(false)
	}
	if f.InSelection().Peek() {
		f.InSelection().Set(false)
	}

	bar.Style(
		s.Direction(s.Vertical),
		s.Gap(6),
		s.Padding(7, 8),
		s.Radius(13),
		s.Background(appPalette.SurfaceElevated),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(appPalette.PopoverBorder),
		s.Shadow(
			s.BoxShadow{Y: 2, Blur: 8, Color: appPalette.PopoverShadow1},
			s.BoxShadow{Y: 8, Blur: 22, Color: appPalette.PopoverShadow2},
		),
		findBarEnterMotion,
	)

	queryFocused := ui.NewSignal(false)
	replaceFocused := ui.NewSignal(false)

	matchInfo := func() (count, current int, hasQuery bool) {
		_ = f.Status().Get()
		hasQuery = f.Query().Get() != ""
		count, current = f.Matches()
		return count, current, hasQuery
	}
	hasMatches := func() bool {
		count, _, _ := matchInfo()
		return count > 0
	}

	toggleReplaceTip := fmt.Sprintf("%s (%s)", l10n.T("切换替换"), ui.ShortcutText(ui.Cmd, ui.KeyR))
	prevTip := fmt.Sprintf("%s (%s)", l10n.T("上一个匹配"), ui.ShortcutText(ui.Shift, ui.KeyEnter))
	nextTip := fmt.Sprintf("%s (%s)", l10n.T("下一个匹配"), ui.ShortcutText(0, ui.KeyEnter))
	replaceTip := fmt.Sprintf("%s (%s)", l10n.T("替换"), shortcutDisplayText("CmdOrCtrl+Shift+Semicolon"))
	replaceAllTip := fmt.Sprintf("%s (%s)", l10n.T("全部替换"), shortcutDisplayText("CmdOrCtrl+Shift+Quote"))

	// 查找行
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		if f.CanReplace() {
			r := f.Replacing()
			findBarIconButton(
				l10n.T("切换替换"),
				toggleReplaceTip,
				func() bool { return true },
				func() {
					if r.Peek() {
						r.Set(false)
					} else {
						f.OpenReplace()
					}
				},
				func() {
					ui.Show(r, func() {
						ui.Icon(iconChevronDown).Style(s.Width(14), s.Height(14))
					}, func() {
						ui.Icon(iconChevronRight).Style(s.Width(14), s.Height(14))
					})
				},
			)
		}

		ui.Box().Style(s.Grow(1), s.MinWidth(findBarInputWidth)).Children(func() {
			f.QueryInput(
				ui.TextInput(f.Query()).Placeholder(l10n.T("查找…")),
			).Label(l10n.T("查找")).FocusRing(false).OnFocus(queryFocused.Set).Style(findBarFieldStyle(queryFocused, 28, 60))

			ui.Row().Style(
				s.Position(s.Absolute), s.Left(8), s.Top(0), s.Bottom(0), s.Align(s.Center),
			).IgnoreInput(true).Children(func() {
				ui.Icon(iconSearch).Style(s.Width(14), s.Height(14), s.TextColor(appPalette.TextMuted))
			})

			ui.Row().Style(
				s.Position(s.Absolute), s.Right(8), s.Top(0), s.Bottom(0), s.Align(s.Center),
			).IgnoreInput(true).Children(func() {
				ui.Text(func() string {
					count, current, hasQuery := matchInfo()
					if !hasQuery {
						return ""
					}
					if count == 0 {
						return "0/0"
					}
					return fmt.Sprintf("%d/%d", current+1, count)
				}).Role(ui.RoleStatus).Style(s.Dynamic(func() s.Attr {
					count, _, hasQuery := matchInfo()
					color := appPalette.TextMuted
					if hasQuery && count == 0 {
						color = appPalette.DangerText
					}
					return s.Of(s.FontSize(11.5), s.FontWeight(s.Weight(500)), s.TextColor(color), s.NoWrap(true))
				}))
			})
		})

		ui.Box().Style(
			s.Width(1), s.Height(14), s.Background(appPalette.BorderSubtle), s.NoShrink(true),
		)

		ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
			findBarIconButton(
				l10n.T("上一个匹配"),
				prevTip,
				hasMatches,
				f.Previous,
				func() { ui.Icon(iconChevronUp).Style(s.Width(14), s.Height(14)) },
			)

			findBarIconButton(
				l10n.T("下一个匹配"),
				nextTip,
				hasMatches,
				f.Next,
				func() { ui.Icon(iconChevronDown).Style(s.Width(14), s.Height(14)) },
			)

			findBarIconButton(
				l10n.T("关闭查找"),
				l10n.T("关闭"),
				func() bool { return true },
				f.Close,
				func() { ui.Icon(iconClose).Style(s.Width(14), s.Height(14)) },
			)
		})
	})

	// 替换行
	if f.CanReplace() {
		ui.Show(f.Replacing(), func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(6),
				ui.Animate(&ui.Transition{Animation: workspaceMotion}),
				s.Enter(s.Collapse(true)),
				s.Exit(s.Collapse(true)),
			).Children(func() {
				ui.Box().Style(s.Width(findBarIconBtnSize), s.Height(1), s.NoShrink(true))

				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					f.ReplacementInput(
						ui.TextInput(f.Replacement()).Placeholder(l10n.T("替换为…")),
					).Label(l10n.T("替换为")).FocusRing(false).OnFocus(replaceFocused.Set).Style(findBarFieldStyle(replaceFocused, 10, 10))
				})

				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					findBarActionButton(l10n.T("替换"), replaceTip, false, hasMatches, f.Replace)
					findBarActionButton(l10n.T("全部替换"), replaceAllTip, true, hasMatches, f.ReplaceAll)
				})
			})
		})
	}
}

func findBarFieldStyle(focused *ui.Signal[bool], padLeft, padRight float32) s.Attr {
	return s.Of(
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Height(findBarInputHeight),
		s.Padding(0, padRight, 0, padLeft),
		s.Radius(8),
		s.Background(appPalette.HoverBg),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.TextColor(appPalette.TextPrimary),
		s.CaretColor(appPalette.TextPrimary),
		s.FontSize(13),
		s.Dynamic(func() s.Attr {
			if focused.Get() {
				return s.Of(s.Background(appPalette.ControlBg), s.BorderColor(appPalette.ButtonBorderHover))
			}
			return s.BorderColor(appPalette.BorderSubtle)
		}),
	)
}

func findBarIconButton(label, tip string, enabled func() bool, onClick func(), icon func()) ui.Element {
	return ui.Box().
		Role(ui.RoleButton).
		Label(label).
		Tooltip(tip).
		KeepFocus().
		Style(
			s.Width(findBarIconBtnSize),
			s.Height(findBarIconBtnSize),
			s.Radius(7),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Dynamic(func() s.Attr {
				if !enabled() {
					return s.Of(
						s.TextColor(appPalette.TextMuted),
						s.Opacity(0.38),
						s.Cursor(s.CursorDefault),
					)
				}
				return s.Of(
					s.TextColor(appPalette.TextSecondary),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(appPalette.HoverBg), s.TextColor(appPalette.TextPrimary)),
					s.Pressed(s.Background(appPalette.SelectionBg)),
				)
			}),
		).
		OnClick(func() {
			if enabled() {
				onClick()
			}
		}).
		Children(icon)
}

func findBarActionButton(label, tip string, primary bool, enabled func() bool, onClick func()) {
	ui.Box().
		Role(ui.RoleButton).
		Label(label).
		Tooltip(tip).
		KeepFocus().
		Style(
			s.Height(28),
			s.Padding(0, 10),
			s.Radius(7),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Dynamic(func() s.Attr {
				if !enabled() {
					if primary {
						return s.Of(
							s.Background(appPalette.BrandTileBg),
							s.TextColor(appPalette.PrimaryText),
							s.Opacity(0.35),
							s.Cursor(s.CursorDefault),
						)
					}
					return s.Of(
						s.Background(appPalette.ControlBg),
						s.BorderWidth(1),
						s.BorderStyle(s.Solid),
						s.BorderColor(appPalette.BorderSubtle),
						s.TextColor(appPalette.TextMuted),
						s.Opacity(0.45),
						s.Cursor(s.CursorDefault),
					)
				}
				if primary {
					return s.Of(
						s.Background(appPalette.BrandTileBg),
						s.TextColor(appPalette.PrimaryText),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(appPalette.PrimaryButtonHover)),
					)
				}
				return s.Of(
					s.Background(appPalette.ControlBg),
					s.BorderWidth(1),
					s.BorderStyle(s.Solid),
					s.BorderColor(appPalette.ButtonBorder),
					s.TextColor(appPalette.TextPrimary),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(appPalette.ControlHoverBg), s.BorderColor(appPalette.ButtonBorderHover)),
					s.Pressed(s.Background(appPalette.SelectionBg)),
				)
			}),
		).
		OnClick(func() {
			if enabled() {
				onClick()
			}
		}).
		Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Weight(500)), s.NoWrap(true))
		})
}
