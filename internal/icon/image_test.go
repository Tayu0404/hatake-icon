package icon

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"golang.org/x/image/bmp"
)

func TestDecodeImageFormats(t *testing.T) {
	src := image.NewPaletted(image.Rect(0, 0, 32, 32), color.Palette{color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}})
	for y := 0; y < 32; y++ {
		for x := 16; x < 32; x++ {
			src.SetColorIndex(x, y, 1)
		}
	}
	encoders := map[string]func(*bytes.Buffer) error{
		"png":  func(b *bytes.Buffer) error { return png.Encode(b, src) },
		"jpeg": func(b *bytes.Buffer) error { return jpeg.Encode(b, src, &jpeg.Options{Quality: 100}) },
		"gif":  func(b *bytes.Buffer) error { return gif.Encode(b, src, nil) },
		"bmp":  func(b *bytes.Buffer) error { return bmp.Encode(b, src) },
	}
	for name, enc := range encoders {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := enc(&buf); err != nil {
				t.Fatal(err)
			}
			img, err := DecodeImage(&buf)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
				t.Fatalf("大きさ = %v", img.Bounds())
			}
			r, _, b, _ := img.At(2, 2).RGBA()
			r2, _, b2, _ := img.At(29, 29).RGBA()
			if r < 0xf000 || b > 0x1000 || r2 > 0x1000 || b2 < 0xf000 {
				t.Errorf("色が違います: 左 %v、右 %v", img.At(2, 2), img.At(29, 29))
			}
		})
	}
}

func TestDecodeImageWebP(t *testing.T) {
	b, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==") // 1×1
	if err != nil {
		t.Fatal(err)
	}
	img, err := DecodeImage(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 1 || img.Bounds().Dy() != 1 {
		t.Errorf("大きさ = %v", img.Bounds())
	}
}

func TestDecodeImageRejects(t *testing.T) {
	if _, err := DecodeImage(strings.NewReader("これは画像ではない")); err == nil {
		t.Error("画像でないものが読めてしまいました")
	}
	// ヘッダだけで巨大と分かる BMP は、展開する前に断る
	h := make([]byte, 54)
	copy(h, "BM")
	binary.LittleEndian.PutUint32(h[10:], 54)
	binary.LittleEndian.PutUint32(h[14:], 40)
	binary.LittleEndian.PutUint32(h[18:], 100000)
	binary.LittleEndian.PutUint32(h[22:], 100000)
	binary.LittleEndian.PutUint16(h[26:], 1)
	binary.LittleEndian.PutUint16(h[28:], 24)
	if _, err := DecodeImage(bytes.NewReader(h)); !errors.Is(err, ErrImageTooLarge) {
		t.Errorf("err = %v", err)
	}
}
