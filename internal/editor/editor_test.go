package editor

import (
	"image/color"
	"testing"

	"hatake-icon-editor/internal/icon"
)

func TestFloodFill(t *testing.T) {
	ic := icon.New()
	// 縦線で左右に仕切る（x=10）
	for y := 0; y < icon.Size; y++ {
		ic.Pixels[y][10] = 3
	}
	FloodFill(ic, 0, 0, 5)
	for y := 0; y < icon.Size; y++ {
		for x := 0; x < icon.Size; x++ {
			want := icon.Transparent
			switch {
			case x < 10:
				want = 5
			case x == 10:
				want = 3
			}
			if ic.Pixels[y][x] != want {
				t.Fatalf("(%d,%d) = %d, want %d", x, y, ic.Pixels[y][x], want)
			}
		}
	}
	// 斜めではつながらない
	ic2 := icon.New()
	ic2.Pixels[0][0] = 1
	ic2.Pixels[1][1] = 1
	FloodFill(ic2, 0, 0, 2)
	if ic2.Pixels[1][1] != 1 {
		t.Error("斜めに広がっています")
	}
	// 透過で塗る（消す）
	FloodFill(ic, 0, 0, icon.Transparent)
	if ic.Pixels[5][5] != icon.Transparent || ic.Pixels[5][10] != 3 {
		t.Error("透過での塗りつぶしが違います")
	}
}

func TestPenStrokeIsOneUndoStep(t *testing.T) {
	e := New()
	e.Color = 4
	e.Press(0, 0, false)
	e.Drag(10, 5) // 補間で取りこぼしがないこと
	e.Drag(10, 20)
	e.EndStroke()
	count := 0
	for y := 0; y < icon.Size; y++ {
		for x := 0; x < icon.Size; x++ {
			if e.Icon.Pixels[y][x] == 4 {
				count++
			}
		}
	}
	if count != 11+15 { // (0,0)-(10,5) は 11 点、(10,5)-(10,20) は 16 点（始点重複）
		t.Errorf("塗った点 = %d", count)
	}
	if !e.Dirty() {
		t.Error("Dirty になっていません")
	}
	if !e.Undo() {
		t.Fatal("Undo できません")
	}
	if e.Icon != *icon.New() {
		t.Error("1 回の Undo でドラッグ全体が戻っていません")
	}
	if e.Dirty() {
		t.Error("保存時の状態に戻ったのに Dirty です")
	}
	if !e.Redo() || e.Icon.Pixels[20][10] != 4 {
		t.Error("Redo が違います")
	}
}

func TestUndoRedoHistory(t *testing.T) {
	e := New()
	var states []icon.Icon
	for i := 0; i < 60; i++ {
		states = append(states, e.Icon)
		e.Color = i % 16
		e.Press(i%32, i/32, false)
		e.EndStroke()
	}
	for i := 59; i >= 0; i-- {
		if !e.Undo() {
			t.Fatalf("%d 段目で Undo できません", 60-i)
		}
		if e.Icon != states[i] {
			t.Fatalf("Undo 後の状態が違います (%d)", i)
		}
	}
	if e.Undo() {
		t.Error("履歴より多く Undo できました")
	}
	for i := 0; i < 30; i++ {
		e.Redo()
	}
	// 新しい編集で Redo 履歴は消える
	e.Press(31, 31, false)
	e.EndStroke()
	if e.CanRedo() {
		t.Error("Redo 履歴が残っています")
	}
}

func TestHistoryLimit(t *testing.T) {
	e := New()
	for i := 0; i < HistoryLimit+20; i++ {
		e.Color = i%2 + 1
		e.Press(0, 0, false)
		e.EndStroke()
	}
	n := 0
	for e.Undo() {
		n++
	}
	if n != HistoryLimit {
		t.Errorf("Undo 段数 = %d", n)
	}
}

func TestNoOpNotRecorded(t *testing.T) {
	e := New()
	e.Tool = Eraser
	e.Press(0, 0, false) // もともと透過
	e.EndStroke()
	if e.CanUndo() {
		t.Error("変化のない操作が履歴に積まれました")
	}
}

func TestRightClickErases(t *testing.T) {
	e := New()
	e.Color = 2
	e.Press(5, 5, false)
	e.EndStroke()
	e.Press(5, 5, true)
	e.EndStroke()
	if e.Icon.Pixels[5][5] != icon.Transparent {
		t.Error("右クリックで消えていません")
	}
	if e.Tool != Pen {
		t.Error("ツールが変わっています")
	}
}

func TestEyedropper(t *testing.T) {
	e := New()
	e.Icon.Pixels[1][2] = 9
	e.Tool = Eyedropper
	e.Press(2, 1, false)
	if e.Color != 9 || e.Tool != Eyedropper {
		t.Errorf("color=%d tool=%v", e.Color, e.Tool)
	}
	e.Press(0, 0, false)
	if e.Tool != Eraser {
		t.Error("透過で消しゴムに切り替わりません")
	}
}

func TestFillTool(t *testing.T) {
	e := New()
	e.Tool = Fill
	e.Color = 6
	e.Press(3, 3, false)
	if e.Icon.Pixels[31][31] != 6 {
		t.Error("塗りつぶされていません")
	}
	e.Undo()
	if e.Icon.Pixels[31][31] != icon.Transparent {
		t.Error("Undo が違います")
	}
}

func TestPaletteEditAndReset(t *testing.T) {
	e := New()
	e.SetPaletteColor(8, color.RGBA{1, 2, 3, 0})
	if e.Icon.Palette[8] != (color.RGBA{1, 2, 3, 255}) {
		t.Errorf("palette = %v", e.Icon.Palette[8])
	}
	if got := e.Icon.CommonChanged(); len(got) != 1 || got[0] != 8 {
		t.Errorf("CommonChanged = %v", got)
	}
	e.ResetCommon()
	if len(e.Icon.CommonChanged()) != 0 {
		t.Error("共通色に戻っていません")
	}
	e.Undo()
	e.Undo()
	if e.Dirty() {
		t.Error("Undo で元に戻っていません")
	}
}

func TestLine(t *testing.T) {
	var pts [][2]int
	Line(0, 0, 3, -2, func(x, y int) { pts = append(pts, [2]int{x, y}) })
	if len(pts) != 4 || pts[0] != [2]int{0, 0} || pts[3] != [2]int{3, -2} {
		t.Errorf("%v", pts)
	}
}
