package l10n

import "testing"

func TestMatchPreferredLocale(t *testing.T) {
	cases := []struct {
		name      string
		preferred []string
		want      string
	}{
		{"en-CN before zh-Hans-CN", []string{"en-CN", "zh-Hans-CN"}, "en"},
		{"zh-Hans-CN before en-US", []string{"zh-Hans-CN", "en-US"}, "zh-Hans"},
		{"zh-Hant-TW before en-US", []string{"zh-Hant-TW", "en-US"}, "zh-Hans"},
		{"posix zh_CN.UTF-8", []string{"zh_CN.UTF-8"}, "zh-Hans"},
		{"secondary zh-Hans after ja", []string{"ja-JP", "zh-Hans-CN"}, "zh-Hans"},
		{"secondary en after de", []string{"de-DE", "en-GB"}, "en"},
		{"unmatched non-zh falls back to en", []string{"fr-FR", "de-DE"}, "en"},
		{"posix C locale ignored", []string{"C", "POSIX"}, ""},
		{"empty list", nil, ""},
	}
	for _, tc := range cases {
		if got := MatchPreferredLocale(tc.preferred); got != tc.want {
			t.Errorf("%s: MatchPreferredLocale(%v) = %q, want %q", tc.name, tc.preferred, got, tc.want)
		}
	}
}

func TestResolve(t *testing.T) {
	if got := Resolve("", "en"); got != En {
		t.Fatalf("Resolve(system, en) = %v, want En", got)
	}
	if got := Resolve("", "en-CN"); got != En {
		t.Fatalf("Resolve(system, en-CN) = %v, want En", got)
	}
	if got := Resolve("", "zh-Hans"); got != Zh {
		t.Fatalf("Resolve(system, zh-Hans) = %v, want Zh", got)
	}
	if got := Resolve("zh-Hans", "en"); got != Zh {
		t.Fatalf("Resolve(zh-Hans, en) = %v, want Zh", got)
	}
	if got := Resolve("en", "zh-Hans"); got != En {
		t.Fatalf("Resolve(en, zh-Hans) = %v, want En", got)
	}
}
