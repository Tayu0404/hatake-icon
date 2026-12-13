package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"

	"hatake-icon-editor/internal/editor"
	"hatake-icon-editor/internal/icon"
)

func TestWindowBuildsAndEdits(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	ui := newApp(a, "../../testdata/tomato.txt")
	ui.win.Resize(fyne.NewSize(1100, 720))
	ui.win.Show()

	if ui.ed.Dirty() || ui.fileName != "tomato.txt" {
		t.Fatalf("読み込み状態が違います: dirty=%v name=%q", ui.ed.Dirty(), ui.fileName)
	}
	if !strings.Contains(ui.win.Title(), "tomato.txt") {
		t.Errorf("title = %q", ui.win.Title())
	}

	// キャンバスでドラッグ（左上マスから右へ）
	sz := ui.cnv.Size()
	cell, ox, oy := layout(sz.Width, sz.Height)
	at := func(x, y int) fyne.Position {
		return fyne.NewPos(ox+cell*(float32(x)+0.5), oy+cell*(float32(y)+0.5))
	}
	ui.selectColor(7)
	ui.cnv.MouseDown(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: at(0, 0)}, Button: desktop.MouseButtonPrimary})
	ui.cnv.MouseMoved(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: at(5, 0)}})
	ui.cnv.MouseUp(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: at(5, 0)}})
	for x := 0; x <= 5; x++ {
		if ui.ed.Icon.Pixels[0][x] != 7 {
			t.Errorf("(%d,0) = %d", x, ui.ed.Icon.Pixels[0][x])
		}
	}
	if !strings.HasPrefix(ui.win.Title(), "*") {
		t.Errorf("未保存マークがありません: %q", ui.win.Title())
	}

	// キーボードショートカット
	ui.win.Canvas().OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyG})
	if ui.ed.Tool != editor.Fill {
		t.Errorf("G で塗りつぶしになりません: %v", ui.ed.Tool)
	}
	ui.undo()
	if ui.ed.Dirty() {
		t.Error("Undo で元に戻りません")
	}

	// 共通色の注意
	ui.ed.Color = 8
	ui.applyHex("#123456")
	if !ui.commonWarn.Visible() || !ui.commonBtn.Visible() {
		t.Error("共通色の注意が出ません")
	}

	// 文字列コピー
	ui.copyString()
	if _, _, err := icon.Decode(a.Clipboard().Content()); err != nil {
		t.Errorf("コピーした文字列が読めません: %v", err)
	}

	// 画面の画像を保存（目視確認用）
	if dir := os.Getenv("HATAKE_SCREENSHOT_DIR"); dir != "" {
		img := ui.win.Canvas().Capture()
		f, err := os.Create(filepath.Join(dir, "screenshot.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
}
