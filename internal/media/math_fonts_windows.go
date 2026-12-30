//go:build windows

package media

import (
	"os"
	"path/filepath"
)

func systemCJKFontCandidates() []systemFontCandidate {
	windir := os.Getenv("WINDIR")
	if windir == "" {
		windir = `C:\Windows`
	}
	fontsDir := filepath.Join(windir, "Fonts")
	return []systemFontCandidate{
		{id: "sys-simhei", path: filepath.Join(fontsDir, "simhei.ttf"), index: 0},
		{id: "sys-msyh", path: filepath.Join(fontsDir, "msyh.ttc"), index: 0},
		{id: "sys-simsun", path: filepath.Join(fontsDir, "simsun.ttc"), index: 0},
	}
}

func systemCJKExtendedCandidates() []systemFontCandidate {
	windir := os.Getenv("WINDIR")
	if windir == "" {
		windir = `C:\Windows`
	}
	fontsDir := filepath.Join(windir, "Fonts")
	return []systemFontCandidate{
		{id: "sys-msyh", path: filepath.Join(fontsDir, "msyh.ttc"), index: 0},
		{id: "sys-simsun", path: filepath.Join(fontsDir, "simsun.ttc"), index: 0},
	}
}
