package ui

import (
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
)

// isWelcomeState reports whether the app is in its initial startup welcome state
// before any file or folder has been opened.
func isWelcomeState(a *app.App) bool {
	return a.ActiveTabID.Get() == "" && a.WorkspaceRoot.Get() == ""
}

// workspaceEmptyView renders a calm, uncluttered canvas when a workspace is open but all tabs are closed.
func workspaceEmptyView() {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(0, 0, 36, 0),
		s.Background(lightPalette.EditorBg),
	).Children(func() {
		ui.Icon(iconBrandHash).Style(
			s.Width(52),
			s.Height(52),
			s.TextColor(s.RGBA(44, 44, 49, 0.06)),
		)
	})
}

// welcomeScreenView renders the full-window pure-white welcome page with a draggable title bar
// and centered MDX action + recent folders layout.
func welcomeScreenView(a *app.App) {
	bar := ui.Current().TitleBar()

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(lightPalette.EditorBg),
	).Children(func() {
		ui.Box().DragWindow().Style(s.Dynamic(func() s.Attr {
			return s.Of(s.Width(s.Fill), s.Height(topBarHeight(bar.Get())), s.NoShrink(true))
		}))

		ui.Column().Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.MinHeight(0),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(0, 36, 48, 36),
		).Children(func() {
			ui.Column().Style(s.Dynamic(func() s.Attr {
				w := float32(440)
				if len(a.RecentDirs.Get()) == 0 {
					w = 320
				}
				return s.Of(
					s.Width(w),
					s.MaxWidth(s.Fill),
					s.Gap(18),
				)
			})).Children(func() {
				// Single aligned header row: clean MDX wordmark on left, open action(s) flush-right.
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Gap(16),
				).Children(func() {
					ui.Text("MDX").Style(
						s.FontSize(22),
						s.FontWeight(s.Weight(600)),
						s.TextColor(lightPalette.TextPrimary),
						s.NoWrap(true),
						s.NoShrink(true),
					)

					welcomeOpenActions(a)
				})

				// Recent folders section (always directory paths; single files record their parent directory).
				ui.Show(func() bool { return len(a.RecentDirs.Get()) > 0 }, func() {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Gap(8),
					).Children(func() {
						// Subtle hairline separator between header row and recent list.
						ui.Box().Style(
							s.Width(s.Fill),
							s.Height(1),
							s.Background(lightPalette.BorderSubtle),
						)

						ui.Box().Style(s.Padding(10, 4, 0, 4)).Children(func() {
							ui.Text("最近打开").Style(
								s.FontSize(12),
								s.FontWeight(s.Weight(500)),
								s.TextColor(lightPalette.TextMuted),
							)
						})

						ui.Column().Style(
							s.Width(s.Fill),
							s.Gap(4),
						).Children(func() {
							ui.For(a.RecentDirs, func(dir string) string { return dir }, func(dir string) {
								recentDirRow(a, dir)
							})
						})
					})
				})
			})
		})
	})
}

func welcomeActionButton(label string, onClick func()) {
	ui.Row().Label(label).Role(ui.RoleButton).Style(
		s.Height(32),
		s.Padding(0, 14),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(lightPalette.CardRadius),
		s.Background(lightPalette.SidebarBg),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(lightPalette.ButtonBorder),
		s.Cursor(s.CursorPointer),
		s.NoShrink(true),
		s.Hover(
			s.Background(lightPalette.PillBg),
			s.BorderColor(lightPalette.ButtonBorderHover),
		),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(
			s.FontSize(13),
			s.FontWeight(s.Weight(500)),
			s.TextColor(lightPalette.TextPrimary),
			s.NoWrap(true),
		)
	})
}

func welcomeOpenActions(a *app.App) {
	// On platforms supporting unified file+folder picker (macOS): single clean "打开" button.
	if a.SupportsUnifiedOpen() {
		welcomeActionButton("打开", func() {
			a.OpenAnyDialog()
		})
		return
	}

	// On platforms whose OS dialog splits files vs folders (Windows): two independent buttons.
	ui.Row().Style(
		s.Align(s.Center),
		s.Gap(8),
		s.NoShrink(true),
	).Children(func() {
		welcomeActionButton("打开文件", func() {
			a.OpenFilesDialog()
		})
		welcomeActionButton("打开文件夹", func() {
			a.OpenFolderDialog()
		})
	})
}

func recentDirRow(a *app.App, dir string) {
	name := filepath.Base(dir)
	if name == "." || name == string(filepath.Separator) {
		name = dir
	}
	hovered := ui.NewSignal(false)
	ui.Row().Role(ui.RoleButton).Label(dir).Style(s.Dynamic(func() s.Attr {
		bg := s.Transparent
		if hovered.Get() {
			bg = lightPalette.RecentHoverBg
		}
		return s.Of(
			s.Width(s.Fill),
			s.Padding(11, 14),
			s.Gap(12),
			s.Align(s.Center),
			s.Radius(12),
			s.Background(bg),
			s.Cursor(s.CursorPointer),
		)
	})).OnHover(func(in bool) {
		hovered.Set(in)
	}).OnClick(func() {
		a.OpenFolderPath(dir)
	}).Children(func() {
		ui.Icon(iconFolder).Style(s.Dynamic(func() s.Attr {
			c := lightPalette.RecentIcon
			if hovered.Get() {
				c = lightPalette.RecentIconHover
			}
			return s.Of(
				s.Width(17),
				s.Height(17),
				s.TextColor(c),
				s.NoShrink(true),
			)
		}))
		ui.Column().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Gap(2),
		).Children(func() {
			ui.Text(name).Style(s.Dynamic(func() s.Attr {
				c := lightPalette.RecentTitle
				if hovered.Get() {
					c = lightPalette.RecentTitleHover
				}
				return s.Of(
					s.FontSize(13),
					s.FontWeight(s.Weight(500)),
					s.TextColor(c),
					s.NoWrap(true),
					s.MaxLines(1),
				)
			}))
			ui.Text(dir).Style(s.Dynamic(func() s.Attr {
				c := lightPalette.RecentPath
				if hovered.Get() {
					c = lightPalette.RecentIconHover
				}
				return s.Of(
					s.FontSize(11.5),
					s.TextColor(c),
					s.NoWrap(true),
					s.MaxLines(1),
				)
			}))
		})
		ui.Icon(iconChevronRight).Style(s.Dynamic(func() s.Attr {
			c := lightPalette.RecentIcon
			if hovered.Get() {
				c = lightPalette.RecentIconHover
			}
			return s.Of(
				s.Width(13),
				s.Height(13),
				s.TextColor(c),
				s.NoShrink(true),
			)
		}))
	})
}
