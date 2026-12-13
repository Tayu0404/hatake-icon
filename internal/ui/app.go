// Package ui は Fyne による画面。
package ui

import (
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"io"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"hatake-icon-editor/internal/editor"
	"hatake-icon-editor/internal/icon"
)

const appTitle = "hatake-icon エディタ"

// App はエディタのウィンドウ 1 枚分。
type App struct {
	fyneApp fyne.App
	win     fyne.Window
	ed      *editor.Editor

	fileURI  fyne.URI // 開いている／保存した .txt
	fileName string

	cnv        *pixelCanvas
	preview1   *canvas.Image
	preview2   *canvas.Image
	swatches   [icon.NColors]*swatch
	toolBtns   map[editor.Tool]*widget.Button
	hexEntry   *widget.Entry
	commonWarn *widget.Label
	commonBtn  *widget.Button
	undoBtn    *widget.Button
	redoBtn    *widget.Button
	textEntry  *widget.Entry
	status     *widget.Label
	posLabel   *widget.Label
}

// Run はアプリを起動する。path が空でなければその .txt を開く。
func Run(a fyne.App, path string) {
	ui := newApp(a, path)
	ui.win.ShowAndRun()
}

func newApp(a fyne.App, path string) *App {
	ui := &App{fyneApp: a, ed: editor.New()}
	ui.win = a.NewWindow(appTitle)
	ui.build()
	ui.win.Resize(fyne.NewSize(1100, 720))
	ui.win.SetCloseIntercept(func() {
		ui.confirmDiscard("終了", func() { ui.win.Close() })
	})
	if path != "" {
		ui.openPath(path)
	}
	ui.refreshAll()
	return ui
}

