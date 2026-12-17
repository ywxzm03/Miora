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

func TestReplaceCodeFenceLanguage(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		line    int
		newLang string
		want    string
		wantOK  bool
	}{
		{
			name:    "replace existing backtick language",
			src:     "# Title\n\n```go\nfmt.Println()\n```\n",
			line:    3,
			newLang: "rust",
			want:    "# Title\n\n```rust\nfmt.Println()\n```\n",
			wantOK:  true,
		},
		{
			name:    "add language to unlabeled fence",
			src:     "```\nSELECT 1;\n```\n",
			line:    1,
			newLang: "sql",
			want:    "```sql\nSELECT 1;\n```\n",
			wantOK:  true,
		},
		{
			name:    "clear language to plain text",
			src:     "```java\nclass A {}\n```\n",
			line:    1,
			newLang: "",
			want:    "```\nclass A {}\n```\n",
			wantOK:  true,
		},
		{
			name:    "preserve trailing metadata and CRLF",
			src:     "```go title=\"main.go\"\r\npackage main\r\n```\r\n",
			line:    1,
			newLang: "java",
			want:    "```java title=\"main.go\"\r\npackage main\r\n```\r\n",
			wantOK:  true,
		},
		{
			name:    "preserve tilde fence inside blockquote and list",
			src:     "> - ~~~python\n>   print(1)\n>   ~~~\n",
			line:    1,
			newLang: "go",
			want:    "> - ~~~go\n>   print(1)\n>   ~~~\n",
			wantOK:  true,
		},
		{
			name:    "indented code block returns false",
			src:     "    plain indented code\n",
			line:    1,
			newLang: "go",
			wantOK:  false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, end, repl, ok := ReplaceCodeFenceLanguage(tc.src, tc.line, tc.newLang)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			got := tc.src[:start] + repl + tc.src[end:]
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFilterCodeLanguagesRanking(t *testing.T) {
	cases := []struct {
		query     string
		wantFirst string
		wantEmpty bool
	}{
		{"", "", false},
		{"c", "c", false},
		{"py", "python", false},
		{"pyt", "python", false},
		{"jav", "java", false},
		{"ru", "rust", false},
		{"ts", "typescript", false},
		{"doc", "dockerfile", false},
		{"纯", "", false},
		{"nonexistent-lang", "", true},
	}
	for _, tc := range cases {
		got := FilterCodeLanguages(tc.query)
		if tc.wantEmpty {
			if len(got) != 0 {
				t.Errorf("FilterCodeLanguages(%q) = %v, want empty", tc.query, got)
			}
			continue
		}
		if len(got) == 0 || got[0].ID != tc.wantFirst {
			t.Errorf("FilterCodeLanguages(%q) first = %+v, want ID %q", tc.query, got, tc.wantFirst)
		}
	}
}
