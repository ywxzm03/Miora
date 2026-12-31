package markdown

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/ywxzm03/Miora/internal/icons"
)

var alertIcons = [5]*ui.SVG{
	icons.AlertNote,
	icons.AlertTip,
	icons.AlertImportant,
	icons.AlertWarning,
	icons.AlertCaution,
}

// alertIcon returns the icon of an alert's kind, or nil.
func alertIcon(a parser.Alert) *ui.SVG {
	if a == parser.NoAlert || int(a) > len(alertIcons) {
		return nil
	}
	return alertIcons[a-1]
}
