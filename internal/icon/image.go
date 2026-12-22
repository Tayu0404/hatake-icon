package icon

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// ImageExtensions は取り込める画像の拡張子（小文字）。
var ImageExtensions = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp"}

const (
	maxImageBytes  = 64 << 20
	maxImagePixels = 100_000_000
)

// ErrImageTooLarge は、読み込むとメモリを使いすぎる画像に返す。
var ErrImageTooLarge = errors.New("画像が大きすぎます")

// DecodeImage は PNG / JPEG / GIF / WebP / BMP を読み込む。
// 形式は拡張子ではなく中身で判定する。アニメーション GIF は最初のコマを使う。
func DecodeImage(r io.Reader) (image.Image, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxImageBytes {
		return nil, ErrImageTooLarge
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, imageError(err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, errors.New("画像の大きさが正しくありません")
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, fmt.Errorf("%w（%d×%d）", ErrImageTooLarge, cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, imageError(err)
	}
	return img, nil
}

func imageError(err error) error {
	if errors.Is(err, image.ErrFormat) {
		return errors.New("対応していない画像形式です（PNG / JPEG / GIF / WebP / BMP に対応）")
	}
	return err
}
