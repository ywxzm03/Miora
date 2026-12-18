package markdown

import "github.com/egoist/mygo/ui/markdown/parser"

// PreviewExtensions defines the Markdown syntax extensions enabled across Miora
// preview rendering, outline extraction, and preview preprocessing.
const PreviewExtensions = parser.GFM |
	parser.ExtAlerts |
	parser.ExtFrontmatter |
	parser.ExtFootnotes |
	parser.ExtMath |
	parser.ExtDollarMath
