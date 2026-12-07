//go:build darwin

package macos

import (
	"slices"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

func noticeKeyViewsAfter(start objc.ID) []objc.ID {
	seen := map[objc.ID]bool{start: true}
	var views []objc.ID
	for next := start.Send(sel("nextValidKeyView")); next != 0 && !seen[next]; next = next.Send(sel("nextValidKeyView")) {
		seen[next] = true
		views = append(views, next)
	}
	return views
}

func noticeKeyboardField(owner objc.ID) objc.ID {
	field := objc.ID(class("NSSearchField")).Send(sel("new"))
	setFrame(field, 20, 380, 200, 24)
	owner.Send(sel("addSubview:"), field)
	field.Send(sel("release"))
	return field
}

func TestNoticeKeyboardLoopTracksDynamicActionsAndLoading(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, window objc.ID) {
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		keyBefore := app.Send(sel("keyWindow"))
		if objc.Send[bool](window, sel("autorecalculatesKeyViewLoop")) {
			t.Error("fixture no longer represents NSGo's manually calculated panel key loop")
			return
		}
		field := noticeKeyboardField(host.owner)
		window.Send(sel("recalculateKeyViewLoop"))
		action := NewNoticeAction("Synthetic destination", func() {})
		handle := host.show(Notice{Title: "Synthetic next step", Duration: -1, Action: action}, time.Now())
		card := host.cards[handle.id]
		button := card.actionButton
		assertViews := func(want ...objc.ID) {
			t.Helper()
			if got := noticeKeyViewsAfter(field); !slices.Equal(got, want) {
				t.Errorf("native key loop after search = %v, want %v", got, want)
			}
		}
		assertViews(button, card.closeButton)
		window.Send(sel("selectKeyViewFollowingView:"), field)
		if window.Send(sel("firstResponder")) != button {
			t.Error("native keyboard navigation could not enter the new action")
		}
		handle.Update(Notice{Title: "No next step", Duration: -1})
		assertViews(card.closeButton)
		if window.Send(sel("firstResponder")) == button {
			t.Error("hidden action retained keyboard focus")
		}
		handle.Update(Notice{Kind: NoticeLoading, Title: "Synthetic operation", Action: action})
		assertViews()
		handle.Update(Notice{Kind: NoticeSuccess, Title: "Synthetic completion", Duration: -1, Action: action})
		assertViews(button, card.closeButton)
		window.Send(sel("makeFirstResponder:"), field)
		handle.Dismiss()
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("dismissed action did not finish removal")
			return
		}
		assertViews()
		host.show(Notice{Title: "Another synthetic next step", Duration: -1, Action: action}, time.Now())
		host.close(false)
		assertViews()
		if app.Send(sel("keyWindow")) != keyBefore || objc.Send[bool](window, sel("autorecalculatesKeyViewLoop")) {
			t.Error("key-loop refresh activated its window or changed its navigation policy")
		}
	})
}

func TestNoticeKeyboardLoopRefreshesWhenDetachedHostIsShown(t *testing.T) {
	withNoticePanelTimerHost(t, func(_ *noticeHost, window objc.ID) {
		window.Send(sel("orderOut:"), objc.ID(0))
		owner := objc.ID(class("NSView")).Send(sel("new"))
		setFrame(owner, 0, 0, 400, 440)
		defer owner.Send(sel("release"))
		field := noticeKeyboardField(owner)
		host := newNoticeHost(owner, 38)
		defer host.close(false)
		handle := host.show(Notice{Title: "Synthetic detached next step", Duration: -1,
			Action: NewNoticeAction("Synthetic destination", func() {})}, time.Now())
		card := host.cards[handle.id]
		if host.window() != 0 || card.actionButton.Send(sel("nextValidKeyView")) != 0 {
			t.Error("detached fixture already has a window or key loop")
			return
		}
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		keyBefore := app.Send(sel("keyWindow"))
		window.Send(sel("setContentView:"), owner)
		window.Send(sel("orderFront:"), objc.ID(0))
		if !waitNoticeRunLoop("", time.Second, func() bool {
			return field.Send(sel("nextValidKeyView")) == card.actionButton
		}) {
			t.Error("showing the attached host did not integrate its existing action into keyboard navigation")
		}
		if app.Send(sel("keyWindow")) != keyBefore {
			t.Error("attaching its action took keyboard focus")
		}
	})
}

func TestNoticeKeyboardLoopPreservesAutomaticWindowPolicyAndFocus(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, window objc.ID) {
		// NSGo enables automatic key loops for ordinary windows, including settings.
		window.Send(sel("setAutorecalculatesKeyViewLoop:"), true)
		field := noticeKeyboardField(host.owner)
		window.Send(sel("makeFirstResponder:"), field)
		responder := window.Send(sel("firstResponder"))
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		keyBefore := app.Send(sel("keyWindow"))
		handle := host.show(Notice{Title: "Synthetic settings next step", Duration: -1,
			Action: NewNoticeAction("Synthetic destination", func() {})}, time.Now())
		handle.Update(Notice{Kind: NoticeLoading, Title: "Synthetic operation"})
		if !objc.Send[bool](window, sel("autorecalculatesKeyViewLoop")) ||
			window.Send(sel("firstResponder")) != responder || app.Send(sel("keyWindow")) != keyBefore {
			t.Error("action updates changed automatic navigation policy or the user's focus")
		}
	})
}

func TestNoticeKeyboardHUDDoesNotCreateNavigationOrTakeFocus(t *testing.T) {
	withNoticeLiveTimerHost(t, func(host *noticeHost) {
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		keyBefore := app.Send(sel("keyWindow"))
		handle := host.show(Notice{Title: "Synthetic nonactivating next step", Duration: -1,
			Action: NewNoticeAction("Synthetic destination", func() {})}, time.Now())
		card := host.cards[handle.id]
		if card.actionButton.Send(sel("nextValidKeyView")) != 0 || card.closeButton.Send(sel("nextValidKeyView")) != 0 ||
			app.Send(sel("keyWindow")) != keyBefore || objc.Send[bool](host.window(), sel("canBecomeKeyWindow")) {
			t.Error("HUD navigation gained keyboard stops or took focus")
		}
	})
}
