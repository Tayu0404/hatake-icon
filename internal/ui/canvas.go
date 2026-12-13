package ui

import (
	"image"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"hatake-icon-editor/internal/icon"
)

var (
	checkLight = color.NRGBA{0xe6, 0xe6, 0xe6, 0xff}
	checkDark  = color.NRGBA{0xb4, 0xb4, 0xb4, 0xff}
	gridColor  = color.NRGBA{0x60, 0x60, 0x60, 0xff}
	bgColor    = color.NRGBA{0x30, 0x30, 0x30, 0xff}
)

// pixelCanvas は 32×32 を拡大表示し、マウス操作を受け取るウィジェット。
type pixelCanvas struct {
	widget.BaseWidget

	icon     func() *icon.Icon
	showGrid bool
	raster   *canvas.Raster

	// 呼び出し側に渡すコールバック。座標はピクセル（0〜31、範囲外もあり得る）。
	onPress   func(x, y int, secondary bool)
	onDrag    func(x, y int)
	onRelease func()
	onHover   func(x, y int, inside bool)

	pressed bool
}

func newPixelCanvas(get func() *icon.Icon) *pixelCanvas {
	c := &pixelCanvas{icon: get, showGrid: true}
	c.raster = canvas.NewRaster(c.draw)
	c.raster.ScaleMode = canvas.ImageScalePixels
	c.ExtendBaseWidget(c)
	return c
}

func (c *pixelCanvas) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(c.raster)
}

func (c *pixelCanvas) MinSize() fyne.Size { return fyne.NewSize(32*10, 32*10) }

// layout は (w, h) の描画領域での 1 マスの大きさと左上の位置を返す。
func layout(w, h float32) (cell, ox, oy float32) {
	side := w
	if h < side {
		side = h
	}
	cell = side / icon.Size
	ox = (w - cell*icon.Size) / 2
	oy = (h - cell*icon.Size) / 2
	return
}

func (c *pixelCanvas) draw(w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	ic := c.icon()
	cell, ox, oy := layout(float32(w), float32(h))
	if cell <= 0 {
		return img
	}
	// 各マスの境界（物理ピクセル）
	var bx, by [icon.Size + 1]int
	for i := 0; i <= icon.Size; i++ {
		bx[i] = int(ox + cell*float32(i) + 0.5)
		by[i] = int(oy + cell*float32(i) + 0.5)
	}
	checker := int(cell / 2)
	if checker < 2 {
		checker = 2
	}
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			img.SetNRGBA(px, py, bgColor)
		}
	}
	for y := 0; y < icon.Size; y++ {
		for x := 0; x < icon.Size; x++ {
			v := ic.Pixels[y][x]
			for py := by[y]; py < by[y+1]; py++ {
				for px := bx[x]; px < bx[x+1]; px++ {
					var col color.NRGBA
					if v < 0 {
						if ((px-bx[0])/checker+(py-by[0])/checker)%2 == 0 {
							col = checkLight
						} else {
							col = checkDark
						}
					} else {
						p := ic.Palette[v]
						col = color.NRGBA{p.R, p.G, p.B, 0xff}
					}
					img.SetNRGBA(px, py, col)
				}
			}
		}
	}
	if c.showGrid && cell >= 4 {
		for i := 0; i <= icon.Size; i++ {
			for py := by[0]; py < by[icon.Size] && py < h; py++ {
				if bx[i] < w {
					img.SetNRGBA(bx[i], py, gridColor)
				}
			}
			for px := bx[0]; px < bx[icon.Size] && px < w; px++ {
				if by[i] < h {
					img.SetNRGBA(px, by[i], gridColor)
				}
			}
		}
	}
	return img
}

func (c *pixelCanvas) toCell(pos fyne.Position) (int, int) {
	size := c.Size()
	cell, ox, oy := layout(size.Width, size.Height)
	if cell <= 0 {
		return -1, -1
	}
	fx := (pos.X - ox) / cell
	fy := (pos.Y - oy) / cell
	x, y := int(fx), int(fy)
	if fx < 0 {
		x = -1
	}
	if fy < 0 {
		y = -1
	}
	return x, y
}

func inRange(x, y int) bool { return x >= 0 && y >= 0 && x < icon.Size && y < icon.Size }

// desktop.Mouseable
func (c *pixelCanvas) MouseDown(e *desktop.MouseEvent) {
	x, y := c.toCell(e.Position)
	if !inRange(x, y) {
		return
	}
	c.pressed = true
	if c.onPress != nil {
		c.onPress(x, y, e.Button == desktop.MouseButtonSecondary)
	}
}

func (c *pixelCanvas) MouseUp(*desktop.MouseEvent) { c.release() }

func (c *pixelCanvas) release() {
	if !c.pressed {
		return
	}
	c.pressed = false
	if c.onRelease != nil {
		c.onRelease()
	}
}

// desktop.Hoverable
func (c *pixelCanvas) MouseIn(e *desktop.MouseEvent) { c.MouseMoved(e) }

func (c *pixelCanvas) MouseMoved(e *desktop.MouseEvent) {
	x, y := c.toCell(e.Position)
	if c.onHover != nil {
		c.onHover(x, y, inRange(x, y))
	}
	if c.pressed && c.onDrag != nil {
		c.onDrag(x, y)
	}
}

func (c *pixelCanvas) MouseOut() {
	if c.onHover != nil {
		c.onHover(-1, -1, false)
	}
	c.release()
}

func (c *pixelCanvas) SetShowGrid(b bool) {
	c.showGrid = b
	c.Refresh()
}

func (c *pixelCanvas) Refresh() { c.raster.Refresh() }

var (
	_ desktop.Mouseable = (*pixelCanvas)(nil)
	_ desktop.Hoverable = (*pixelCanvas)(nil)
)
