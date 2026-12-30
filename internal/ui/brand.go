package ui

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/miora_icon.png
var mioraIconPNG []byte

var (
	brandAssetsOnce sync.Once
	brandIconBmp    *ui.Bitmap
)

func brandIconBitmap() *ui.Bitmap {
	brandAssetsOnce.Do(func() {
		bmp, err := ui.DecodeBitmap(mioraIconPNG)
		if err != nil {
			panic(err)
		}
		brandIconBmp = bmp
	})
	return brandIconBmp
}