func (ui *App) build() {
	ui.cnv = newPixelCanvas(func() *icon.Icon { return &ui.ed.Icon })
	ui.cnv.onPress = func(x, y int, secondary bool) {
		if ui.ed.Press(x, y, secondary) {
			ui.refreshAll()
		}
	}
	ui.cnv.onDrag = func(x, y int) {
		if ui.ed.Drag(x, y) {
			ui.refreshPicture()
		}
	}
	ui.cnv.onRelease = func() {
		ui.ed.EndStroke()
		ui.refreshAll()
	}
	ui.posLabel = widget.NewLabel("")
	ui.cnv.onHover = func(x, y int, inside bool) {
		if !inside {
			ui.posLabel.SetText("")
			return
		}
		v := ui.ed.Icon.Pixels[y][x]
		s := "透過"
		if v >= 0 {
			s = fmt.Sprintf("%d %s", v, icon.HexColor(ui.ed.Icon.Palette[v]))
		}
		ui.posLabel.SetText(fmt.Sprintf("(%d, %d)  %s", x, y, s))
	}

	// 左：ツール
	ui.toolBtns = map[editor.Tool]*widget.Button{}
	toolDefs := []struct {
		t    editor.Tool
		key  string
		icon fyne.Resource
	}{
		{editor.Pen, "B", theme.DocumentCreateIcon()},
		{editor.Eraser, "E", theme.ContentClearIcon()},
		{editor.Fill, "G", theme.ColorPaletteIcon()},
		{editor.Eyedropper, "I", theme.ColorChromaticIcon()},
	}
	tools := container.NewVBox(widget.NewLabelWithStyle("ツール", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
	for _, d := range toolDefs {
		t := d.t
		b := widget.NewButtonWithIcon(fmt.Sprintf("%s (%s)", t, d.key), d.icon, func() { ui.setTool(t) })
		b.Alignment = widget.ButtonAlignLeading
		ui.toolBtns[t] = b
		tools.Add(b)
	}
	ui.undoBtn = widget.NewButtonWithIcon("元に戻す", theme.ContentUndoIcon(), ui.undo)
	ui.redoBtn = widget.NewButtonWithIcon("やり直し", theme.ContentRedoIcon(), ui.redo)
	grid := widget.NewCheck("グリッド", func(b bool) { ui.cnv.SetShowGrid(b) })
	grid.SetChecked(true)
	tools.Add(widget.NewSeparator())
	tools.Add(ui.undoBtn)
	tools.Add(ui.redoBtn)
	tools.Add(widget.NewSeparator())
	tools.Add(grid)
	tools.Add(widget.NewLabel("右クリック：消す\n（ペン使用中）"))

	// 右：パレット
	swGrid := container.NewGridWithColumns(4)
	for i := 0; i < icon.NColors; i++ {
		ui.swatches[i] = newSwatch(i, ui.selectColor, ui.editColor)
		swGrid.Add(ui.swatches[i])
	}
	ui.hexEntry = widget.NewEntry()
	ui.hexEntry.SetPlaceHolder("#rrggbb")
	ui.hexEntry.OnSubmitted = func(s string) { ui.applyHex(s) }
	hexApply := widget.NewButton("適用", func() { ui.applyHex(ui.hexEntry.Text) })
	editBtn := widget.NewButtonWithIcon("色を編集…", theme.ColorPaletteIcon(), func() { ui.editColor(ui.ed.Color) })
	ui.commonWarn = widget.NewLabel("")
	ui.commonWarn.Wrapping = fyne.TextWrapWord
	ui.commonWarn.Importance = widget.WarningImportance
	ui.commonBtn = widget.NewButton("共通色に戻す", func() {
		ui.ed.ResetCommon()
		ui.refreshAll()
	})

	ui.preview1 = canvas.NewImageFromImage(ui.ed.Icon.Image(1))
	ui.preview1.ScaleMode = canvas.ImageScalePixels
	ui.preview1.FillMode = canvas.ImageFillContain
	ui.preview1.SetMinSize(fyne.NewSize(32, 32))
	ui.preview2 = canvas.NewImageFromImage(ui.ed.Icon.Image(2))
	ui.preview2.ScaleMode = canvas.ImageScalePixels
	ui.preview2.FillMode = canvas.ImageFillContain
	ui.preview2.SetMinSize(fyne.NewSize(64, 64))
	previews := container.NewHBox(
		container.NewVBox(widget.NewLabel("等倍"), container.NewCenter(ui.preview1)),
		container.NewVBox(widget.NewLabel("2 倍"), container.NewCenter(ui.preview2)),
	)

	right := container.NewVBox(
		widget.NewLabelWithStyle("パレット", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		swGrid,
		container.NewBorder(nil, nil, nil, hexApply, ui.hexEntry),
		editBtn,
		ui.commonWarn,
		ui.commonBtn,
		widget.NewSeparator(),
		widget.NewLabelWithStyle("プレビュー", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		previews,
	)
	rightScroll := container.NewVScroll(container.NewPadded(right))
	rightScroll.SetMinSize(fyne.NewSize(200, 0))

	// 上：ファイル操作
	toolbar := container.NewHBox(
		widget.NewButtonWithIcon("新規", theme.DocumentIcon(), ui.newIcon),
		widget.NewButtonWithIcon("開く…", theme.FolderOpenIcon(), ui.openDialog),
		widget.NewButtonWithIcon("保存", theme.DocumentSaveIcon(), ui.save),
		widget.NewButton("名前を付けて保存…", ui.saveAs),
		widget.NewSeparator(),
		widget.NewButtonWithIcon("貼り付けて読み込む", theme.ContentPasteIcon(), ui.pasteAndLoad),
		widget.NewButtonWithIcon("文字列をコピー", theme.ContentCopyIcon(), ui.copyString),
		widget.NewSeparator(),
		widget.NewButtonWithIcon("PNG 書き出し…", theme.DownloadIcon(), ui.exportPNG),
		widget.NewButtonWithIcon("PNG 取り込み…", theme.UploadIcon(), ui.importPNG),
	)

	// 下：文字列欄
	ui.textEntry = widget.NewMultiLineEntry()
	ui.textEntry.SetPlaceHolder("hatake-icon:… をここに貼り付けて「この文字列を読み込む」")
	ui.textEntry.Wrapping = fyne.TextWrapBreak
	ui.textEntry.SetMinRowsVisible(3)
	loadText := widget.NewButton("この文字列を読み込む", func() { ui.loadString(ui.textEntry.Text) })
	showText := widget.NewButton("今の絵を書き出す", func() { ui.textEntry.SetText(ui.ed.Icon.Encode()) })
	ui.status = widget.NewLabel("")
	ui.status.Wrapping = fyne.TextWrapWord
	bottom := container.NewVBox(
		container.NewBorder(nil, nil, nil, container.NewVBox(loadText, showText), ui.textEntry),
		container.NewBorder(nil, nil, nil, ui.posLabel, ui.status),
	)

	center := container.NewBorder(nil, nil,
		container.NewPadded(tools),
		rightScroll,
		ui.cnv,
	)
	ui.win.SetContent(container.NewBorder(container.NewPadded(toolbar), container.NewPadded(bottom), nil, nil, center))

	// ショートカット
	c := ui.win.Canvas()
	c.SetOnTypedKey(func(k *fyne.KeyEvent) {
		switch k.Name {
		case fyne.KeyB:
			ui.setTool(editor.Pen)
		case fyne.KeyE:
			ui.setTool(editor.Eraser)
		case fyne.KeyG:
			ui.setTool(editor.Fill)
		case fyne.KeyI:
			ui.setTool(editor.Eyedropper)
		}
	})
	mod := fyne.KeyModifierShortcutDefault
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyZ, Modifier: mod}, func(fyne.Shortcut) { ui.undo() })
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyY, Modifier: mod}, func(fyne.Shortcut) { ui.redo() })
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyZ, Modifier: mod | fyne.KeyModifierShift}, func(fyne.Shortcut) { ui.redo() })
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyS, Modifier: mod}, func(fyne.Shortcut) { ui.save() })
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyO, Modifier: mod}, func(fyne.Shortcut) { ui.openDialog() })
}

