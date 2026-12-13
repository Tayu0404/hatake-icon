package icon

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func hasDuplicateColors(ic *Icon) bool {
	seen := map[color.RGBA]bool{}
	for _, c := range ic.Palette {
		if seen[c] {
			return true
		}
		seen[c] = true
	}
	return false
}

// PNG を書き出して取り込み直すと元と一致する（全倍率）
func TestPNGRoundTrip(t *testing.T) {
	for _, name := range []string{"tomato", "white_cat", "carrot_legacy", "fox_a", "fox_b", "fox_c"} {
		ic, _, err := Decode(readSample(t, name))
		if err != nil {
			t.Fatal(err)
		}
		dup := hasDuplicateColors(ic)
		for _, scale := range ValidScales {
			var buf bytes.Buffer
			if err := ic.WritePNG(&buf, scale); err != nil {
				t.Fatal(err)
			}
			got, err := ReadPNG(&buf, ic, ImportOptions{Resize: ResizeNearest, Quantize: QuantizeMatch})
			if err != nil {
				t.Fatal(err)
			}
			if dup {
				// パレットに同じ色があると番号は決まらないので、見た目で比べる
				if !bytes.Equal(got.Image(1).Pix, ic.Image(1).Pix) {
					t.Errorf("%s ×%d: 往復で見た目が一致しません", name, scale)
				}
				continue
			}
			if *got != *ic {
				t.Errorf("%s ×%d: 往復で一致しません", name, scale)
			}
		}
	}
}

func TestPNGExportTransparentAlphaZero(t *testing.T) {
	ic := New()
	ic.Pixels[3][4] = 8
	img := ic.Image(4)
	if img.Bounds().Dx() != 128 {
		t.Fatalf("size = %v", img.Bounds())
	}
	if a := img.NRGBAAt(0, 0).A; a != 0 {
		t.Errorf("透過のアルファ = %d", a)
	}
	if c := img.NRGBAAt(4*4+3, 3*4+3); c != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("色 = %v", c)
	}
}

func TestImportAlphaThresholdAndCrop(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	// 中央 (32,32)〜 を白、(16,16) を半透明白
	src.SetNRGBA(32, 32, color.NRGBA{255, 255, 255, 200})
	src.SetNRGBA(16, 16, color.NRGBA{255, 255, 255, 100})
	ic := FromImage(src, nil, ImportOptions{Resize: ResizeCrop})
	if ic.Pixels[16][16] != 8 {
		t.Errorf("切り抜き後の (16,16) = %d", ic.Pixels[16][16])
	}
	if ic.Pixels[0][0] != Transparent {
		t.Errorf("アルファ 100 が透過になっていません: %d", ic.Pixels[0][0])
	}
	// 縮小：64→32 は偶数座標の画素中心 (2x+1) を拾う
	src2 := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	src2.SetNRGBA(11, 21, color.NRGBA{0x1b, 0x1b, 0x1b, 255})
	ic2 := FromImage(src2, nil, ImportOptions{Resize: ResizeNearest})
	if ic2.Pixels[10][5] != 7 {
		t.Errorf("縮小後の (5,10) = %d", ic2.Pixels[10][5])
	}
}

func TestImportRebuildPalette(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	cols := []color.NRGBA{{200, 10, 10, 255}, {10, 200, 10, 255}, {10, 10, 200, 255}}
	for y := 0; y < 32; y++ {
		for x := 0; x < 30; x++ {
			src.SetNRGBA(x, y, cols[x/10])
		}
	}
	ic := FromImage(src, New(), ImportOptions{Quantize: QuantizeRebuild})
	if len(ic.CommonChanged()) != 0 {
		t.Errorf("7〜15 が変わっています: %v", ic.CommonChanged())
	}
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			v := ic.Pixels[y][x]
			if x >= 30 {
				if v != Transparent {
					t.Fatalf("(%d,%d) が透過ではありません", x, y)
				}
				continue
			}
			c := ic.Palette[v]
			want := cols[x/10]
			if c.R != want.R || c.G != want.G || c.B != want.B {
				t.Fatalf("(%d,%d) = %v, want %v", x, y, c, want)
			}
		}
	}
}

func TestMedianCutReduces(t *testing.T) {
	var cols []color.RGBA
	for i := 0; i < 256; i++ {
		cols = append(cols, color.RGBA{uint8(i), uint8(255 - i), uint8(i * 7), 255})
	}
	out := MedianCut(cols, 7)
	if len(out) != 7 {
		t.Errorf("len = %d", len(out))
	}
}
