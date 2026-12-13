// Package icon は hatake-icon 形式（32×32・16 色）の読み書きを行う。
// 保存データの 180 度回転はこのパッケージの中だけで扱い、
// Icon 型は常に画面上の向きでピクセルを持つ。
package icon

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"strings"
)

const (
	Prefix  = "hatake-icon:"
	Size    = 32
	NColors = 16

	Version = 1

	offPalette  = 3
	offMask     = 51
	offPixels   = 179
	offChecksum = 691
	EncodedLen  = 695
	legacyLen   = 698

	Transparent int8 = -1
)

// CommonPalette はゲームが出力したサンプルで共通だった番号 7〜15 の色。
// 添字は番号そのもの（0〜6 は未使用）。
var CommonPalette = [NColors]color.RGBA{
	7:  {0x1b, 0x1b, 0x1b, 0xff},
	8:  {0xff, 0xff, 0xff, 0xff},
	9:  {0x9a, 0x9a, 0x9a, 0xff},
	10: {0xe8, 0x35, 0x2f, 0xff},
	11: {0xf5, 0x8a, 0x2a, 0xff},
	12: {0xff, 0xd3, 0x4a, 0xff},
	13: {0x5c, 0xb8, 0x48, 0xff},
	14: {0x2f, 0x7d, 0x3a, 0xff},
	15: {0x7c, 0xc8, 0xf0, 0xff},
}

// CommonFrom は共通色が決まっている最初の番号。
const CommonFrom = 7

// Icon は 1 枚のアイコン。
type Icon struct {
	Palette [NColors]color.RGBA // A は常に 255
	Pixels  [Size][Size]int8    // [y][x]、-1 = 透過、0〜15 = パレット番号（画面上の向き）
}

// DecodeInfo は読み込み時に分かった付随情報。
type DecodeInfo struct {
	ChecksumOK bool // チェックサムが一致したか
	Legacy     bool // 698 バイトの旧形式だったか
}

var (
	ErrBase64     = errors.New("Base64 として読めません")
	ErrLength     = errors.New("データの長さが正しくありません")
	ErrVersion    = errors.New("対応していないバージョンです")
	ErrDimensions = errors.New("幅・高さが 32 ではありません")
)

// New は全面透過、パレットは 0〜6 を灰色系・7〜15 を共通色にした新規アイコンを返す。
func New() *Icon {
	ic := &Icon{}
	defaults := [CommonFrom]color.RGBA{
		{0x00, 0x00, 0x00, 0xff},
		{0x40, 0x40, 0x40, 0xff},
		{0x80, 0x80, 0x80, 0xff},
		{0xc0, 0xc0, 0xc0, 0xff},
		{0x8b, 0x5a, 0x2b, 0xff},
		{0xd2, 0xa6, 0x79, 0xff},
		{0xff, 0xe4, 0xc4, 0xff},
	}
	copy(ic.Palette[:CommonFrom], defaults[:])
	copy(ic.Palette[CommonFrom:], CommonPalette[CommonFrom:])
	for y := range ic.Pixels {
		for x := range ic.Pixels[y] {
			ic.Pixels[y][x] = Transparent
		}
	}
	return ic
}

// Clone はディープコピーを返す（配列だけなので値コピーで足りる）。
func (ic *Icon) Clone() *Icon {
	c := *ic
	return &c
}

// FNV1a32 は FNV-1a 32bit ハッシュ。
func FNV1a32(data []byte) uint32 {
	h := uint32(0x811C9DC5)
	for _, c := range data {
		h = (h ^ uint32(c)) * 0x01000193
	}
	return h
}

