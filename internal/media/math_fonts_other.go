//go:build !darwin && !windows

package media

func systemCJKFontCandidates() []systemFontCandidate {
	return nil
}
