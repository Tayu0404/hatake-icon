package icon

import (
	"image"
	"image/color"
	"image/png"
	"io"
	"sort"
)

// ValidScales は PNG 書き出しで選べる倍率。
var ValidScales = []int{1, 2, 4, 8, 16}

// Image は倍率 scale（最近傍）で拡大した画像を返す。透過部分はアルファ 0。
func (ic *Icon) Image(scale int) *image.NRGBA {
	if scale < 1 {
		scale = 1
	}
	img := image.NewNRGBA(image.Rect(0, 0, Size*scale, Size*scale))
	for y := 0; y < Size*scale; y++ {
		for x := 0; x < Size*scale; x++ {
			v := ic.Pixels[y/scale][x/scale]
			if v < 0 {
				continue
			}
			c := ic.Palette[v]
			img.SetNRGBA(x, y, color.NRGBA{c.R, c.G, c.B, 0xff})
		}
	}
	return img
}

// WritePNG は PNG を書き出す。
func (ic *Icon) WritePNG(w io.Writer, scale int) error {
	return png.Encode(w, ic.Image(scale))
}

// ResizeMode は 32×32 以外の画像の扱い方。
type ResizeMode int

const (
	ResizeNearest ResizeMode = iota // 32×32 に縮小（最近傍）
	ResizeCrop                      // 中央を 32×32 で切り抜く（足りない部分は透過）
)

// QuantizeMode は減色方法。
type QuantizeMode int

const (
	QuantizeMatch   QuantizeMode = iota // 今のパレットに合わせる
	QuantizeRebuild                     // 番号 0〜6 を画像から作り直す
)

// ImportOptions は PNG 取り込みの設定。
type ImportOptions struct {
	Resize   ResizeMode
	Quantize QuantizeMode
}

// AlphaThreshold 未満のアルファは透過として扱う。
const AlphaThreshold = 128

// To32 は任意の画像を 32×32 の NRGBA にする。
func To32(src image.Image, mode ResizeMode) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, Size, Size))
	at := func(x, y int) color.NRGBA {
		return color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
	}
	for y := 0; y < Size; y++ {
		for x := 0; x < Size; x++ {
			var sx, sy int
			switch {
			case w == Size && h == Size:
				sx, sy = x, y
			case mode == ResizeCrop:
				sx, sy = x+(w-Size)/2, y+(h-Size)/2
				if sx < 0 || sy < 0 || sx >= w || sy >= h {
					continue
				}
			default:
				// 画素中心で最近傍
				sx = (2*x + 1) * w / (2 * Size)
				sy = (2*y + 1) * h / (2 * Size)
			}
			dst.SetNRGBA(x, y, at(sx, sy))
		}
	}
	return dst
}

// FromImage は画像をアイコンに変換する。base はパレットの元になる（nil なら New() のパレット）。
func FromImage(src image.Image, base *Icon, opt ImportOptions) *Icon {
	img := To32(src, opt.Resize)
	ic := &Icon{}
	if base != nil {
		ic.Palette = base.Palette
	} else {
		ic.Palette = New().Palette
	}
	if opt.Quantize == QuantizeRebuild {
		var cols []color.RGBA
		for y := 0; y < Size; y++ {
			for x := 0; x < Size; x++ {
				c := img.NRGBAAt(x, y)
				if c.A >= AlphaThreshold {
					cols = append(cols, color.RGBA{c.R, c.G, c.B, 0xff})
				}
			}
		}
		pal := MedianCut(cols, CommonFrom)
		for i := 0; i < CommonFrom; i++ {
			if i < len(pal) {
				ic.Palette[i] = pal[i]
			} else {
				ic.Palette[i] = color.RGBA{0, 0, 0, 0xff}
			}
		}
		ic.ResetCommon()
	}
	for y := 0; y < Size; y++ {
		for x := 0; x < Size; x++ {
			c := img.NRGBAAt(x, y)
			if c.A < AlphaThreshold {
				ic.Pixels[y][x] = Transparent
				continue
			}
			ic.Pixels[y][x] = int8(Nearest(ic.Palette, color.RGBA{c.R, c.G, c.B, 0xff}))
		}
	}
	return ic
}

