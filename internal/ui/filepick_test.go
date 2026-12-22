package ui

import (
	"errors"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"

	"hatake-icon-editor/internal/icon"
)

func writeJPEG(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "写真 1.JPG")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 64, 64)), nil); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDrop(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	ui := newApp(a, "")
	ui.win.Show()
	drop := func(p string) { ui.dropped(fyne.Position{}, []fyne.URI{storage.NewFileURI(p)}) }
	overlays := ui.win.Canvas().Overlays()

	drop("../../testdata/tomato.txt")
	if ui.fileName != "tomato.txt" {
		t.Fatalf(".txt が開けません: %q", ui.fileName)
	}

	drop("/tmp/movie.mp4")
	if overlays.Top() != nil || ui.fileName != "tomato.txt" {
		t.Error("対応していないファイルで状態が変わりました")
	}

	jpg := writeJPEG(t)
	drop(jpg)
	top := overlays.Top()
	if top == nil {
		t.Fatal("画像をドロップしても取り込み画面が出ません")
	}
	if got := a.Preferences().String(imageKind.dirKey); got != filepath.Dir(jpg) {
		t.Errorf("フォルダを覚えていません: %q", got)
	}

	// 取り込み画面が出ている間のドロップは無視する
	drop("../../testdata/fox_a.txt")
	if ui.fileName != "tomato.txt" || overlays.Top() != top {
		t.Error("ダイアログ表示中のドロップを受け付けました")
	}
	overlays.Remove(top)

	// 未保存の変更があれば、.txt を開く前に確認する
	ui.applyHex("#123456")
	drop("../../testdata/fox_a.txt")
	if ui.fileName != "tomato.txt" || overlays.Top() == nil {
		t.Error("未保存の確認が出ません")
	}
}

func waitPick(t *testing.T, ui *App) {
	t.Helper()
	for i := 0; i < 200; i++ {
		busy := true
		fyne.DoAndWait(func() { busy = ui.picking })
		if !busy {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("ダイアログが終わりません")
}

func TestSaveDialogs(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	ui := newApp(a, "")
	ui.win.Show()
	defer func() { fileDialogNative = nativeFileDialog }()
	dir := t.TempDir()
	var req fileRequest
	choose := func(path string) {
		fileDialogNative = func(_ any, r fileRequest) (string, error) { req = r; return path, nil }
	}
	overlays := ui.win.Canvas().Overlays()

	// キャンセルでは何も保存しない
	ui.applyHex("#123456")
	choose("")
	ui.save()
	waitPick(t, ui)
	if !ui.ed.Dirty() || ui.fileURI != nil {
		t.Error("キャンセルしたのに保存済みになりました")
	}

	// 拡張子がなければ付けて保存する
	choose(filepath.Join(dir, "絵"))
	ui.save()
	waitPick(t, ui)
	if !req.save || req.name != "icon.txt" {
		t.Errorf("req = %+v", req)
	}
	b, err := os.ReadFile(filepath.Join(dir, "絵.txt"))
	if err != nil || string(b) != ui.ed.Icon.Encode()+"\n" {
		t.Fatalf("保存した内容が違います: %v", err)
	}
	if ui.ed.Dirty() || ui.fileName != "絵.txt" || a.Preferences().String(textKind.dirKey) != dir {
		t.Errorf("保存後の状態が違います: %q", ui.fileName)
	}

	// 2 回目の保存はダイアログを出さずに上書きする
	fileDialogNative = func(any, fileRequest) (string, error) { t.Error("ダイアログが出ました"); return "", nil }
	ui.applyHex("#654321")
	ui.save()
	if b2, _ := os.ReadFile(filepath.Join(dir, "絵.txt")); string(b2) == string(b) || ui.ed.Dirty() {
		t.Error("上書き保存されていません")
	}

	// 拡張子を付けた名前がすでにあるときは、確認するまで上書きしない
	keep := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(keep, []byte("元の内容"), 0o644); err != nil {
		t.Fatal(err)
	}
	choose(filepath.Join(dir, "keep"))
	ui.saveAs()
	waitPick(t, ui)
	if b, _ := os.ReadFile(keep); string(b) != "元の内容" || overlays.Top() == nil {
		t.Error("確認なしで上書きしました")
	}

	// PNG
	png := filepath.Join(dir, "絵@2x.png")
	ui.writePNG(png, 2)
	f, err := os.Open(png)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if img, err := icon.DecodeImage(f); err != nil || img.Bounds().Dx() != 64 {
		t.Errorf("PNG が違います: %v", err)
	}
}

func TestPickFile(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	ui := newApp(a, "")
	ui.win.Show()
	defer func() { fileDialogNative = nativeFileDialog }()

	run := func(path string, err error) (picked string) {
		t.Helper()
		fileDialogNative = func(any, fileRequest) (string, error) { return path, err }
		ui.pickFile(imageKind, func(p string) { picked = p })
		waitPick(t, ui)
		return picked
	}
	if got := run("/x/a.png", nil); got != "/x/a.png" {
		t.Errorf("選んだファイル = %q", got)
	}
	if got := run("", nil); got != "" || ui.win.Canvas().Overlays().Top() != nil {
		t.Error("キャンセルしたのに何か起きました")
	}
	run("", errors.New("使えない"))
	if ui.win.Canvas().Overlays().Top() == nil {
		t.Error("内蔵のダイアログに切り替わりません")
	}
}
