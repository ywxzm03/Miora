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
	brandIconOnce          sync.Once
	brandIconBmp           *ui.Bitmap
	brandWatermarkLiteOnce sync.Once
	brandWatermarkLite     *ui.Bitmap
	brandWatermarkDarkOnce sync.Once
	brandWatermarkDark     *ui.Bitmap
)

func brandIconBitmap() *ui.Bitmap {
	brandIconOnce.Do(func() {
		bmp, err := ui.DecodeBitmap(mioraIconPNG)
		if err != nil {
			panic(err)
		}
		brandIconBmp = bmp
	})
	return brandIconBmp
}

func brandWatermarkBitmap(dark bool) *ui.Bitmap {
	if dark {
		brandWatermarkDarkOnce.Do(func() {
			brandWatermarkDark = decodeBrandWatermark(color.NRGBA{R: 250, G: 250, B: 250, A: 24})
		})
		return brandWatermarkDark
	}
	brandWatermarkLiteOnce.Do(func() {
		brandWatermarkLite = decodeBrandWatermark(color.NRGBA{R: 44, G: 44, B: 49, A: 26})
	})
	return brandWatermarkLite
}

func decodeBrandWatermark(tint color.NRGBA) *ui.Bitmap {
	src, err := png.Decode(bytes.NewReader(mioraIconPNG))
	if err != nil {
		panic(err)
	}
	return ui.NewBitmap(tintLineArtWatermark(src, tint))
}

// tintLineArtWatermark 将白底线稿转为透明底单色水印，适配浅色与深色画布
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
