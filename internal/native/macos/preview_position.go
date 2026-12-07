//go:build darwin

package macos

import (
	"math"

	"github.com/ebitengine/purego/objc"
)

func (p *Panel) buildPreviewPopover() {
	p.previewController = newPopoverController(p.preview)

	p.previewPopover = objc.ID(class("NSPopover")).Send(sel("new"))
	p.previewPopover.Send(sel("setBehavior:"), int64(1))
	p.previewPopover.Send(sel("setAnimates:"), true)
	p.previewPopover.Send(sel("setContentViewController:"), p.previewController)

	p.previewDelegate = objc.ID(popoverDelegateClass).Send(sel("new"))
	p.previewPopover.Send(sel("setDelegate:"), p.previewDelegate)
}

// Positioning belongs to the native selection/layout path, independently of
// asynchronous preview loading (which may even return identical content).
func (p *Panel) showPreviewAtSelection() {
	if !p.previewing || p.previewPopover == 0 || p.previewAnchorHide || p.previewClosing {
		return
	}
	anchor, visible := p.previewAnchor()
	if !visible {
		// Keep the preview session while its selected row is off screen, but
		// never leave an arrow pointing at a different, recycled row view.
		p.previewAnchorHide = true
		defer func() { p.previewAnchorHide = false }()
		// A tracking close must finish before another scroll can reveal the
		// row again; an in-flight dismissal would race the next presentation.
		animates := objc.Send[bool](p.previewPopover, sel("animates"))
		p.previewPopover.Send(sel("setAnimates:"), false)
		p.closePreview()
		p.previewPopover.Send(sel("setAnimates:"), animates)
		return
	}
	if objc.Send[bool](p.previewPopover, sel("isShown")) {
		if objc.Send[CGRect](p.previewPopover, sel("positioningRect")) != anchor {
			p.previewPopover.Send(sel("setPositioningRect:"), anchor)
		}
		return
	}
	showPopover(p.previewPopover, p.table, anchor, uint64(2))
}

func (p *Panel) closePreview() {
	if p.previewPopover != 0 && !p.previewClosing && objc.Send[bool](p.previewPopover, sel("isShown")) {
		p.previewClosing = true
		p.previewPopover.Send(sel("close"))
	}
}

func (p *Panel) previewAnchor() (CGRect, bool) {
	index := p.selectedIndex()
	if p.table == 0 || index < 0 {
		return CGRect{}, false
	}
	window := p.table.Send(sel("window"))
	if window == 0 || !objc.Send[bool](window, sel("isVisible")) {
		return CGRect{}, false
	}
	// rectOfRow: uses document coordinates and does not depend on whether a
	// virtualized cell exists. Keep that coordinate system for NSPopover so
	// AppKit also tracks clip-view scrolling and window movement natively.
	row := objc.Send[CGRect](p.table, sel("rectOfRow:"), int64(index))
	viewport := objc.Send[CGRect](p.table, sel("visibleRect"))
	return visiblePreviewAnchor(row, viewport)
}

func visiblePreviewAnchor(row, viewport CGRect) (CGRect, bool) {
	x := math.Max(row.Origin.X, viewport.Origin.X)
	y := math.Max(row.Origin.Y, viewport.Origin.Y)
	right := math.Min(row.Origin.X+row.Size.Width, viewport.Origin.X+viewport.Size.Width)
	bottom := math.Min(row.Origin.Y+row.Size.Height, viewport.Origin.Y+viewport.Size.Height)
	if right <= x || bottom <= y {
		return CGRect{}, false
	}
	return CGRect{Origin: CGPoint{X: x, Y: y}, Size: CGSize{Width: right - x, Height: bottom - y}}, true
}
