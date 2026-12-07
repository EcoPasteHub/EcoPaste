//go:build darwin

package macos

import (
	"github.com/EcoPasteHub/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

const (
	noticeWidth    = 356.0
	noticeMargin   = 14.0
	noticeGap      = 8.0
	noticeRadius   = 12.0
	noticeIconSize = 20.0
)

var (
	noticeHUD       objc.ID
	noticeHUDHost   *noticeHost
	noticeHUDScreen objc.ID
)

// Short windows show one complete card rather than covering the search or
// navigation. The lifecycle manager keeps the remaining messages waiting.
func (h *noticeHost) fitVisible() {
	h.manager.Limit = noticeVisibleLimit
	if h == noticeHUDHost {
		return
	}
	area := bounds(h.owner).Size
	width := min(noticeWidth, max(120, area.Width-2*noticeMargin))
	available := area.Height - h.inset - h.topInset
	height := 0.0
	for _, entry := range h.manager.Visible() {
		height += measuredNoticeHeight(entry.Value, width) + noticeGap
	}
	if h.manager.Len() > noticeVisibleLimit {
		height += 20
	}
	if height-noticeGap > available {
		h.manager.Limit = 1
	}
}

func measuredNoticeHeight(record *noticeRecord, width float64) float64 {
	title := newNoticeLabel(13, true)
	message := newNoticeLabel(12, false)
	title.Send(sel("setMaximumNumberOfLines:"), int64(2))
	message.Send(sel("setMaximumNumberOfLines:"), int64(3))
	title.Send(sel("setStringValue:"), nsString(record.content.Title))
	message.Send(sel("setStringValue:"), nsString(record.content.Message))
	textWidth := noticeTextWidth(record.content, record.repeats, width)
	height := noticeLabelHeight(title, textWidth, 16, 34)
	if record.content.Message != "" {
		height += noticeLabelHeight(message, textWidth, 15, 45) + 3
	}
	return max(48, height+2*noticeMargin)
}

// Manager intentionally keeps every Ending entry visible. Reserve the two
// physical slots for those exits before promoting new cards, so a burst of
// dismiss/show events cannot stack fading cards over the search field.
func (h *noticeHost) renderedEntries() []toast.Entry[uint64, *noticeRecord] {
	entries := h.manager.Visible()
	ordered := make([]toast.Entry[uint64, *noticeRecord], 0, len(entries))
	for _, entry := range entries {
		if entry.Status == toast.Ending {
			ordered = append(ordered, entry)
		}
	}
	for _, entry := range entries {
		if entry.Status != toast.Ending {
			ordered = append(ordered, entry)
		}
	}
	area := bounds(h.owner).Size
	width := min(noticeWidth, max(120, area.Width-2*noticeMargin))
	y := h.inset
	shown := make([]toast.Entry[uint64, *noticeRecord], 0, noticeVisibleLimit)
	for _, entry := range ordered {
		height := measuredNoticeHeight(entry.Value, width)
		if len(shown) == noticeVisibleLimit || (h != noticeHUDHost && y+height > area.Height-h.topInset) {
			break
		}
		shown = append(shown, entry)
		y += height + noticeGap
	}
	return shown
}

func (h *noticeHost) layout() {
	if h == nil || h.closed {
		return
	}
	area := bounds(h.owner).Size
	width := min(noticeWidth, max(120, area.Width-2*noticeMargin))
	entries := h.renderedEntries()
	y := h.inset
	for _, entry := range entries {
		card := h.cards[entry.ID]
		if card == nil {
			continue
		}
		height := card.measure(width)
		frame := CGRect{Origin: CGPoint{X: (area.Width - width) / 2, Y: y}, Size: CGSize{Width: width, Height: height}}
		card.position(frame)
		y += height + noticeGap
	}
	if h.manager.Waiting() > 0 {
		if h.queueLabel == 0 {
			h.queueLabel = objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
			h.queueLabel.Send(sel("setFont:"), systemFont(11))
			h.queueLabel.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
			h.queueLabel.Send(sel("setAlignment:"), int64(1))
			h.owner.Send(sel("addSubview:"), h.queueLabel)
		}
		h.queueLabel.Send(sel("setStringValue:"), nsString(i18n.Tf(i18n.NoticeQueued, h.manager.Waiting())))
		h.queueLabel.Send(sel("setHidden:"), y+16 > area.Height-h.topInset)
		setFrame(h.queueLabel, (area.Width-width)/2, y, width, 16)
	} else if h.queueLabel != 0 {
		h.queueLabel.Send(sel("setHidden:"), true)
	}
	if h == noticeHUDHost && noticeHUD != 0 {
		height := max(60, y+noticeMargin)
		if h.manager.Waiting() > 0 {
			height += 20
		}
		frame := objc.Send[CGRect](noticeHUD, sel("frame"))
		top := frame.Origin.Y + frame.Size.Height
		frame.Size.Height = height
		frame.Origin.Y = top - height
		noticeHUD.Send(sel("setFrame:display:"), frame, true)
	}
	for _, entry := range entries {
		if card := h.cards[entry.ID]; card != nil {
			card.syncVisibility(entry.Status)
		}
	}
}

func fallbackNoticeHost() *noticeHost {
	if noticeHUDHost != nil && !noticeHUDHost.closed {
		return noticeHUDHost
	}
	registerNoticeOnce.Do(registerNoticeClasses)
	// Borderless and nonactivating: feedback must not steal paste focus from
	// the frontmost application, even when its close button is clicked.
	noticeHUD = objc.ID(noticeWindowClass).Send(sel("alloc")).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		CGRect{Size: CGSize{Width: noticeWidth + 2*noticeMargin, Height: 100}}, uint64(128), uint64(2), false)
	noticeHUD.Send(sel("setReleasedWhenClosed:"), false)
	noticeHUD.Send(sel("setOpaque:"), false)
	noticeHUD.Send(sel("setBackgroundColor:"), objc.ID(classNSColor).Send(sel("clearColor")))
	noticeHUD.Send(sel("setHasShadow:"), false)
	noticeHUD.Send(sel("setHidesOnDeactivate:"), false)
	noticeHUD.Send(sel("setLevel:"), int64(25))
	noticeHUD.Send(sel("setCollectionBehavior:"), uint64(1|256))
	root := objc.ID(noticeHUDRootClass).Send(sel("new"))
	noticeHUD.Send(sel("setContentView:"), root)
	root.Send(sel("release"))
	noticeHUDHost = newNoticeHost(root, noticeMargin)
	positionNoticeHUD()
	return noticeHUDHost
}

