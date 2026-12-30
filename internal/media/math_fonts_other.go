//go:build !darwin && !windows

package media

func systemCJKFontCandidates() []systemFontCandidate {
	return []systemFontCandidate{
		{id: "sys-wqy-microhei", path: "/usr/share/fonts/truetype/wqy/wqy-microhei.ttc", index: 0},
		{id: "sys-droid-fallback", path: "/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf", index: 0},
		{id: "sys-noto-cjk", path: "/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc", index: 0},
	}
}

func systemCJKExtendedCandidates() []systemFontCandidate {
	return []systemFontCandidate{
		{id: "sys-noto-cjk", path: "/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc", index: 0},
	}
}
