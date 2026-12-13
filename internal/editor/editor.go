// Package editor は編集状態・描画ツール・Undo 履歴を持つ。UI には依存しない。
package editor

import (
	"image/color"

	"hatake-icon-editor/internal/icon"
)

// Tool は描画ツール。
type Tool int

const (
	Pen Tool = iota
	Eraser
	Fill
	Eyedropper
)

func (t Tool) String() string {
	switch t {
	case Pen:
		return "ペン"
	case Eraser:
		return "消しゴム"
	case Fill:
		return "塗りつぶし"
	case Eyedropper:
		return "スポイト"
	}
	return "?"
}

// HistoryLimit は Undo の最大段数。
const HistoryLimit = 100

// Editor は 1 枚のアイコンの編集状態。
type Editor struct {
	Icon  icon.Icon
	Color int  // 描画色のパレット番号
	Tool  Tool // 現在のツール

	saved icon.Icon // 最後に保存／読み込みした状態
	undo  []icon.Icon
	redo  []icon.Icon

	inStroke    bool
	strokeErase bool
	strokeStart icon.Icon
	lastX       int
	lastY       int
}

// New は新規アイコンの編集状態を返す。
func New() *Editor {
	e := &Editor{Color: icon.CommonFrom}
	e.Load(icon.New())
	return e
}

// Load はアイコンを読み込み、履歴を消して未変更の状態にする。
func (e *Editor) Load(ic *icon.Icon) {
	e.Icon = *ic
	e.saved = *ic
	e.undo, e.redo = nil, nil
	e.inStroke = false
}

// Dirty は保存後に変更があるか。
func (e *Editor) Dirty() bool { return e.Icon != e.saved }

// MarkSaved は現在の状態を保存済みにする。
func (e *Editor) MarkSaved() { e.saved = e.Icon }

func (e *Editor) CanUndo() bool { return len(e.undo) > 0 }
func (e *Editor) CanRedo() bool { return len(e.redo) > 0 }

func (e *Editor) push(before icon.Icon) {
	if before == e.Icon {
		return // 何も変わっていなければ履歴に積まない
	}
	e.undo = append(e.undo, before)
	if len(e.undo) > HistoryLimit {
		e.undo = e.undo[len(e.undo)-HistoryLimit:]
	}
	e.redo = nil
}

// Undo は 1 段戻す。戻せたら true。
func (e *Editor) Undo() bool {
	e.EndStroke()
	if len(e.undo) == 0 {
		return false
	}
	e.redo = append(e.redo, e.Icon)
	e.Icon = e.undo[len(e.undo)-1]
	e.undo = e.undo[:len(e.undo)-1]
	return true
}

// Redo は 1 段やり直す。やり直せたら true。
func (e *Editor) Redo() bool {
	e.EndStroke()
	if len(e.redo) == 0 {
		return false
	}
	e.undo = append(e.undo, e.Icon)
	e.Icon = e.redo[len(e.redo)-1]
	e.redo = e.redo[:len(e.redo)-1]
	return true
}

// Apply は任意の変更を 1 段として記録する。
func (e *Editor) Apply(f func(ic *icon.Icon)) {
	e.EndStroke()
	before := e.Icon
	f(&e.Icon)
	e.push(before)
}

func inside(x, y int) bool { return x >= 0 && y >= 0 && x < icon.Size && y < icon.Size }

// Press はマウスを押したときの処理。secondary は右クリック（ペン使用中は消しゴムとして動く）。
// 戻り値は、表示を更新すべきか。
func (e *Editor) Press(x, y int, secondary bool) bool {
	e.EndStroke()
	tool := e.Tool
	if secondary && tool == Pen {
		tool = Eraser
	}
	switch tool {
	case Pen, Eraser:
		e.inStroke = true
		e.strokeErase = tool == Eraser
		e.strokeStart = e.Icon
		e.lastX, e.lastY = x, y
		e.plot(x, y)
		return true
	case Fill:
		if !inside(x, y) {
			return false
		}
		v := int8(e.Color)
		if secondary {
			v = icon.Transparent
		}
		before := e.Icon
		FloodFill(&e.Icon, x, y, v)
		e.push(before)
		return true
	case Eyedropper:
		if !inside(x, y) {
			return false
		}
		v := e.Icon.Pixels[y][x]
		if v < 0 {
			e.Tool = Eraser
		} else {
			e.Color = int(v)
		}
		return true
	}
	return false
}

// Drag はボタンを押したまま動かしたときの処理。前の位置から直線で補間して塗る。
func (e *Editor) Drag(x, y int) bool {
	if !e.inStroke {
		return false
	}
	Line(e.lastX, e.lastY, x, y, e.plot)
	e.lastX, e.lastY = x, y
	return true
}

// EndStroke はドラッグを終え、1 段として履歴に積む。
func (e *Editor) EndStroke() {
	if !e.inStroke {
		return
	}
	e.inStroke = false
	e.push(e.strokeStart)
}

// InStroke はドラッグ中か。
func (e *Editor) InStroke() bool { return e.inStroke }

func (e *Editor) plot(x, y int) {
	if !inside(x, y) {
		return
	}
	if e.strokeErase {
		e.Icon.Pixels[y][x] = icon.Transparent
	} else {
		e.Icon.Pixels[y][x] = int8(e.Color)
	}
}

// SetPaletteColor はパレットの色を変える（ピクセルの番号はそのまま）。
func (e *Editor) SetPaletteColor(i int, c color.RGBA) {
	if i < 0 || i >= icon.NColors {
		return
	}
	c.A = 0xff
	e.Apply(func(ic *icon.Icon) { ic.Palette[i] = c })
}

// ResetCommon は番号 7〜15 を共通色に戻す。
func (e *Editor) ResetCommon() {
	e.Apply(func(ic *icon.Icon) { ic.ResetCommon() })
}

// Replace は取り込み結果などで絵全体を置き換える（Undo できる）。
func (e *Editor) Replace(ic *icon.Icon) {
	e.Apply(func(dst *icon.Icon) { *dst = *ic })
}

// FloodFill は (x, y) と同じ値が 4 方向につながった範囲を v で塗る。
func FloodFill(ic *icon.Icon, x, y int, v int8) {
	if !inside(x, y) {
		return
	}
	target := ic.Pixels[y][x]
	if target == v {
		return
	}
	type pt struct{ x, y int }
	stack := []pt{{x, y}}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !inside(p.x, p.y) || ic.Pixels[p.y][p.x] != target {
			continue
		}
		ic.Pixels[p.y][p.x] = v
		stack = append(stack, pt{p.x + 1, p.y}, pt{p.x - 1, p.y}, pt{p.x, p.y + 1}, pt{p.x, p.y - 1})
	}
}

// Line は (x0,y0) から (x1,y1) まで Bresenham で点を打つ。
func Line(x0, y0, x1, y1 int, plot func(x, y int)) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	for {
		plot(x0, y0)
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
