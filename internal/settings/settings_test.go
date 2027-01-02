package settings

import (
	"path/filepath"
	"testing"
)

func TestDefaultShortcutsAreUniqueAndOnlyExistingOnesFilled(t *testing.T) {
	cats := ShortcutCategories()
	if len(cats) == 0 || cats[0].ID != CategoryQuickCreate || cats[0].Label != "快速创建" {
		t.Fatalf("first category = %+v, want 快速创建", cats)
	}
	def := Default()
	expectedDefaults := map[ActionID]string{
		ActionCodeBlock:      "CmdOrCtrl+Alt+C",
		ActionMathBlock:      "CmdOrCtrl+Alt+B",
		ActionImage:          defaultImageShortcut(),
		ActionTable:          "CmdOrCtrl+Alt+T",
		ActionHorizontalRule: "CmdOrCtrl+Alt+Minus",
		ActionBold:           "CmdOrCtrl+B",
		ActionItalic:         "CmdOrCtrl+I",
		ActionStrikethrough:  "CmdOrCtrl+U",
		ActionInlineCode:     "CmdOrCtrl+E",
		ActionImmersiveMode:  "CmdOrCtrl+Shift+Enter",
		ActionTypewriterMode: "CmdOrCtrl+Shift+P",
	}
	seen := make(map[string]ActionID, len(expectedDefaults))
	for _, sp := range ShortcutSpecs() {
		got := def.Shortcut(sp.ID)
		if want := expectedDefaults[sp.ID]; got != want {
			t.Fatalf("action %q default = %q, want %q", sp.ID, got, want)
		}
		if got == "" {
			continue
		}
		if prev, dup := seen[got]; dup {
			t.Fatalf("duplicate default shortcut %q for %q and %q", got, prev, sp.ID)
		}
		seen[got] = sp.ID
	}
}

func TestNormalizeAccelerator(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"shift+cmdorctrl+enter", "CmdOrCtrl+Shift+Enter"},
		{"Cmd+\\", "CmdOrCtrl+Backslash"},
		{"cmd+shift+.", "CmdOrCtrl+Shift+Period"},
		{"alt+cmd+c", "CmdOrCtrl+Alt+C"},
		{"option+cmd+-", "CmdOrCtrl+Alt+Minus"},
		{"ctrl+cmd+i", "CmdOrCtrl+Ctrl+I"},
		{"  ", ""},
	}
	for _, tc := range cases {
		if got := NormalizeAccelerator(tc.in); got != tc.want {
			t.Fatalf("NormalizeAccelerator(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDefaultFontAndExplicitSerifFont(t *testing.T) {
	store := NewFileStore(filepath.Join(t.TempDir(), "settings.json"))
	got, err := store.Load()
	if err != nil || got.General.FontFamily != FontFamilySystem {
		t.Fatalf("default font = %q, load error = %v, want system font", got.General.FontFamily, err)
	}
	got.General.FontFamily = FontFamilySerif
	if err := store.Save(got); err != nil {
		t.Fatal(err)
	}
	got, err = store.Load()
	if err != nil || got.General.FontFamily != FontFamilySerif {
		t.Fatalf("saved font = %q, load error = %v, want serif", got.General.FontFamily, err)
	}
}

func TestConflictDetectionAndStoreRoundTrip(t *testing.T) {
	store := NewFileStore(filepath.Join(t.TempDir(), "settings.json"))
	st := Default()
	if sp, ok := st.ConflictWith(ActionBold, "CmdOrCtrl+I"); !ok || sp.ID != ActionItalic {
		t.Fatalf("expected conflict with italic, got (%+v, %v)", sp, ok)
	}
	if _, ok := st.ConflictWith(ActionItalic, "CmdOrCtrl+I"); ok {
		t.Fatal("action should not conflict with itself")
	}

	if st.General.Theme != ThemeSystem {
		t.Fatalf("default theme = %q, want %q", st.General.Theme, ThemeSystem)
	}
	if st.General.SidebarTransparency != DefaultSidebarTransparency {
		t.Fatalf("default sidebar transparency = %d, want %d", st.General.SidebarTransparency, DefaultSidebarTransparency)
	}
	if st.General.TypewriterMode {
		t.Fatal("default TypewriterMode = true, want false")
	}
	if got := (GeneralConfig{Theme: "invalid"}).Normalized().Theme; got != ThemeSystem {
		t.Fatalf("invalid theme normalized to %q, want %q", got, ThemeSystem)
	}
	if got := (GeneralConfig{SidebarTransparency: -10}).Normalized().SidebarTransparency; got != MinSidebarTransparency {
		t.Fatalf("negative sidebar transparency normalized to %d, want %d", got, MinSidebarTransparency)
	}
	if got := (GeneralConfig{SidebarTransparency: 150}).Normalized().SidebarTransparency; got != MaxSidebarTransparency {
		t.Fatalf("overflow sidebar transparency normalized to %d, want %d", got, MaxSidebarTransparency)
	}

	st.Shortcuts[ActionBold] = "" // intentionally cleared default
	st.Shortcuts[ActionHeading1] = "CmdOrCtrl+Shift+1"
	st.General = GeneralConfig{
		Theme:               ThemeDark,
		SidebarTransparency: 45,
		Language:            LanguageEn,
		FontSize:            20,
		FontFamily:          FontFamilySerif,
		LineHeight:          1.9,
		ReadingWidth:        1060,
		CursorMotion:        false,
		AutoSave:            true,
		TypewriterMode:      true,
	}
	st.Updates = UpdateConfig{
		AutoCheck:    false,
		AutoDownload: true,
	}

	if err := store.Save(st); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got := loaded.Shortcut(ActionBold); got != "" {
		t.Fatalf("cleared bold shortcut = %q, want empty", got)
	}
	if got := loaded.Shortcut(ActionHeading1); got != "CmdOrCtrl+Shift+1" {
		t.Fatalf("heading1 shortcut = %q, want CmdOrCtrl+Shift+1", got)
	}
	if got := loaded.Shortcut(ActionHeading2); got != "" {
		t.Fatalf("untouched heading2 shortcut = %q, want empty", got)
	}
	if !loaded.IsShortcutModified(ActionBold) || !loaded.IsShortcutModified(ActionHeading1) || loaded.IsShortcutModified(ActionItalic) {
		t.Fatal("IsShortcutModified mismatch")
	}
	if loaded.General != st.General {
		t.Fatalf("loaded general = %+v, want %+v", loaded.General, st.General)
	}
	if loaded.Updates != st.Updates {
		t.Fatalf("loaded updates = %+v, want %+v", loaded.Updates, st.Updates)
	}
}
