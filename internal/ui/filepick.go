package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver"
	"fyne.io/fyne/v2/storage"

	"hatake-icon-editor/internal/icon"
)

// fileKind は開く・保存するファイルの種類。
type fileKind struct {
	title  string   // 開くダイアログの題名
	name   string   // 種類の表示名
	exts   []string // 拡張子（小文字、ドット付き）
	dirKey string   // 最後に使ったフォルダを覚えておく設定のキー
}

var (
	textKind  = fileKind{"アイコンを開く", "hatake-icon 文字列", []string{".txt"}, "lastDir.text"}
	imageKind = fileKind{"画像を取り込む", "画像", icon.ImageExtensions, "lastDir.image"}
	pngKind   = fileKind{"", "PNG 画像", []string{".png"}, "lastDir.image"} // 書き出し専用
)

func (k fileKind) matches(path string) bool {
	return slices.Contains(k.exts, strings.ToLower(filepath.Ext(path)))
}

// errNoNativeDialog は OS のダイアログを使えないことを表す。
var errNoNativeDialog = errors.New("OS のファイルダイアログを使えません")

// fileRequest は OS のダイアログに渡す内容。
type fileRequest struct {
	kind  fileKind
	title string
	dir   string // 開始フォルダ。空なら OS に任せる
	save  bool   // true なら保存先を選ぶ。上書きの確認は OS が行う
	name  string // 保存時の最初のファイル名
}

// fileDialogNative は OS のダイアログを出し、選ばれるまで待つ。
// キャンセルなら空文字を返す。テストで差し替えられるよう変数にしている。
var fileDialogNative = nativeFileDialog

// pickFile は開くファイルを選ばせ、選ばれたらパスを渡して done を呼ぶ。
func (ui *App) pickFile(kind fileKind, done func(path string)) {
	ui.runFileDialog(fileRequest{kind: kind, title: kind.title}, done)
}

// pickSave は保存先を選ばせ、選ばれたらパスを渡して done を呼ぶ。
func (ui *App) pickSave(kind fileKind, title, name string, done func(path string)) {
	ui.runFileDialog(fileRequest{kind: kind, title: title, save: true, name: name}, done)
}

// withExt は、拡張子がなければ付けてから done を呼ぶ。
// 付けた名前は OS の上書き確認を通っていないので、同名のファイルがあれば確認する。
func (ui *App) withExt(kind fileKind, path string, done func(path string)) {
	if kind.matches(path) {
		done(path)
		return
	}
	path += kind.exts[0]
	if _, err := os.Stat(path); err != nil {
		done(path)
		return
	}
	dialog.ShowConfirm("上書きの確認", fmt.Sprintf("%s はすでにあります。上書きしますか？", filepath.Base(path)), func(ok bool) {
		if ok {
			done(path)
		}
	}, ui.win)
}

// runFileDialog は OS のダイアログを出す。使えなければ Fyne のダイアログを使う。
func (ui *App) runFileDialog(req fileRequest, done func(path string)) {
	if ui.picking {
		return
	}
	ui.picking = true
	var ctx any
	if w, ok := ui.win.(driver.NativeWindow); ok {
		w.RunNative(func(c any) { ctx = c })
	}
	req.dir = ui.fyneApp.Preferences().String(req.kind.dirKey)
	go func() {
		// 待っている間も画面の描画が止まらないよう、別の goroutine で待つ
		path, err := fileDialogNative(ctx, req)
		fyne.Do(func() {
			defer func() { ui.picking = false }()
			switch {
			case err != nil:
				fyne.LogError("OS のファイルダイアログを開けないため、内蔵のものを使います", err)
				ui.fyneFileDialog(req, done)
			case path == "": // キャンセル
			case req.save:
				ui.withExt(req.kind, path, done)
			default:
				done(path)
			}
		})
	}()
}

// fyneFileDialog は Fyne のダイアログを出す。保存では、選んだ時点でその名前の
// ファイルが作られる（既存なら空になる）ので、後から拡張子を付けずそのまま使う。
func (ui *App) fyneFileDialog(req fileRequest, done func(path string)) {
	// f はダイアログが開いたファイル。パスだけ使うので閉じる
	picked := func(f interface {
		URI() fyne.URI
		Close() error
	}) {
		path := f.URI().Path()
		f.Close()
		done(path)
	}
	var d *dialog.FileDialog
	if req.save {
		d = dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
			if err != nil {
				dialog.ShowError(err, ui.win)
			} else if w != nil {
				picked(w)
			}
		}, ui.win)
		d.SetFileName(req.name)
	} else {
		d = dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, ui.win)
			} else if r != nil {
				picked(r)
			}
		}, ui.win)
	}
	d.SetFilter(storage.NewExtensionFileFilter(req.kind.exts))
	if req.dir != "" {
		if l, err := storage.ListerForURI(storage.NewFileURI(req.dir)); err == nil {
			d.SetLocation(l)
		}
	}
	d.Show()
}

func (ui *App) rememberDir(kind fileKind, path string) {
	if abs, err := filepath.Abs(path); err == nil {
		ui.fyneApp.Preferences().SetString(kind.dirKey, filepath.Dir(abs))
	}
}

// openAny は拡張子を見て、画像なら取り込み、それ以外は文字列として開く。
func (ui *App) openAny(path string) {
	if imageKind.matches(path) {
		ui.importPath(path)
		return
	}
	ui.confirmDiscard("開く", func() { ui.openPath(path) })
}

// dropped はウィンドウにファイルが落とされたときの処理。
func (ui *App) dropped(_ fyne.Position, uris []fyne.URI) {
	if len(uris) == 0 {
		return
	}
	if ui.picking || ui.win.Canvas().Overlays().Top() != nil {
		ui.setStatus("開いているダイアログを閉じてから、もう一度ドロップしてください。")
		return
	}
	path := uris[0].Path()
	if !imageKind.matches(path) && !textKind.matches(path) {
		ui.setStatus("%s は開けません。.txt か画像（%s）をドロップしてください。", uris[0].Name(), strings.Join(imageKind.exts, " "))
		return
	}
	if len(uris) > 1 {
		ui.setStatus("複数のファイルがドロップされたので、%s だけを開きます。", uris[0].Name())
	}
	ui.openAny(path)
}
