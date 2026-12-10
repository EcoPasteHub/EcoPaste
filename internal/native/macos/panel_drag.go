//go:build darwin

package macos

import (
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

const (
	panelDragThreshold = 3.0
	// panelDragVisibleMargin is how much of the panel window must remain on
	// a screen after a drag is dropped. Borderless panels can otherwise be
	// dragged completely away with no title bar left to grab.
	panelDragVisibleMargin = 24.0

	eventLeftMouseDown    = 1
	eventLeftMouseUp      = 2
	eventLeftMouseDragged = 6
)

// panelDragWindow moves window from a press in one of the panel's blank
// areas: the window follows the pointer once the press passes the drag
// threshold, and stays a click below it. click, when not nil, handles
// that click. It returns the monitor that follows the drag, 0 when no
// drag could start.
//
// The panel cannot use AppKit's background dragging: NSGo keeps panels
// unmovable, so a press never moves the window on its own. Moving the
// frame by the pointer's delta keeps both windows together, since AppKit
// carries the capsule bar along as the panel's child.
func panelDragWindow(p *Panel, window objc.ID, click func()) objc.ID {
	if window == 0 || p.dragMonitor != 0 {
		return 0
	}
	window.Send(sel("makeKeyWindow"))
	start := mouseLocation()
	frame := send[CGRect](window, sel("frame"))
	origin := frame.Origin
	screens := screensBounds()
	moved := false
	block := apple.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
		switch send[int64](event, sel("type")) {
		case eventLeftMouseDown:
			// A press without its mouse-up leaves a stale monitor behind;
			// the next press ends it instead of dragging the panel.
			endPanelDrag(p)
		case eventLeftMouseDragged:
			if !send[bool](window, sel("isVisible")) {
				endPanelDrag(p)
				return event
			}
			point := mouseLocation()
			dx, dy := point.X-start.X, point.Y-start.Y
			if !moved && dx*dx+dy*dy < panelDragThreshold*panelDragThreshold {
				return event
			}
			moved = true
			p.dragging = true
			window.Send(sel("setFrameOrigin:"), CGPoint{X: origin.X + dx, Y: origin.Y + dy})
			return 0
		case eventLeftMouseUp:
			if moved {
				// Keep part of the panel on a screen after the drop; during
				// the drag it is free to cross display edges and gaps.
				settled := send[CGRect](window, sel("frame")).Origin
				window.Send(sel("setFrameOrigin:"), clampDragOrigin(settled, frame.Size, screens))
			}
			endPanelDrag(p)
			if !moved && click != nil {
				click()
			}
			return 0
		}
		return event
	})
	p.dragMonitor = objc.ID(class("NSEvent")).Send(
		sel("addLocalMonitorForEventsMatchingMask:handler:"),
		uint64(1<<eventLeftMouseDown|1<<eventLeftMouseDragged|1<<eventLeftMouseUp), objc.ID(block))
	block.Release()
	return p.dragMonitor
}

// clampDragOrigin lets a borderless panel cross the menu bar and move to
// another display, but keeps a grabbable part on some screen. AppKit does
// this for titled windows; borderless windows need the guard themselves.
func clampDragOrigin(origin CGPoint, size CGSize, screens []ScreenBounds) CGPoint {
	if len(screens) == 0 {
		return origin
	}
	rect := CGRect{Origin: origin, Size: size}
	if rectOnAnyScreen(rect, screens) {
		return origin
	}
	screen, ok := screenForRect(rect, screens)
	if !ok {
		center := CGPoint{X: origin.X + size.Width/2, Y: origin.Y + size.Height/2}
		screen, ok = screenForPoint(center, screens)
	}
	if !ok {
		return origin
	}
	bounds := screen.Frame
	return CGPoint{
		X: clampAxis(origin.X, size.Width, bounds.Origin.X, bounds.Origin.X+bounds.Size.Width),
		Y: clampAxis(origin.Y, size.Height, bounds.Origin.Y, bounds.Origin.Y+bounds.Size.Height),
	}
}

// rectOnAnyScreen reports whether at least panelDragVisibleMargin of the
// rect's width and height lies on one screen.
func rectOnAnyScreen(rect CGRect, screens []ScreenBounds) bool {
	for _, screen := range screens {
		frame := screen.Frame
		width := min(rect.Origin.X+rect.Size.Width, frame.Origin.X+frame.Size.Width) - max(rect.Origin.X, frame.Origin.X)
		height := min(rect.Origin.Y+rect.Size.Height, frame.Origin.Y+frame.Size.Height) - max(rect.Origin.Y, frame.Origin.Y)
		if width >= panelDragVisibleMargin && height >= panelDragVisibleMargin {
			return true
		}
	}
	return false
}

// clampAxis moves one axis of the rect just enough to leave the visible
// margin on screen.
func clampAxis(origin, length, screenMin, screenMax float64) float64 {
	if origin+length < screenMin+panelDragVisibleMargin {
		return screenMin + panelDragVisibleMargin - length
	}
	if origin > screenMax-panelDragVisibleMargin {
		return screenMax - panelDragVisibleMargin
	}
	return origin
}

// endPanelDrag stops following a press, whether it moved the window or
// not.
func endPanelDrag(p *Panel) {
	if p.dragMonitor != 0 {
		objc.ID(class("NSEvent")).Send(sel("removeMonitor:"), p.dragMonitor)
		p.dragMonitor = 0
	}
	// A queued checkDragFinished: targets the table. Drop it with the drag so
	// it cannot fire against a table the panel has already released.
	if historyTarget != 0 && p.table != 0 {
		objc.ID(class("NSObject")).Send(sel("cancelPreviousPerformRequestsWithTarget:selector:object:"),
			historyTarget, sel("checkDragFinished:"), p.table)
	}
	p.dragging = false
}

// beginNavDrag moves the panel from the capsule bar. The bar is a child
// window, so the drag moves the parent instead of sliding the bar out of
// alignment.
func (n *panelNav) beginNavDrag() {
	panelDragWindow(n.panel, n.panel.view.Send(sel("window")), nil)
}
