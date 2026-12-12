//go:build darwin

package macos

import (
	"sync"
	"unsafe"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

const (
	historyRowColorSwatchSize = 20.0
	historyRowColorSwatchGap  = 8.0
	historyRowColorSwatchRing = 2.0
)

var (
	colorSwatchViewClass objc.Class
	colorSwatchViewsOnce sync.Once
	colorSwatchViewsErr  error
	colorSwatchColors    sync.Map // objc.ID -> rowColor

	associatedRowColorSwatchKey byte
)

func registerColorSwatchViewClass() error {
	colorSwatchViewsOnce.Do(func() {
		colorSwatchViewClass, colorSwatchViewsErr = objc.RegisterClass("EcoPasteColorSwatchView", class("NSView"), nil, nil,
			[]objc.MethodDef{
				{Cmd: sel("dealloc"), Fn: func(self objc.ID, cmd objc.SEL) {
					colorSwatchColors.Delete(self)
					sendSuper[objc.ID](self, colorSwatchViewClass, cmd)
				}},
				{Cmd: sel("drawRect:"), Fn: drawRowColorSwatch},
			})
	})
	return colorSwatchViewsErr
}

func newRowColorSwatch() objc.ID {
	view := objc.ID(colorSwatchViewClass).Send(sel("new"))
	view.Send(sel("setAccessibilityElement:"), false)
	return view
}

func setRowColorSwatchView(cell, swatch objc.ID) {
	objcSetAssociatedObject(uintptr(cell), uintptr(unsafe.Pointer(&associatedRowColorSwatchKey)),
		uintptr(swatch), associationRetainNonatomic)
}

func rowColorSwatchView(cell objc.ID) objc.ID {
	return objc.ID(objcGetAssociatedObject(uintptr(cell), uintptr(unsafe.Pointer(&associatedRowColorSwatchKey))))
}

func setRowColorSwatch(view objc.ID, color rowColor) {
	colorSwatchColors.Store(view, color)
	view.Send(sel("setNeedsDisplay:"), true)
}

func rowColorSwatchColor(view objc.ID) (rowColor, bool) {
	value, ok := colorSwatchColors.Load(view)
	if !ok {
		return rowColor{}, false
	}
	return value.(rowColor), true
}

func clearRowColorSwatch(view objc.ID) {
	colorSwatchColors.Delete(view)
	view.Send(sel("setNeedsDisplay:"), true)
}

// applyColorSwatch shows the inline color marker copied from the panel's
// older implementation: a full-strength circle inside a half-opacity ring.
// It returns whether the marker is visible for this row.
func applyColorSwatch(cell objc.ID, row presentation.HistoryRow, visible bool) bool {
	swatch := rowColorSwatchView(cell)
	if swatch == 0 {
		return false
	}
	if !visible || row.SubKind != "color" {
		clearRowColorSwatch(swatch)
		swatch.Send(sel("setHidden:"), true)
		return false
	}
	color, ok := parseRowColor(row.Title)
	if !ok || color.Alpha <= 0 {
		clearRowColorSwatch(swatch)
		swatch.Send(sel("setHidden:"), true)
		return false
	}
	setRowColorSwatch(swatch, color)
	swatch.Send(sel("setHidden:"), false)
	return true
}

func drawRowColorSwatch(self objc.ID, _ objc.SEL, _ CGRect) {
	color, ok := rowColorSwatchColor(self)
	if !ok {
		return
	}
	rect := bounds(self)
	// The ring keeps the original color but at half opacity, matching the
	// two stacked circles in the old UI.
	drawRowColorCircle(rect, color, color.Alpha*0.5)
	inner := CGRect{
		Origin: CGPoint{X: rect.Origin.X + historyRowColorSwatchRing, Y: rect.Origin.Y + historyRowColorSwatchRing},
		Size: CGSize{
			Width:  rect.Size.Width - 2*historyRowColorSwatchRing,
			Height: rect.Size.Height - 2*historyRowColorSwatchRing,
		},
	}
	drawRowColorCircle(inner, color, color.Alpha)
}

func drawRowColorCircle(rect CGRect, color rowColor, alpha float64) {
	if rect.Size.Width <= 0 || rect.Size.Height <= 0 || alpha <= 0 {
		return
	}
	fill := objc.ID(classNSColor).Send(sel("colorWithSRGBRed:green:blue:alpha:"),
		color.Red, color.Green, color.Blue, alpha)
	fill.Send(sel("setFill"))
	objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithOvalInRect:"), rect).Send(sel("fill"))
}
