package ui

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/png"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/miora_icon.png
var mioraIconPNG []byte

var (
	brandAssetsOnce    sync.Once
	brandIconBmp       *ui.Bitmap
	brandWatermarkLite *ui.Bitmap
	brandWatermarkDark *ui.Bitmap
)

func initBrandAssets() {
	brandAssetsOnce.Do(func() {
		bmp, err := ui.DecodeBitmap(mioraIconPNG)
		if err != nil {
			panic(err)
		}
		brandIconBmp = bmp

		src, err := png.Decode(bytes.NewReader(mioraIconPNG))
		if err != nil {
			panic(err)
		}
		brandWatermarkLite = ui.NewBitmap(tintLineArtWatermark(src, color.NRGBA{R: 44, G: 44, B: 49, A: 22}))
		brandWatermarkDark = ui.NewBitmap(tintLineArtWatermark(src, color.NRGBA{R: 236, G: 238, B: 242, A: 24}))
	})
}

func brandIconBitmap() *ui.Bitmap {
	initBrandAssets()
	return brandIconBmp
}

func brandWatermarkBitmap(dark bool) *ui.Bitmap {
	initBrandAssets()
	if dark {
		return brandWatermarkDark
	}
	return brandWatermarkLite
}

// tintLineArtWatermark 将白底黑线稿转换为透明底单色水印，适配浅色与深色画布。
func tintLineArtWatermark(src image.Image, tint color.NRGBA) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := src.At(x, y).RGBA()
			luma := (299*r + 587*g + 114*bl) / 1000
			ink := 65535 - luma
			alpha := uint8((ink * uint32(tint.A)) / 65535)
			if alpha == 0 {
				continue
			}
			dst.SetNRGBA(x-b.Min.X, y-b.Min.Y, color.NRGBA{R: tint.R, G: tint.G, B: tint.B, A: alpha})
		}
	}
	return dst
}