// ---- 表示の更新 ----

func (ui *App) refreshPicture() {
	ui.cnv.Refresh()
	ui.preview1.Image = ui.ed.Icon.Image(1)
	ui.preview1.Refresh()
	ui.preview2.Image = ui.ed.Icon.Image(2)
	ui.preview2.Refresh()
}

func (ui *App) refreshAll() {
	ui.refreshPicture()
	for i, s := range ui.swatches {
		s.set(ui.ed.Icon.Palette[i], i == ui.ed.Color)
	}
	if ui.win.Canvas().Focused() != ui.hexEntry {
		ui.hexEntry.SetText(icon.HexColor(ui.ed.Icon.Palette[ui.ed.Color]))
	}
	for t, b := range ui.toolBtns {
		if t == ui.ed.Tool {
			b.Importance = widget.HighImportance
		} else {
			b.Importance = widget.MediumImportance
		}
		b.Refresh()
	}
	if changed := ui.ed.Icon.CommonChanged(); len(changed) > 0 {
		ui.commonWarn.SetText(fmt.Sprintf("番号 %s が共通色と違います。ゲームで読み込めるかは未確認です。", joinInts(changed)))
		ui.commonWarn.Show()
		ui.commonBtn.Show()
	} else {
		ui.commonWarn.Hide()
		ui.commonBtn.Hide()
	}
	setEnabled(ui.undoBtn, ui.ed.CanUndo())
	setEnabled(ui.redoBtn, ui.ed.CanRedo())
	ui.updateTitle()
}

func (ui *App) updateTitle() {
	name := ui.fileName
	if name == "" {
		name = "無題"
	}
	mark := ""
	if ui.ed.Dirty() {
		mark = "*"
	}
	ui.win.SetTitle(fmt.Sprintf("%s%s - %s", mark, name, appTitle))
}

func setEnabled(b *widget.Button, on bool) {
	if on {
		b.Enable()
	} else {
		b.Disable()
	}
}

func joinInts(v []int) string {
	s := make([]string, len(v))
	for i, n := range v {
		s[i] = fmt.Sprint(n)
	}
	return strings.Join(s, ", ")
}

func (ui *App) setStatus(format string, args ...any) {
	ui.status.SetText(fmt.Sprintf(format, args...))
}

// ---- 操作 ----

func (ui *App) setTool(t editor.Tool) {
	ui.ed.EndStroke()
	ui.ed.Tool = t
	ui.refreshAll()
}

func (ui *App) undo() {
	if ui.ed.Undo() {
		ui.refreshAll()
	}
}

func (ui *App) redo() {
	if ui.ed.Redo() {
		ui.refreshAll()
	}
}

func (ui *App) selectColor(i int) {
	ui.ed.Color = i
	if ui.ed.Tool == editor.Eraser || ui.ed.Tool == editor.Eyedropper {
		ui.ed.Tool = editor.Pen
	}
	ui.refreshAll()
}

func (ui *App) editColor(i int) {
	ui.ed.Color = i
	ui.refreshAll()
	p := dialog.NewColorPicker(fmt.Sprintf("色 %d を編集", i), "", func(c color.Color) {
		r, g, b, _ := c.RGBA()
		ui.ed.SetPaletteColor(i, color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 0xff})
		ui.refreshAll()
	}, ui.win)
	p.Advanced = true
	p.SetColor(ui.ed.Icon.Palette[i])
	p.Show()
}

func (ui *App) applyHex(s string) {
	c, err := icon.ParseHexColor(s)
	if err != nil {
		ui.setStatus("%v", err)
		return
	}
	ui.ed.SetPaletteColor(ui.ed.Color, c)
	ui.win.Canvas().Unfocus()
	ui.refreshAll()
}

