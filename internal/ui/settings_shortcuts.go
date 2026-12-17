package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/settings"
)

var shortcutPillMotion = ui.Animate(&ui.Transition{
	Pose:      true,
	Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 180 * time.Millisecond, Bounce: 0.16}},
})

func settingsShortcutsView(a *app.App) {
	recordingID := ui.NewSignal(settings.ActionID(""))
	errorMsg := ui.NewSignal("")

	stopRecording := func() {
		if recordingID.Peek() != "" {
			recordingID.Set("")
		}
		errorMsg.Set("")
		a.SetRecordingShortcut(false)
	}
	startRecording := func(id settings.ActionID) {
		recordingID.Set(id)
		errorMsg.Set("")
		a.SetRecordingShortcut(true)
	}
	ui.OnCleanup(stopRecording)

	ui.ScrollView().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(16, 26, 24, 26),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(18)).Children(func() {
			allSpecs := settings.ShortcutSpecs()
			for _, cat := range settings.ShortcutCategories() {
				var items []settings.ShortcutSpec
				for _, sp := range allSpecs {
					if sp.Category == cat.ID {
						items = append(items, sp)
					}
				}
				if len(items) == 0 {
					continue
				}
				shortcutCategoryGroupView(a, l10n.T(cat.Label), items, recordingID, errorMsg, startRecording, stopRecording)
			}
		})
	})
}

func shortcutCategoryGroupView(
	a *app.App,
	title string,
	items []settings.ShortcutSpec,
	recordingID *ui.Signal[settings.ActionID],
	errorMsg *ui.Signal[string],
	startRecording func(settings.ActionID),
	stopRecording func(),
) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(title).Style(
			s.Padding(0, 4),
			s.FontSize(12),
			s.FontWeight(s.Weight(600)),
			s.TextColor(appPalette.TextMuted),
		)

		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(12),
			s.Background(appPalette.CardBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.BorderSubtle),
			s.Overflow(s.Clip),
		).Children(func() {
			for i, spec := range items {
				shortcutRowView(a, spec, i > 0, recordingID, errorMsg, startRecording, stopRecording)
			}
		})
	})
}

func shortcutRowView(
	a *app.App,
	spec settings.ShortcutSpec,
	divider bool,
	recordingID *ui.Signal[settings.ActionID],
	errorMsg *ui.Signal[string],
	startRecording func(settings.ActionID),
	stopRecording func(),
) {
	isRecording := func() bool { return recordingID.Get() == spec.ID }
	currentAccel := func() string { return a.Settings.Get().Shortcut(spec.ID) }
	isModified := func() bool { return a.Settings.Get().IsShortcutModified(spec.ID) }
	controlsHovered := ui.NewSignal(false)
	label := l10n.T(spec.Label)

	rowStyle := s.Of(
		s.Width(s.Fill),
		s.Height(46),
		s.Padding(0, 14),
		s.Gap(12),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Hover(s.Background(appPalette.RowHoverBg)),
	)
	if divider {
		rowStyle = s.Of(
			rowStyle,
			s.BorderWidth(1, 0, 0, 0),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.BorderSubtle),
		)
	}

	ui.Row().Style(rowStyle).Children(func() {
		ui.Text(label).Style(
			s.Grow(1),
			s.MinWidth(0),
			s.FontSize(13.5),
			s.FontWeight(s.Weight(500)),
			s.TextColor(appPalette.TextPrimary),
			s.NoWrap(true),
		)

		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).OnHover(controlsHovered.Set).Children(func() {
			ui.Show(func() bool { return controlsHovered.Get() && isModified() }, func() {
				ui.Box().Label(l10n.F("恢复默认 %s", label)).Role(ui.RoleButton).Style(
					s.Width(26),
					s.Height(26),
					s.Radius(7),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.TextColor(appPalette.TextMuted),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(appPalette.SelectionBg), s.TextColor(appPalette.TextPrimary)),
				).OnClick(func() {
					stopRecording()
					_ = a.ResetShortcut(spec.ID)
				}).Children(func() {
					ui.Icon(iconReset).Style(s.Width(13), s.Height(13))
				})
			})

			ui.Show(func() bool { return (controlsHovered.Get() || isRecording()) && currentAccel() != "" }, func() {
				ui.Row().Label(l10n.F("清空快捷键 %s", label)).Role(ui.RoleButton).KeepFocus().Style(
					s.Height(26),
					s.Radius(7),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.TextColor(appPalette.TextMuted),
					s.Cursor(s.CursorPointer),
					s.NoShrink(true),
					s.Hover(s.Background(appPalette.SelectionBg), s.TextColor(appPalette.TextPrimary)),
					s.Dynamic(func() s.Attr {
						if isRecording() {
							return s.Padding(0, 8)
						}
						return s.Width(26)
					}),
				).OnClick(func() {
					_ = a.SetShortcut(spec.ID, "")
					stopRecording()
				}).Children(func() {
					ui.Show(isRecording, func() {
						ui.Text(l10n.T("无快捷键")).Style(s.FontSize(12), s.FontWeight(s.Weight(500)), s.NoWrap(true))
					}, func() {
						ui.Icon(iconClose).Style(s.Width(12), s.Height(12))
					})
				})
			})

			shortcutRecorderPill(a, spec, label, isRecording, currentAccel, errorMsg, startRecording, stopRecording)
		})
	})
}

