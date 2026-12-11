package markdown

import "testing"

func TestNormalizeCodeLanguage(t *testing.T) {
	cases := []struct {
		raw         string
		wantDisplay string
		wantSyntax  string
	}{
		{"", "", ""},
		{"  go  ", "go", "go"},
		{"Go", "go", "go"},
		{"C++", "c++", "c++"},
		{"c#", "c#", "c#"},
		{"language-python", "python", "python"},
		{"lang-TypeScript", "typescript", "typescript"},
		{".rs", "rs", "rs"},
		{"go{1,3-5}", "go", "go"},
		{"ts:src/app.ts", "ts", "ts"},
		{"js[index.js]", "js", "js"},
		{"powershell", "powershell", "shell"},
		{"dotenv", "dotenv", "shell"},
		{"gradle", "gradle", "java"},
		{"jsonl", "jsonl", "json"},
		{"typescriptreact", "tsx", "tsx"},
		{"plaintext", "plaintext", ""},
		{"txt", "txt", ""},
		{"{1,2}", "", ""},
	}
	for _, tc := range cases {
		gotDisplay, gotSyntax := NormalizeCodeLanguage(tc.raw)
		if gotDisplay != tc.wantDisplay || gotSyntax != tc.wantSyntax {
			t.Errorf("NormalizeCodeLanguage(%q) = (%q, %q), want (%q, %q)",
				tc.raw, gotDisplay, gotSyntax, tc.wantDisplay, tc.wantSyntax)
		}
	}
}
