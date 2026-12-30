//go:build darwin

package media

func systemCJKFontCandidates() []systemFontCandidate {
	// 优先采用 3.2MB 轻量 TrueType 简体面，避免 CFF 字体解析带来的数百 MB 临时分配
	return []systemFontCandidate{
		{id: "sys-songti-sc-compact", path: "/System/Library/Fonts/Supplemental/Songti.ttc", index: 0},
		{id: "sys-arial-unicode", path: "/System/Library/Fonts/Supplemental/Arial Unicode.ttf", index: 0},
		{id: "sys-hiragino-gb", path: "/System/Library/Fonts/Hiragino Sans GB.ttc", index: 0},
	}
}

func systemCJKExtendedCandidates() []systemFontCandidate {
	return []systemFontCandidate{
		{id: "sys-songti-sc-regular", path: "/System/Library/Fonts/Supplemental/Songti.ttc", index: 6},
		{id: "sys-arial-unicode", path: "/System/Library/Fonts/Supplemental/Arial Unicode.ttf", index: 0},
		{id: "sys-hiragino-gb", path: "/System/Library/Fonts/Hiragino Sans GB.ttc", index: 0},
	}
}
