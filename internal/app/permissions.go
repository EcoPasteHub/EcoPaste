package app

import (
	"time"

	"github.com/EcoPasteHub/EcoPaste/internal/i18n"
	"github.com/EcoPasteHub/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const permissionRefreshDelay = 80 * time.Millisecond

type permissionBackend struct {
	check        func(core.Permission, func(core.PermissionStatus))
	request      func(core.Permission, func(core.PermissionStatus))
	openSettings func(core.Permission, func(bool))
	guide        func(core.Permission, func(core.PermissionStatus)) func()
}

type permissionAction struct {
	permission core.Permission
	callbacks  []func(error)
	stop       func()
}

// permissionManager owns only the app's two permission flows. NSGo owns the
// system APIs and the guide; passive refreshes never ask for permission.
type permissionManager struct {
	cx          *core.Scope
	backend     permissionBackend
	publish     func(macos.PermissionState) bool
	changed     func()
	closed      bool
	generation  uint64
	stopRefresh func() bool
	action      *permissionAction
}

func newPermissionManager(cx *core.Scope, changed func()) *permissionManager {
	m := &permissionManager{
		cx: cx, publish: macos.SetPermissionState, changed: changed,
		backend: permissionBackend{
			check: cx.PermissionStatus, request: cx.RequestPermission,
			openSettings: cx.OpenPermissionSettings,
			guide: func(p core.Permission, done func(core.PermissionStatus)) func() {
				return desktop.GuidePermission(cx, p, desktop.GuideOptions{Name: "EcoPaste"}, done)
			},
		},
	}
	cx.Cleanup(m.Close)
	m.Refresh()
	return m
}

// Refresh may be called by AppKit notifications on any goroutine. A new refresh
// invalidates both pending answers so the UI never publishes a mixed snapshot.
func (m *permissionManager) Refresh() {
	if m == nil {
		return
	}
	m.cx.Post(func() {
		if m.closed {
			return
		}
		m.generation++
		generation := m.generation
		if m.stopRefresh != nil {
			m.stopRefresh()
		}
		m.stopRefresh = m.cx.AfterFunc(permissionRefreshDelay, func() {
			m.stopRefresh = nil
			m.refresh(generation)
		})
	})
}

func (m *permissionManager) refresh(generation uint64) {
	state := macos.PermissionState{
		Accessibility: core.PermissionUnknown, FullDiskAccess: core.PermissionUnknown,
	}
	var answered [2]bool
	answer := func(index int, status core.PermissionStatus) {
		if m.closed || generation != m.generation || answered[index] {
			return
		}
		answered[index] = true
		if index == 0 {
			state.Accessibility = status
		} else {
			state.FullDiskAccess = status
		}
		if answered[0] && answered[1] && m.publish(state) && m.changed != nil {
			m.changed()
		}
	}
	m.backend.check(core.PermissionAccessibility, func(s core.PermissionStatus) { answer(0, s) })
	m.backend.check(core.PermissionFullDiskAccess, func(s core.PermissionStatus) { answer(1, s) })
}

// RequestPermission runs only after a user invokes an action that needs access.
// Duplicate actions share one flow, and another permission ends the prior guide.
func (m *permissionManager) RequestPermission(p core.Permission, done func(error)) {
	if m == nil {
		answerPermissionAction(done, i18n.Error(i18n.ErrorPermissionUnavailable))
		return
	}
	m.cx.Post(func() {
		if m.closed {
			return
		}
		if p != core.PermissionAccessibility && p != core.PermissionFullDiskAccess {
			answerPermissionAction(done, i18n.Error(i18n.ErrorPermissionUnavailable))
			return
		}
		if m.action != nil && m.action.permission == p {
			m.action.callbacks = append(m.action.callbacks, done)
			return
		}
		if m.action != nil {
			m.finish(m.action, nil)
			if m.closed {
				return
			}
		}
		action := &permissionAction{permission: p, callbacks: []func(error){done}}
		m.action = action
		m.backend.request(p, func(status core.PermissionStatus) {
			if !m.current(action) {
				return
			}
			if status == core.PermissionUnavailable {
				m.complete(action, status)
				return
			}
			m.openSettings(action, status)
		})
	})
}

func (m *permissionManager) openSettings(action *permissionAction, status core.PermissionStatus) {
	m.backend.openSettings(action.permission, func(opened bool) {
		if !m.current(action) {
			return
		}
		if !opened {
			m.Refresh()
			m.finish(action, i18n.Error(i18n.ErrorPermissionSettings))
			return
		}
		if status.Allowed() {
			m.complete(action, status)
			return
		}
		stop := m.backend.guide(action.permission, func(status core.PermissionStatus) {
			if m.current(action) {
				m.complete(action, status)
			}
		})
		// An unsupported or already granted guide may answer synchronously.
		if m.current(action) {
			action.stop = stop
		} else if stop != nil {
			stop()
		}
	})
}

func (m *permissionManager) current(action *permissionAction) bool {
	return !m.closed && m.action == action
}

func (m *permissionManager) complete(action *permissionAction, status core.PermissionStatus) {
	m.Refresh()
	var err error
	if status == core.PermissionUnavailable {
		err = i18n.Error(i18n.ErrorPermissionUnavailable)
	}
	m.finish(action, err)
}

func (m *permissionManager) finish(action *permissionAction, err error) {
	if !m.current(action) {
		return
	}
	m.action = nil
	if action.stop != nil {
		action.stop()
		action.stop = nil
	}
	for _, done := range action.callbacks {
		answerPermissionAction(done, err)
	}
	action.callbacks = nil
}

// Close runs on the NSGo graph goroutine, as OnQuit and owner cleanup do.
func (m *permissionManager) Close() {
	if m == nil || m.closed {
		return
	}
	m.closed = true
	m.generation++
	if m.stopRefresh != nil {
		m.stopRefresh()
		m.stopRefresh = nil
	}
	if action := m.action; action != nil {
		m.action = nil
		action.callbacks = nil
		if action.stop != nil {
			action.stop()
			action.stop = nil
		}
	}
	m.changed = nil
}

func answerPermissionAction(done func(error), err error) {
	if done != nil {
		done(err)
	}
}

func (m *historyModel) RequestPermission(p core.Permission, done func(error)) {
	m.permissions.RequestPermission(p, done)
}

func (m *settingsModel) RequestPermission(p core.Permission, done func(error)) {
	m.permissions.RequestPermission(p, done)
}