func positionNoticeHUD() {
	if noticeHUD == 0 {
		return
	}
	screen := noticeHUDScreen
	if screen == 0 {
		screen = noticeScreenAtPointer()
		noticeHUDScreen = screen
		if screen != 0 {
			screen.Send(sel("retain"))
		}
	}
	if screen == 0 {
		return
	}
	visible := objc.Send[CGRect](screen, sel("visibleFrame"))
	frame := objc.Send[CGRect](noticeHUD, sel("frame"))
	frame.Origin.X = visible.Origin.X + (visible.Size.Width-frame.Size.Width)/2
	frame.Origin.Y = visible.Origin.Y + visible.Size.Height - frame.Size.Height - 24
	noticeHUD.Send(sel("setFrame:display:"), frame, true)
}

func resetNoticeHUDScreen() {
	if noticeHUDScreen != 0 {
		noticeHUDScreen.Send(sel("release"))
		noticeHUDScreen = 0
	}
}

func noticeScreenAtPointer() objc.ID {
	point := objc.Send[CGPoint](objc.ID(class("NSEvent")), sel("mouseLocation"))
	screens := objc.ID(class("NSScreen")).Send(sel("screens"))
	for index := uint(0); index < objc.Send[uint](screens, sel("count")); index++ {
		screen := screens.Send(sel("objectAtIndex:"), index)
		if pointInRect(point, objc.Send[CGRect](screen, sel("frame"))) {
			return screen
		}
	}
	return objc.ID(class("NSScreen")).Send(sel("mainScreen"))
}

func noticeMotion(status toast.Status) float64 {
	if status == toast.Ending {
		return 0
	}
	return 1
}