// confirmDiscard は未保存の変更があれば確認してから next を呼ぶ。
func (ui *App) confirmDiscard(action string, next func()) {
	if !ui.ed.Dirty() {
		next()
		return
	}
	dialog.ShowConfirm(action, "保存していない変更があります。破棄して続けますか？", func(ok bool) {
		if ok {
			next()
		}
	}, ui.win)
}

func (ui *App) newIcon() {
	ui.confirmDiscard("新規", func() {
		ui.ed.Load(icon.New())
		ui.fileURI, ui.fileName = nil, ""
		ui.setStatus("新しいアイコンを作りました。")
		ui.refreshAll()
	})
}

// loadString は文字列を検証して読み込む（未保存の確認つき）。
func (ui *App) loadString(s string) {
	if strings.TrimSpace(s) == "" {
		ui.setStatus("文字列が空です。")
		return
	}
	ic, info, err := icon.Decode(s)
	if err != nil {
		dialog.ShowError(fmt.Errorf("読み込めません: %w", err), ui.win)
		return
	}
	ui.confirmDiscard("読み込み", func() {
		ui.ed.Load(ic)
		ui.fileURI, ui.fileName = nil, ""
		ui.reportDecode(info)
		ui.refreshAll()
	})
}

func (ui *App) reportDecode(info icon.DecodeInfo) {
	msgs := []string{"読み込みました。"}
	if info.Legacy {
		msgs = append(msgs, "旧形式（698 バイト）でした。書き出しは新形式になります。")
	}
	if !info.ChecksumOK {
		msgs = append(msgs, "チェックサムが一致しませんでした。書き出すと正しい値で作り直されます。")
		dialog.ShowInformation("警告", "チェックサムが一致しませんでした。\n絵は読み込みましたが、データが壊れている可能性があります。\n書き出すと正しいチェックサムで作り直されます。", ui.win)
	}
	ui.setStatus("%s", strings.Join(msgs, " "))
}

func (ui *App) pasteAndLoad() {
	s := ui.fyneApp.Clipboard().Content()
	ui.textEntry.SetText(s)
	ui.loadString(s)
}

func (ui *App) copyString() {
	s := ui.ed.Icon.Encode()
	ui.fyneApp.Clipboard().SetContent(s)
	ui.textEntry.SetText(s)
	ui.setStatus("文字列をクリップボードにコピーしました。")
}

// ---- ファイル ----

var txtFilter = storage.NewExtensionFileFilter([]string{".txt"})
var pngFilter = storage.NewExtensionFileFilter([]string{".png"})

func (ui *App) openDialog() {
	ui.confirmDiscard("開く", func() {
		d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, ui.win)
				return
			}
			if r == nil {
				return
			}
			defer r.Close()
			ui.openReader(r, r.URI())
		}, ui.win)
		d.SetFilter(txtFilter)
		d.Show()
	})
}

func (ui *App) openPath(path string) {
	u := storage.NewFileURI(path)
	r, err := storage.Reader(u)
	if err != nil {
		dialog.ShowError(err, ui.win)
		return
	}
	defer r.Close()
	ui.openReader(r, u)
}

func (ui *App) openReader(r io.Reader, u fyne.URI) {
	b, err := io.ReadAll(io.LimitReader(r, 1<<20))
	if err != nil {
		dialog.ShowError(err, ui.win)
		return
	}
	ic, info, err := icon.Decode(string(b))
	if err != nil {
		dialog.ShowError(fmt.Errorf("%s を読み込めません: %w", u.Name(), err), ui.win)
		return
	}
	ui.ed.Load(ic)
	ui.fileURI, ui.fileName = u, u.Name()
	ui.reportDecode(info)
	ui.refreshAll()
}

func (ui *App) save() {
	if ui.fileURI == nil {
		ui.saveAs()
		return
	}
	w, err := storage.Writer(ui.fileURI)
	if err != nil {
		dialog.ShowError(err, ui.win)
		return
	}
	ui.writeTo(w, ui.fileURI)
}

func (ui *App) saveAs() {
	d := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
		if err != nil {
			dialog.ShowError(err, ui.win)
			return
		}
		if w == nil {
			return
		}
		ui.writeTo(w, w.URI())
	}, ui.win)
	d.SetFilter(txtFilter)
	name := ui.fileName
	if name == "" {
		name = "icon.txt"
	}
	d.SetFileName(name)
	d.Show()
}

func (ui *App) writeTo(w fyne.URIWriteCloser, u fyne.URI) {
	_, err := io.WriteString(w, ui.ed.Icon.Encode()+"\n")
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		dialog.ShowError(err, ui.win)
		return
	}
	ui.ed.MarkSaved()
	ui.fileURI, ui.fileName = u, u.Name()
	ui.setStatus("%s に保存しました。", u.Name())
	ui.refreshAll()
}

