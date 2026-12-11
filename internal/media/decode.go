package media

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"strings"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"

	"github.com/egoist/mygo/ui"
)

const (
	defaultMaxSide = 2048
	maxImagePixels = 64 << 20
)

// Decode decodes raster (PNG, JPEG, GIF, WebP, BMP) or SVG image bytes into a mygo ui.ImageSource.
// On failure it always returns an untyped nil ui.ImageSource to avoid typed-nil interface pitfalls.
func Decode(data []byte, contentType, hintExt string, maxSide int) (ui.ImageSource, int64, error) {
	if len(data) == 0 {
		return nil, 0, errors.New("empty image data")
	}
	if maxSide <= 0 {
		maxSide = defaultMaxSide
	}

	if looksLikeSVG(data, contentType, hintExt) {
		svg, err := ui.ParseSVG(data)
		if err != nil {
			return nil, 0, err
		}
		return svg, int64(len(data)), nil
	}

	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		if int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
			return nil, 0, fmt.Errorf("image dimensions %dx%d exceed limit", cfg.Width, cfg.Height)
		}
	}

	bmp, err := ui.DecodeBitmapScaled(data, maxSide)
	if err != nil {
		// Fall back to SVG parsing for extensionless/untyped SVGs whose header did not match early.
		if svg, serr := ui.ParseSVG(data); serr == nil {
			return svg, int64(len(data)), nil
		}
		return nil, 0, err
	}
	w, h := bmp.Size()
	return bmp, int64(w) * int64(h) * 4, nil
}

// DecodeDataURI decodes a data:image/... URI (base64 or percent-encoded).
func DecodeDataURI(raw string, maxSide int) (ui.ImageSource, int64, error) {
	comma := strings.IndexByte(raw, ',')
	if comma < 0 {
		return nil, 0, errors.New("invalid data URI: missing comma")
	}
	header := raw[len("data:"):comma]
	payload := raw[comma+1:]

	isBase64 := false
	mediaType := ""
	for i, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		if i == 0 {
			mediaType = strings.ToLower(part)
			continue
		}
		if strings.EqualFold(part, "base64") {
			isBase64 = true
		}
	}
	if !strings.HasPrefix(mediaType, "image/") {
		return nil, 0, fmt.Errorf("unsupported data URI media type %q", mediaType)
	}

	var data []byte
	if isBase64 {
		cleaned := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
				return -1
			}
			return r
		}, payload)
		var err error
		data, err = base64.StdEncoding.DecodeString(cleaned)
		if err != nil {
			data, err = base64.RawStdEncoding.DecodeString(cleaned)
			if err != nil {
				return nil, 0, err
			}
		}
	} else {
		unescaped, err := url.PathUnescape(payload)
		if err != nil {
			return nil, 0, err
		}
		data = []byte(unescaped)
	}
	return Decode(data, mediaType, "", maxSide)
}

func looksLikeSVG(data []byte, contentType, hintExt string) bool {
	if strings.Contains(strings.ToLower(contentType), "image/svg") {
		return true
	}
	if strings.EqualFold(hintExt, ".svg") {
		return true
	}
	head := bytes.TrimSpace(data[:min(len(data), 1024)])
	if len(head) == 0 || head[0] != '<' {
		return false
	}
	lower := bytes.ToLower(head)
	return bytes.HasPrefix(lower, []byte("<svg")) ||
		(bytes.HasPrefix(lower, []byte("<?xml")) && bytes.Contains(lower, []byte("<svg")))
}
