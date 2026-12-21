package icon

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const testdata = "../../testdata"

type golden struct {
	ChecksumOK bool     `json:"checksum_ok"`
	Palette    []string `json:"palette"`
	Pixels     []string `json:"pixels"`
}

func readSample(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(testdata, name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func samples(t *testing.T) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(testdata, "*.txt"))
	if err != nil || len(m) == 0 {
		t.Fatalf("testdata が見つかりません: %v", err)
	}
	var names []string
	for _, p := range m {
		names = append(names, strings.TrimSuffix(filepath.Base(p), ".txt"))
	}
	return names
}

// 1. すべての *.txt が golden.json と一致する
func TestDecodeGolden(t *testing.T) {
	for _, name := range samples(t) {
		t.Run(name, func(t *testing.T) {
			ic, info, err := Decode(readSample(t, name))
			if err != nil {
				t.Fatal(err)
			}
			jb, err := os.ReadFile(filepath.Join(testdata, name+".golden.json"))
			if err != nil {
				t.Fatal(err)
			}
			var g golden
			if err := json.Unmarshal(jb, &g); err != nil {
				t.Fatal(err)
			}
			if info.ChecksumOK != g.ChecksumOK {
				t.Errorf("checksum_ok = %v, want %v", info.ChecksumOK, g.ChecksumOK)
			}
			for i, want := range g.Palette {
				if got := HexColor(ic.Palette[i]); got != want {
					t.Errorf("palette[%d] = %s, want %s", i, got, want)
				}
			}
			if len(g.Pixels) != Size {
				t.Fatalf("golden pixels rows = %d", len(g.Pixels))
			}
			for y, row := range g.Pixels {
				for x, ch := range row {
					want := Transparent
					if ch != '.' {
						v, err := strconv.ParseInt(string(ch), 16, 8)
						if err != nil {
							t.Fatal(err)
						}
						want = int8(v)
					}
					if ic.Pixels[y][x] != want {
						t.Errorf("pixel (%d,%d) = %d, want %d", x, y, ic.Pixels[y][x], want)
					}
				}
			}
		})
	}
}

// 2. 正規サンプルは再エンコードで完全一致
func TestRoundTripExact(t *testing.T) {
	for _, name := range []string{"tomato", "white_cat", "fox_a", "fox_b", "fox_c"} {
		t.Run(name, func(t *testing.T) {
			src := strings.TrimSpace(readSample(t, name))
			ic, info, err := Decode(src)
			if err != nil {
				t.Fatal(err)
			}
			if !info.ChecksumOK || info.Legacy {
				t.Errorf("info = %+v", info)
			}
			if got := ic.Encode(); got != src {
				t.Errorf("再エンコードが一致しません\n got: %s\nwant: %s", got, src)
			}
		})
	}
}

// 3. 旧形式は 695 バイト・正しいチェックサムで書き出される
func TestLegacy(t *testing.T) {
	ic, info, err := Decode(readSample(t, "carrot_legacy"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.Legacy || !info.ChecksumOK {
		t.Errorf("info = %+v", info)
	}
	out := ic.Encode()
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(out, Prefix))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != EncodedLen {
		t.Fatalf("len = %d", len(b))
	}
	ic2, info2, err := Decode(out)
	if err != nil || !info2.ChecksumOK || info2.Legacy {
		t.Fatalf("再読み込み: %+v %v", info2, err)
	}
	if *ic2 != *ic {
		t.Error("再読み込みした内容が違います")
	}
}

// 4. チェックサムを壊しても警告付きで読める
func TestBrokenChecksum(t *testing.T) {
	src := readSample(t, "tomato")
	b, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(strings.TrimSpace(src), Prefix))
	b[692] ^= 0xff
	ic, info, err := Decode(Prefix + base64.StdEncoding.EncodeToString(b))
	if err != nil {
		t.Fatal(err)
	}
	if info.ChecksumOK {
		t.Error("ChecksumOK が true になっています")
	}
	orig, _, _ := Decode(src)
	if *ic != *orig {
		t.Error("内容が変わっています")
	}
	if ic.Encode() != strings.TrimSpace(src) {
		t.Error("書き出しでチェックサムが直っていません")
	}
}

// 5. FNV-1a 既知値
func TestFNV(t *testing.T) {
	if h := FNV1a32(nil); h != 0x811c9dc5 {
		t.Errorf("empty = %#x", h)
	}
	if h := FNV1a32([]byte("a")); h != 0xe40c292c {
		t.Errorf("a = %#x", h)
	}
}

func TestDecodeErrors(t *testing.T) {
	good, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(strings.TrimSpace(readSample(t, "tomato")), Prefix))
	mod := func(f func([]byte) []byte) string {
		b := append([]byte(nil), good...)
		return base64.StdEncoding.EncodeToString(f(b))
	}
	cases := map[string]string{
		"base64":  "hatake-icon:!!!",
		"length":  mod(func(b []byte) []byte { return b[:600] }),
		"version": mod(func(b []byte) []byte { b[0] = 2; return b }),
		"size":    mod(func(b []byte) []byte { b[1] = 16; return b }),
	}
	for name, s := range cases {
		if _, _, err := Decode(s); err == nil {
			t.Errorf("%s: エラーになりません", name)
		}
	}
}

func TestDecodeWhitespaceAndNoPrefix(t *testing.T) {
	src := strings.TrimSpace(readSample(t, "fox_a"))
	body := strings.TrimPrefix(src, Prefix)
	for _, s := range []string{"\n  " + src + " \r\n", body, body[:100] + "\n" + body[100:]} {
		ic, _, err := Decode(s)
		if err != nil {
			t.Fatal(err)
		}
		if ic.Encode() != src {
			t.Error("一致しません")
		}
	}
}

func TestTransparentWritesZero(t *testing.T) {
	ic := New()
	ic.Pixels[0][0] = 5
	b := ic.Bytes()
	for i := offPixels; i < offChecksum; i++ {
		// 画面 (0,0) → 保存 (0,31)：最後の行の最初のバイトの下位ニブル
		want := byte(0)
		if i == offPixels+31*16 {
			want = 0x05
		}
		if b[i] != want {
			t.Fatalf("byte %d = %#x, want %#x", i, b[i], want)
		}
	}
}

// 向きがゲームの表示と一致する（issue #1）。
// 左右の誤りは往復テストでは打ち消し合うので、左右非対称な絵の見た目で確かめる。
func TestOrientationMatchesGame(t *testing.T) {
	// count は色 v のピクセル数を、上半分の左右それぞれで数える
	count := func(name string, v int8) (left, right int) {
		ic, _, err := Decode(readSample(t, name))
		if err != nil {
			t.Fatal(err)
		}
		for y := 0; y < Size/2; y++ {
			for x := 0; x < Size; x++ {
				if ic.Pixels[y][x] != v {
					continue
				}
				if x < Size/2 {
					left++
				} else {
					right++
				}
			}
		}
		return left, right
	}
	if l, r := count("carrot_legacy", 4); r <= l {
		t.Errorf("ニンジンの葉が右上にありません: 左 %d、右 %d", l, r)
	}
	if l, r := count("tomato", 1); l <= r {
		t.Errorf("トマトのハイライトが左にありません: 左 %d、右 %d", l, r)
	}
}

func TestHexColor(t *testing.T) {
	c, err := ParseHexColor("#1B1b1b")
	if err != nil || HexColor(c) != "#1b1b1b" {
		t.Errorf("%v %v", c, err)
	}
	if _, err := ParseHexColor("xyz123"); err == nil {
		t.Error("不正な色が通りました")
	}
}
