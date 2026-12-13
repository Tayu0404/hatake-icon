package ui

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// swatch はパレットの 1 色。クリックで選択、ダブルクリック／右クリックで編集。
type swatch struct {
	widget.BaseWidget

	index    int
	rect     *canvas.Rectangle
	label    *canvas.Text
	selected bool

	onTap       func(i int)
	onDoubleTap func(i int)
}

func newSwatch(i int, tap, dbl func(int)) *swatch {
	s := &swatch{index: i, onTap: tap, onDoubleTap: dbl}
	s.rect = canvas.NewRectangle(color.Black)
	s.rect.StrokeWidth = 1
	s.rect.CornerRadius = 3
	s.label = canvas.NewText(fmt.Sprint(i), color.White)
	s.label.TextSize = 10
	s.ExtendBaseWidget(s)
	return s
}

func (s *swatch) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(s.rect, container.NewPadded(s.label)))
}

func (s *swatch) MinSize() fyne.Size { return fyne.NewSize(36, 36) }

func (s *swatch) Tapped(*fyne.PointEvent)          { s.onTap(s.index) }
func (s *swatch) DoubleTapped(*fyne.PointEvent)    { s.onDoubleTap(s.index) }
func (s *swatch) TappedSecondary(*fyne.PointEvent) { s.onDoubleTap(s.index) }

func (s *swatch) set(c color.RGBA, selected bool) {
	s.rect.FillColor = c
	if selected {
		s.rect.StrokeColor = theme.Color(theme.ColorNamePrimary)
		s.rect.StrokeWidth = 4
	} else {
		s.rect.StrokeColor = color.NRGBA{0x80, 0x80, 0x80, 0xff}
		s.rect.StrokeWidth = 1
	}
	// 明るい色の上では黒文字
	if 299*int(c.R)+587*int(c.G)+114*int(c.B) > 128000 {
		s.label.Color = color.Black
	} else {
		s.label.Color = color.White
	}
	s.rect.Refresh()
	s.label.Refresh()
}