// ReadPNG は PNG を読み込んでアイコンに変換する。
func ReadPNG(r io.Reader, base *Icon, opt ImportOptions) (*Icon, error) {
	img, err := png.Decode(r)
	if err != nil {
		return nil, err
	}
	return FromImage(img, base, opt), nil
}

// Nearest は RGB 距離で一番近いパレット番号を返す（同距離なら小さい番号）。
func Nearest(pal [NColors]color.RGBA, c color.RGBA) int {
	best, bestD := 0, -1
	for i, p := range pal {
		dr, dg, db := int(p.R)-int(c.R), int(p.G)-int(c.G), int(p.B)-int(c.B)
		d := dr*dr + dg*dg + db*db
		if bestD < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// MedianCut は色の集合を最大 n 色に減らす。色の種類が n 以下ならそのまま返す。
// 結果は明るさ順（暗い順）に並べる。
func MedianCut(cols []color.RGBA, n int) []color.RGBA {
	if len(cols) == 0 || n <= 0 {
		return nil
	}
	uniq := map[color.RGBA]bool{}
	for _, c := range cols {
		uniq[c] = true
	}
	var out []color.RGBA
	if len(uniq) <= n {
		for c := range uniq {
			out = append(out, c)
		}
	} else {
		boxes := [][]color.RGBA{append([]color.RGBA(nil), cols...)}
		for len(boxes) < n {
			// 一番レンジが広い箱を、その軸の中央値で割る
			bi, axis, rng := -1, 0, -1
			for i, bx := range boxes {
				if len(bx) < 2 {
					continue
				}
				a, r := widestAxis(bx)
				if r > rng {
					bi, axis, rng = i, a, r
				}
			}
			if bi < 0 || rng == 0 {
				break
			}
			bx := boxes[bi]
			sort.Slice(bx, func(i, j int) bool { return channel(bx[i], axis) < channel(bx[j], axis) })
			mid := len(bx) / 2
			// 同じ値が中央をまたがないようにずらす
			for mid < len(bx) && mid > 0 && channel(bx[mid], axis) == channel(bx[mid-1], axis) {
				mid++
			}
			if mid >= len(bx) {
				mid = len(bx) / 2
				for mid > 0 && channel(bx[mid], axis) == channel(bx[mid-1], axis) {
					mid--
				}
			}
			if mid == 0 {
				break
			}
			boxes[bi] = bx[:mid]
			boxes = append(boxes, bx[mid:])
		}
		for _, bx := range boxes {
			out = append(out, average(bx))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := luma(out[i]), luma(out[j])
		if li != lj {
			return li < lj
		}
		return HexColor(out[i]) < HexColor(out[j])
	})
	return out
}

func channel(c color.RGBA, axis int) uint8 {
	switch axis {
	case 0:
		return c.R
	case 1:
		return c.G
	}
	return c.B
}

func widestAxis(cols []color.RGBA) (axis, rng int) {
	for a := 0; a < 3; a++ {
		lo, hi := 255, 0
		for _, c := range cols {
			v := int(channel(c, a))
			if v < lo {
				lo = v
			}
			if v > hi {
				hi = v
			}
		}
		if hi-lo > rng {
			axis, rng = a, hi-lo
		}
	}
	return
}

func average(cols []color.RGBA) color.RGBA {
	var r, g, b int
	for _, c := range cols {
		r += int(c.R)
		g += int(c.G)
		b += int(c.B)
	}
	n := len(cols)
	return color.RGBA{uint8((r + n/2) / n), uint8((g + n/2) / n), uint8((b + n/2) / n), 0xff}
}

func luma(c color.RGBA) int {
	return 299*int(c.R) + 587*int(c.G) + 114*int(c.B)
}