func shortcutRecorderPill(
	a *app.App,
	spec settings.ShortcutSpec,
	label string,
	isRecording func() bool,
	currentAccel func() string,
	errorMsg *ui.Signal[string],
	startRecording func(settings.ActionID),
	stopRecording func(),
) {
	var pill ui.Element
	pill = ui.Row().
		Label(l10n.F("修改快捷键 %s", label)).
		Role(ui.RoleButton).
		Focusable().
		FocusRing(false).
		Style(
			s.MinWidth(136),
			s.Height(30),
			s.Padding(0, 12),
			s.Radius(8),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.NoShrink(true),
			shortcutPillMotion,
			s.Dynamic(func() s.Attr {
				rec := isRecording()
				hasErr := rec && errorMsg.Get() != ""
				switch {
				case hasErr:
					return s.Of(
						s.Background(s.LightDark(s.RGBA(217, 45, 32, 0.08), s.RGBA(248, 113, 113, 0.16))),
						s.BorderWidth(1.5),
						s.BorderStyle(s.Solid),
						s.BorderColor(ld("#D92D20", "#F87171")),
					)
				case rec:
					return s.Of(
						s.Background(s.LightDark(s.RGBA(0, 122, 255, 0.08), s.RGBA(0, 122, 255, 0.18))),
						s.BorderWidth(1.5),
						s.BorderStyle(s.Solid),
						s.BorderColor(popoverMenuAccentBlue),
						s.Scale(1.02),
					)
				case currentAccel() == "":
					return s.Of(
						s.Background(s.Transparent),
						s.BorderWidth(1),
						s.BorderStyle(s.Solid),
						s.BorderColor(appPalette.ButtonBorder),
						s.Hover(s.Background(appPalette.ControlBg), s.BorderColor(appPalette.ButtonBorderHover)),
					)
				default:
					return s.Of(
						s.Background(appPalette.ControlBg),
						s.BorderWidth(1),
						s.BorderStyle(s.Solid),
						s.BorderColor(appPalette.ButtonBorder),
						s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.LightDark(s.RGBA(0, 0, 0, 0.04), s.RGBA(0, 0, 0, 0.22))}),
						s.Hover(s.BorderColor(appPalette.ButtonBorderHover), s.Background(appPalette.ControlHoverBg)),
					)
				}
			}),
		).
		OnClick(func() {
			if isRecording() {
				stopRecording()
				return
			}
			startRecording(spec.ID)
			pill.Focus()
		}).
		OnFocus(func(in bool) {
			if !in && isRecording() {
				stopRecording()
			}
		}).
		OnKey(func(ev ui.KeyEvent) bool {
			if !isRecording() {
				if ev.Mods == 0 && (ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace) {
					startRecording(spec.ID)
					return true
				}
				return false
			}
			// Consume all keys while recording so Escape cancels recording instead of closing Settings.
			if ev.Key == ui.KeyUnknown {
				return true
			}
			if ev.Mods == 0 && ev.Key == ui.KeyEscape {
				stopRecording()
				return true
			}
			if ev.Mods == 0 && (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete) {
				_ = a.SetShortcut(spec.ID, "")
				stopRecording()
				return true
			}
			if ev.Key == ui.KeyTab && ev.Mods&^ui.Shift == 0 {
				stopRecording()
				return false
			}
			if !isRecordableShortcut(ev.Mods, ev.Key) {
				errorMsg.Set(l10n.T("请配合修饰键或功能键"))
				return true
			}
			accel := formatShortcutKey(ev.Mods, ev.Key)
			if label, reserved := reservedAppShortcutLabel(accel); reserved {
				errorMsg.Set(l10n.F("系统保留：%s", label))
				return true
			}
			if err := a.SetShortcut(spec.ID, accel); err != nil {
				errorMsg.Set(err.Error())
				return true
			}
			stopRecording()
			return true
		})

	pill.Children(func() {
		ui.Text(func() string {
			if isRecording() {
				if msg := errorMsg.Get(); msg != "" {
					return msg
				}
				return l10n.T("按下快捷键…")
			}
			if text := shortcutDisplayText(currentAccel()); text != "" {
				return text
			}
			return l10n.T("未设置")
		}).Style(s.Dynamic(func() s.Attr {
			rec := isRecording()
			color := appPalette.TextPrimary
			weight := s.Weight(550)
			switch {
			case rec && errorMsg.Get() != "":
				color = ld("#D92D20", "#F87171")
				weight = s.Weight(500)
			case rec:
				color = popoverMenuAccentBlue
				weight = s.Weight(500)
			case currentAccel() == "":
				color = appPalette.TextMuted
				weight = s.Weight(400)
			}
			return s.Of(
				s.FontSize(12.5),
				s.FontWeight(weight),
				s.TextColor(color),
				s.NoWrap(true),
			)
		}))
	})
}
