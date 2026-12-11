//go:build darwin

package media

func systemCJKFontCandidates() []systemFontCandidate {
	return []systemFontCandidate{
		{id: "sys-hiragino-gb", path: "/System/Library/Fonts/Hiragino Sans GB.ttc", index: 0},
		{id: "sys-stheiti-light", path: "/System/Library/Fonts/STHeiti Light.ttc", index: 0},
		{id: "sys-pingfang", path: "/System/Library/Fonts/PingFang.ttc", index: 0},
		{id: "sys-arial-unicode", path: "/System/Library/Fonts/Supplemental/Arial Unicode.ttf", index: 0},
	}
}
