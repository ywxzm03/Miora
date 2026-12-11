package markdown

import "testing"

func TestFindMarkdownLineURLs(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string
	}{
		{
			name: "inline link and remote image",
			line: `See [docs](https://example.com/docs "title") and ![pic](https://cdn.example.com/a.png)`,
			want: []string{"https://example.com/docs", "https://cdn.example.com/a.png"},
		},
		{
			name: "local image ignored, remote image kept",
			line: `![local](./img/a.png) and ![remote](http://example.com/b.jpg)`,
			want: []string{"http://example.com/b.jpg"},
		},
		{
			name: "linked remote image badge preserves order",
			line: `[![badge](https://img.shields.io/badge/go-blue.svg)](https://go.dev)`,
			want: []string{"https://img.shields.io/badge/go-blue.svg", "https://go.dev"},
		},
		{
			name: "autolink and bare URL",
			line: `Visit <https://mygo.run> or https://example.com/path_(1).`,
			want: []string{"https://mygo.run", "https://example.com/path_(1)"},
		},
		{
			name: "reference definition",
			line: `[home]: https://example.com/home "Home"`,
			want: []string{"https://example.com/home"},
		},
		{
			name: "html img and anchor",
			line: `<a href="https://example.com"><img src="https://example.com/a.png" width="120"></a>`,
			want: []string{"https://example.com", "https://example.com/a.png"},
		},
		{
			name: "inline code and comment skipped",
			line: "`https://ignored.dev` <!-- https://comment.dev --> https://real.dev，中文",
			want: []string{"https://real.dev"},
		},
		{
			name: "local html img ignored",
			line: `<img src="./local.png" width="100">`,
			want: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FindMarkdownLineURLs(tc.line)
			if len(got) != len(tc.want) {
				t.Fatalf("got %+v, want %v", got, tc.want)
			}
			for i, w := range tc.want {
				if got[i].URL != w || tc.line[got[i].Start:got[i].End] != w {
					t.Fatalf("[%d] got %+v (slice=%q), want %q", i, got[i], tc.line[got[i].Start:got[i].End], w)
				}
			}
		})
	}
}