// Decode は hatake-icon 文字列を読み込む。
// チェックサム不一致はエラーにせず info.ChecksumOK=false で返す。
func Decode(s string) (*Icon, DecodeInfo, error) {
	var info DecodeInfo
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, Prefix)
	// 途中の改行・空白も無視する
	s = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n':
			return -1
		}
		return r
	}, s)
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, info, fmt.Errorf("%w: %v", ErrBase64, err)
	}
	if len(b) == legacyLen && b[179] == 0 && b[180] == 0 && b[181] == 0 {
		b = append(b[:179:179], b[182:]...)
		info.Legacy = true
	}
	if len(b) != EncodedLen {
		return nil, info, fmt.Errorf("%w（%d バイト）", ErrLength, len(b))
	}
	if b[0] != Version {
		return nil, info, fmt.Errorf("%w（%d）", ErrVersion, b[0])
	}
	if b[1] != Size || b[2] != Size {
		return nil, info, fmt.Errorf("%w（%d×%d）", ErrDimensions, b[1], b[2])
	}
	info.ChecksumOK = FNV1a32(b[:offChecksum]) == binary.LittleEndian.Uint32(b[offChecksum:])

	ic := &Icon{}
	for i := 0; i < NColors; i++ {
		p := b[offPalette+i*3:]
		ic.Palette[i] = color.RGBA{p[0], p[1], p[2], 0xff}
	}
	for sy := 0; sy < Size; sy++ {
		for sx := 0; sx < Size; sx++ {
			on := b[offMask+sy*4+sx/8]>>(sx%8)&1 == 1
			v := b[offPixels+sy*16+sx/2]
			if sx%2 == 0 {
				v &= 0x0f
			} else {
				v >>= 4
			}
			x, y := Size-1-sx, Size-1-sy
			if on {
				ic.Pixels[y][x] = int8(v)
			} else {
				ic.Pixels[y][x] = Transparent
			}
		}
	}
	return ic, info, nil
}

// Bytes は 695 バイトのバイナリを返す。
func (ic *Icon) Bytes() []byte {
	b := make([]byte, EncodedLen)
	b[0], b[1], b[2] = Version, Size, Size
	for i, c := range ic.Palette {
		b[offPalette+i*3] = c.R
		b[offPalette+i*3+1] = c.G
		b[offPalette+i*3+2] = c.B
	}
	for y := 0; y < Size; y++ {
		for x := 0; x < Size; x++ {
			v := ic.Pixels[y][x]
			if v < 0 || v >= NColors {
				continue // 透過：マスク 0、ピクセル値 0
			}
			sx, sy := Size-1-x, Size-1-y
			b[offMask+sy*4+sx/8] |= 1 << (sx % 8)
			if sx%2 == 0 {
				b[offPixels+sy*16+sx/2] |= byte(v)
			} else {
				b[offPixels+sy*16+sx/2] |= byte(v) << 4
			}
		}
	}
	binary.LittleEndian.PutUint32(b[offChecksum:], FNV1a32(b[:offChecksum]))
	return b
}

// Encode は hatake-icon 文字列を返す。
func (ic *Icon) Encode() string {
	return Prefix + base64.StdEncoding.EncodeToString(ic.Bytes())
}

// CommonChanged は番号 7〜15 のうち共通色と違うものの番号を返す。
func (ic *Icon) CommonChanged() []int {
	var out []int
	for i := CommonFrom; i < NColors; i++ {
		if ic.Palette[i] != CommonPalette[i] {
			out = append(out, i)
		}
	}
	return out
}

// ResetCommon は番号 7〜15 を共通色に戻す。
func (ic *Icon) ResetCommon() {
	copy(ic.Palette[CommonFrom:], CommonPalette[CommonFrom:])
}

// HexColor は #rrggbb 形式。
func HexColor(c color.RGBA) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// ParseHexColor は #rrggbb / rrggbb / #rgb を受け付ける。
func ParseHexColor(s string) (color.RGBA, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return color.RGBA{}, fmt.Errorf("色の形式が正しくありません: %q", s)
	}
	var r, g, bb uint8
	if _, err := fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &bb); err != nil {
		return color.RGBA{}, fmt.Errorf("色の形式が正しくありません: %q", s)
	}
	return color.RGBA{r, g, bb, 0xff}, nil
}
