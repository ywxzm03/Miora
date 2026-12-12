package l10n

import "strings"

// Messages 保存 Markdown 视图使用的界面文案
type Messages struct {
	locale string
}

func In(locale string) Messages {
	return Messages{locale: locale}
}

func (m Messages) Copy() string {
	switch language(m.locale) {
	case "ja":
		return "コピー"
	case "zh-Hans":
		return "复制"
	case "zh-Hant":
		return "複製"
	default:
		return "Copy"
	}
}

func (m Messages) CopyCode() string {
	switch language(m.locale) {
	case "ja":
		return "コードをコピー"
	case "zh-Hans":
		return "复制代码"
	case "zh-Hant":
		return "複製程式碼"
	default:
		return "Copy code"
	}
}

func (m Messages) Copied() string {
	switch language(m.locale) {
	case "ja":
		return "コピーしました"
	case "zh-Hans":
		return "已复制"
	case "zh-Hant":
		return "已複製"
	default:
		return "Copied"
	}
}

func (m Messages) FrontMatter() string {
	switch language(m.locale) {
	case "ja":
		return "フロントマター"
	case "zh-Hans", "zh-Hant":
		return "Front Matter"
	default:
		return "Front matter"
	}
}

func (m Messages) CopyAsMarkdown() string {
	switch language(m.locale) {
	case "ja":
		return "Markdownとしてコピー"
	case "zh-Hans":
		return "复制为 Markdown"
	case "zh-Hant":
		return "複製為 Markdown"
	default:
		return "Copy as Markdown"
	}
}

func (m Messages) Image() string {
	switch language(m.locale) {
	case "ja":
		return "画像"
	case "zh-Hans":
		return "图像"
	case "zh-Hant":
		return "影像"
	default:
		return "Image"
	}
}

func language(locale string) string {
	locale = strings.ReplaceAll(locale, "_", "-")
	switch {
	case strings.HasPrefix(locale, "zh-Hant"), strings.HasPrefix(locale, "zh-TW"), strings.HasPrefix(locale, "zh-HK"):
		return "zh-Hant"
	case strings.HasPrefix(locale, "zh"):
		return "zh-Hans"
	case strings.HasPrefix(locale, "ja"):
		return "ja"
	default:
		return "en"
	}
}
