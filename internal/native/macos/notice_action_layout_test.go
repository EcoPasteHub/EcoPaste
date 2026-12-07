//go:build darwin

package macos

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

func TestNoticeActionLayoutReservesSpaceAndKeepsPlainLayout(t *testing.T) {
	action := NewNoticeAction("Open the next step", func() {})
	for _, width := range []float64{320, 400, 480} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			withNoticeHost(t, width, 440, 38, func(host *noticeHost) {
				notice := Notice{ID: "layout", Kind: NoticeError, Title: strings.Repeat("操作未完成", 12),
					Message: strings.Repeat("Review the permissions and retry. ", 24)}
				handle := host.show(notice, time.Now())
				card := host.cards[handle.id]
				plainTitle := objc.Send[CGRect](card.title, sel("frame"))
				if !objc.Send[bool](card.actionButton, sel("isHidden")) {
					t.Error("ordinary notice shows an action")
				}
				notice.Action = action
				host.show(notice, time.Now())
				handle = host.show(notice, time.Now())
				record := noticeEntry(t, host, handle.id).Value
				if height := measuredNoticeHeight(record, card.frame.Size.Width); height != card.frame.Size.Height {
					t.Errorf("measured and rendered action heights differ: %v != %v", height, card.frame.Size.Height)
				}
				button := objc.Send[CGRect](card.actionButton, sel("frame"))
				close := objc.Send[CGRect](card.closeButton, sel("frame"))
				count := objc.Send[CGRect](card.count, sel("frame"))
				for _, label := range []objc.ID{card.title, card.message} {
					frame := objc.Send[CGRect](label, sel("frame"))
					if frame.Origin.X+frame.Size.Width > count.Origin.X || frame.Origin.Y < 0 {
						t.Errorf("action text overlaps its trailing controls: %+v / %+v", frame, count)
					}
				}
				if count.Origin.X+count.Size.Width > button.Origin.X || button.Origin.X+button.Size.Width > close.Origin.X ||
					button.Origin.Y < 0 || button.Origin.Y+button.Size.Height > card.frame.Size.Height {
					t.Errorf("action controls overlap or escape the card: count=%+v action=%+v close=%+v", count, button, close)
				}
				if label := goString(card.actionButton.Send(sel("accessibilityLabel"))); label != action.label {
					t.Errorf("arrow lost its accessible name: %q", label)
				}
				if goString(card.actionButton.Send(sel("toolTip"))) != action.label {
					t.Error("arrow lost its descriptive tooltip")
				}
				notice.Action = nil
				handle.Update(notice)
				if got := objc.Send[CGRect](card.title, sel("frame")); got != plainTitle {
					t.Errorf("removing action changed ordinary layout: %+v != %+v", got, plainTitle)
				}
			})
		})
	}
}

func TestNoticeActionNudgeIsFiniteAndDoesNotMoveHitTarget(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		handle := host.show(Notice{Title: "Next step", Duration: -1,
			Action: NewNoticeAction("Continue", func() {})}, time.Now())
		card := host.cards[handle.id]
		button := card.actionButton
		// The fixture runs a queued main-thread job rather than NSApplication's
		// normal event dispatch, so submit its pending compositor transaction.
		objc.ID(class("CATransaction")).Send(sel("flush"))
		frame := objc.Send[CGRect](button, sel("frame"))
		layer := button.Send(sel("layer"))
		animation := layer.Send(sel("animationForKey:"), nsString(noticeActionAnimationKey))
		if animation == 0 {
			t.Error("visible action has no native motion hint")
			return
		}
		if count := objc.Send[float32](animation, sel("repeatCount")); count != 2 ||
			!objc.Send[bool](animation, sel("autoreverses")) || objc.Send[float64](animation, sel("duration")) != 0.55 {
			t.Error("action animation is not the finite, restrained hint")
		}
		if !waitNoticeRunLoop("", 3*time.Second, func() bool {
			// Observe compositor progress: this fixture does not dispatch normal
			// NSApplication events that would synchronize idle CA transactions.
			layer.Send(sel("presentationLayer"))
			return layer.Send(sel("animationForKey:"), nsString(noticeActionAnimationKey)) == 0
		}) {
			t.Error("action animation did not stop after its finite repetitions")
		}
		host.sync(time.Now())
		if layer.Send(sel("animationForKey:"), nsString(noticeActionAnimationKey)) != 0 ||
			objc.Send[CGRect](button, sel("frame")) != frame {
			t.Error("idle sync restarted the hint or moved the model hit target")
		}
		if noticeTimer != 0 {
			t.Error("sticky action retained an idle lifecycle timer")
		}
	})
}

func TestNoticeActionNudgeRespectsReducedMotionAndHiding(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, window objc.ID) {
		handle := host.show(Notice{Title: "Next step", Duration: -1,
			Action: NewNoticeAction("Continue", func() {})}, time.Now())
		card := host.cards[handle.id]
		layer := card.actionButton.Send(sel("layer"))
		withNoticeMotionPreference(t, true, func() {
			host.visibilityChanged(time.Now())
			if layer.Send(sel("animationForKey:"), nsString(noticeActionAnimationKey)) != 0 {
				t.Error("reduced motion retained the arrow animation")
			}
			handle.Update(Notice{Title: "Another next step", Duration: -1,
				Action: NewNoticeAction("Continue", func() {})})
			if layer.Send(sel("animationForKey:"), nsString(noticeActionAnimationKey)) != 0 {
				t.Error("new action ignored reduced motion")
			}
		})
		host.sync(time.Now())
		window.Send(sel("orderOut:"), objc.ID(0))
		host.visibilityChanged(time.Now())
		if layer.Send(sel("animationForKey:"), nsString(noticeActionAnimationKey)) != 0 {
			t.Error("hidden owner retained its arrow animation")
		}
	})
}

func TestNoticeActionRemovalClearsStoredFocusAndHover(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, window objc.ID) {
		handle := host.show(Notice{Title: "Next step", Duration: -1,
			Action: NewNoticeAction("Continue", func() {})}, time.Now())
		card := host.cards[handle.id]
		if !objc.Send[bool](window, sel("makeFirstResponder:"), card.actionButton) {
			t.Error("native action cannot receive keyboard focus")
			return
		}
		if host.controlFocused() {
			t.Error("inactive action responder pauses a non-key panel")
		}
		hover := iconButtonHovers[card.actionButton]
		hover.setTarget(1)
		handle.Update(Notice{Title: "No further step", Duration: time.Second})
		if window.Send(sel("firstResponder")) == card.actionButton || hover.held || hover.value != 0 {
			t.Error("removed action retained keyboard focus or hover animation")
		}
		if !waitNoticeRunLoop("", 2*time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("removing the action left its terminal notice alive")
		}
	})
}
