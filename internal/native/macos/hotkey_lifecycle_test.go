//go:build darwin

package macos

import (
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestHotKeyManagerCloseReleasesOnlyOwnedRegistrations(t *testing.T) {
	onMain(func() {
		const ownedID = ^uint32(0)
		const otherID = ownedID - 1
		const ownedRef = uintptr(12345)
		previous := unregisterEventHotKeyFunc
		var released []uintptr
		unregisterEventHotKeyFunc = func(ref uintptr) int32 {
			released = append(released, ref)
			return 0
		}
		defer func() { unregisterEventHotKeyFunc = previous }()
		carbonHotKeyMu.Lock()
		carbonHotKeyCallbacks[ownedID] = func() {}
		carbonHotKeyCallbacks[otherID] = func() {}
		carbonHotKeyMu.Unlock()
		defer func() {
			carbonHotKeyMu.Lock()
			delete(carbonHotKeyCallbacks, ownedID)
			delete(carbonHotKeyCallbacks, otherID)
			carbonHotKeyMu.Unlock()
		}()

		manager := &HotKeyManager{
			bound:  map[string]hotKeyRegistration{"synthetic": {ref: ownedRef, id: ownedID}},
			errors: map[string]error{"synthetic": errors.New("synthetic registration error")},
		}
		manager.Close()
		manager.Close()
		if !slices.Equal(released, []uintptr{ownedRef}) || len(manager.bound) != 0 || manager.HasErrors() {
			t.Errorf("closed manager: released=%v, bound=%v, errors=%v", released, manager.bound, manager.errors)
		}
		carbonHotKeyMu.Lock()
		owned := carbonHotKeyCallbacks[ownedID]
		other := carbonHotKeyCallbacks[otherID]
		carbonHotKeyMu.Unlock()
		if owned != nil || other == nil {
			t.Error("close removed an unrelated callback or retained its own callback")
		}
	})
}

func TestHotKeyManagerCloseDoesNotWaitForQueuedSet(t *testing.T) {
	onMain(func() {
		manager := NewHotKeyManager()
		previous := runOnMain
		queued := make(chan struct{})
		released := make(chan struct{})
		var releaseOnce sync.Once
		release := func() { releaseOnce.Do(func() { close(released) }) }
		runOnMain = func(fn func()) {
			close(queued)
			<-released
			// The manager is already closed, so its delayed work must not
			// reach Carbon or any other main-thread-only native call.
			fn()
		}
		defer func() { runOnMain = previous }()
		defer release()
		finished := make(chan error, 1)
		go func() {
			finished <- manager.Set([]HotKeyBinding{{Key: "invalid-key", Action: func() {}}})
		}()
		<-queued
		var blocked atomic.Bool
		watchdog := time.AfterFunc(500*time.Millisecond, func() {
			blocked.Store(true)
			release()
		})
		manager.Close()
		watchdog.Stop()
		release()
		if err := <-finished; err != nil {
			t.Errorf("closed manager executed a queued binding request: %v", err)
		}
		if blocked.Load() {
			t.Error("main-thread close waited for a worker queued on that thread")
		}
		if manager.HasErrors() || len(manager.bound) != 0 {
			t.Error("a delayed Set revived closed manager state")
		}
		if err := manager.Set([]HotKeyBinding{{Key: "another-invalid-key", Action: func() {}}}); err != nil {
			t.Errorf("closed manager accepted another request: %v", err)
		}
		if manager.HasErrors() || len(manager.bound) != 0 {
			t.Error("a later Set revived closed manager state")
		}
	})
}