// ---- PNG ----

func (ui *App) exportPNG() {
	scales := make([]string, len(icon.ValidScales))
	for i, s := range icon.ValidScales {
		scales[i] = fmt.Sprintf("%d 倍（%d×%d）", s, 32*s, 32*s)
	}
	sel := widget.NewSelect(scales, nil)
	sel.SetSelectedIndex(0)
	dialog.ShowCustomConfirm("PNG 書き出し", "保存先を選ぶ…", "キャンセル",
		widget.NewForm(widget.NewFormItem("倍率", sel)),
		func(ok bool) {
			if !ok {
				return
			}
			scale := icon.ValidScales[sel.SelectedIndex()]
			d := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
				if err != nil {
					dialog.ShowError(err, ui.win)
					return
				}
				if w == nil {
					return
				}
				err = ui.ed.Icon.WritePNG(w, scale)
				if cerr := w.Close(); err == nil {
					err = cerr
				}
				if err != nil {
					dialog.ShowError(err, ui.win)
					return
				}
				ui.setStatus("%s に書き出しました（%d 倍）。", w.URI().Name(), scale)
			}, ui.win)
			d.SetFilter(pngFilter)
			base := "icon"
			if ui.fileName != "" {
				base = strings.TrimSuffix(ui.fileName, filepath.Ext(ui.fileName))
			}
			if scale == 1 {
				d.SetFileName(base + ".png")
			} else {
				d.SetFileName(fmt.Sprintf("%s@%dx.png", base, scale))
			}
			d.Show()
		}, ui.win)
}

func (ui *App) importPNG() {
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, ui.win)
			return
		}
		if r == nil {
			return
		}
		defer r.Close()
		img, _, err := image.Decode(r)
		if err != nil {
			dialog.ShowError(fmt.Errorf("画像を読み込めません: %w", err), ui.win)
			return
		}
		ui.showImportDialog(img, r.URI().Name())
	}, ui.win)
	d.SetFilter(pngFilter)
	d.Show()
}

func (ui *App) showImportDialog(img image.Image, name string) {
	b := img.Bounds()
	is32 := b.Dx() == icon.Size && b.Dy() == icon.Size
	opt := icon.ImportOptions{}

	resize := widget.NewRadioGroup([]string{"32×32 に縮小（最近傍）", "中央を切り抜く"}, nil)
	resize.SetSelected("32×32 に縮小（最近傍）")
	if is32 {
		resize.Disable()
	}
	quant := widget.NewRadioGroup([]string{"今のパレットに合わせる", "パレットも作り直す（番号 0〜6）"}, nil)
	quant.SetSelected("今のパレットに合わせる")

	var result *icon.Icon
	prev := canvas.NewImageFromImage(nil)
	prev.ScaleMode = canvas.ImageScalePixels
	prev.FillMode = canvas.ImageFillContain
	prev.SetMinSize(fyne.NewSize(256, 256))
	bg := canvas.NewRasterWithPixels(func(x, y, w, h int) color.Color {
		if (x/8+y/8)%2 == 0 {
			return checkLight
		}
		return checkDark
	})
	update := func() {
		opt.Resize = icon.ResizeNearest
		if resize.Selected == "中央を切り抜く" {
			opt.Resize = icon.ResizeCrop
		}
		opt.Quantize = icon.QuantizeMatch
		if strings.HasPrefix(quant.Selected, "パレットも") {
			opt.Quantize = icon.QuantizeRebuild
		}
		result = icon.FromImage(img, &ui.ed.Icon, opt)
		prev.Image = result.Image(8)
		prev.Refresh()
	}
	resize.OnChanged = func(string) { update() }
	quant.OnChanged = func(string) { update() }
	update()

	info := fmt.Sprintf("%s（%d×%d）", name, b.Dx(), b.Dy())
	form := container.NewVBox(
		widget.NewLabel(info),
		widget.NewLabelWithStyle("大きさ", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		resize,
		widget.NewLabelWithStyle("減色", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		quant,
		widget.NewLabel("アルファ 128 未満は透過になります。"),
	)
	content := container.NewHBox(form, container.NewStack(bg, prev))
	dialog.ShowCustomConfirm("PNG 取り込み", "取り込む", "キャンセル", content, func(ok bool) {
		if !ok || result == nil {
			return
		}
		ui.ed.Replace(result)
		ui.setStatus("%s を取り込みました（元に戻す で取り消せます）。", name)
		ui.refreshAll()
	}, ui.win)
}
