//go:build darwin

package macos

import (
	"sync"
	"testing"

	"github.com/ebitengine/purego/objc"
)

var (
	permissionTestApplicationsOnce sync.Once
	permissionSettingsTestClass    objc.Class
	permissionOtherTestClass       objc.Class
)

func permissionTestApplications() (objc.ID, objc.ID) {
	permissionTestApplicationsOnce.Do(func() {
		var err error
		permissionSettingsTestClass, err = objc.RegisterClass("EcoPastePermissionSettingsTestApplication", class("NSObject"), nil, nil,
			[]objc.MethodDef{{Cmd: sel("bundleIdentifier"), Fn: func(objc.ID, objc.SEL) objc.ID {
				return nsString(systemSettingsBundleID)
			}}})
		if err != nil {
			panic(err)
		}
		permissionOtherTestClass, err = objc.RegisterClass("EcoPastePermissionOtherTestApplication", class("NSObject"), nil, nil,
			[]objc.MethodDef{{Cmd: sel("bundleIdentifier"), Fn: func(objc.ID, objc.SEL) objc.ID {
				return nsString("com.example.other")
			}}})
		if err != nil {
			panic(err)
		}
	})
	return objc.ID(permissionSettingsTestClass).Send(sel("new")), objc.ID(permissionOtherTestClass).Send(sel("new"))
}

func postPermissionApplicationNotification(center objc.ID, name string, application objc.ID) {
	info := objc.ID(class("NSDictionary")).Send(sel("dictionaryWithObject:forKey:"), application, nsString("NSWorkspaceApplicationKey"))
	workspace := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace"))
	center.Send(sel("postNotificationName:object:userInfo:"), nsString(name), workspace, info)
}

func TestPermissionObserverRefreshesAfterSettingsVisits(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		settings, other := permissionTestApplications()
		defer settings.Send(sel("release"))
		defer other.Send(sel("release"))
		var grants permissionState
		checks, changes := 0, 0
		cache := permissionCache{detect: func() permissionState {
			checks++
			return grants
		}}
		observer := observePermissions(&cache, func() { changes++ })
		defer observer.close()
		// The host's frontmost app must not affect this synthetic lifecycle.
		observer.settingsActive, observer.pending = false, false
		center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
		workspaceCenter := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace")).Send(sel("notificationCenter"))
		postWindow := func(name string) {
			center.Send(sel("postNotificationName:object:"), nsString(name), objc.ID(0))
		}
		assertCounts := func(stage string, wantChecks, wantChanges int) {
			t.Helper()
			if checks != wantChecks || changes != wantChanges {
				t.Errorf("%s: checks=%d changes=%d, want checks=%d changes=%d", stage, checks, changes, wantChecks, wantChanges)
			}
		}
		assertCounts("initialization", 1, 0)

		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidActivateApplicationNotification", other)
		postWindow(windowDidBecomeKey)
		assertCounts("other application", 1, 0)
		if observer.pending || observer.settingsActive {
			t.Error("unrelated application marked permission state dirty")
		}
		postPermissionApplicationNotification(center, "NSWorkspaceDidActivateApplicationNotification", settings)
		postWindow(windowDidBecomeKey)
		assertCounts("wrong notification center", 1, 0)

		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidActivateApplicationNotification", settings)
		if !observer.pending || !observer.settingsActive {
			t.Error("System Settings activation did not mark permission state dirty")
		}
		grants.accessibility = true
		postWindow("NSApplicationDidBecomeActiveNotification")
		assertCounts("accessibility grant", 2, 1)
		if got := cache.current(); got != grants {
			t.Errorf("cached accessibility grant = %+v, want %+v", got, grants)
		}
		postWindow(windowDidBecomeKey)
		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidDeactivateApplicationNotification", settings)
		assertCounts("duplicate return notifications", 2, 1)
		if observer.pending || observer.settingsActive {
			t.Error("System Settings deactivation did not consume pending refresh")
		}

		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidActivateApplicationNotification", settings)
		grants.fullDiskAccess = true
		postWindow(windowDidBecomeKey)
		assertCounts("nonactivating panel return", 3, 2)
		if !observer.settingsActive || observer.pending {
			t.Error("panel return lost the active Settings application or retained dirty state")
		}
		postWindow(windowDidResignKey)
		if !observer.pending {
			t.Error("returning focus to active System Settings did not mark state dirty")
		}
		grants = permissionState{}
		postWindow(windowDidBecomeKey)
		assertCounts("repeated panel return and permission revocation", 4, 3)
		if got := cache.current(); got != grants {
			t.Errorf("cached revoked grants = %+v, want %+v", got, grants)
		}
		postWindow("NSApplicationDidBecomeActiveNotification")
		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidDeactivateApplicationNotification", settings)
		assertCounts("duplicate nonactivating return notifications", 4, 3)

		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidActivateApplicationNotification", settings)
		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidDeactivateApplicationNotification", settings)
		assertCounts("unchanged permission refresh", 5, 3)
		postWindow(windowDidResignKey)
		postWindow(windowDidBecomeKey)
		assertCounts("focus outside System Settings", 5, 3)

		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidActivateApplicationNotification", settings)
		grants.fullDiskAccess = true
		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidDeactivateApplicationNotification", settings)
		assertCounts("grant while returning to another application", 6, 4)
		if got := cache.current(); got != grants {
			t.Errorf("cached full disk grant = %+v, want %+v", got, grants)
		}
		postWindow("NSApplicationDidBecomeActiveNotification")
		postWindow(windowDidBecomeKey)
		assertCounts("later EcoPaste focus", 6, 4)
	})
}

func TestPermissionObserverCloseRemovesNotificationHandlers(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		settings, other := permissionTestApplications()
		defer settings.Send(sel("release"))
		defer other.Send(sel("release"))
		checks, changes := 0, 0
		cache := permissionCache{detect: func() permissionState {
			checks++
			return permissionState{accessibility: checks > 1}
		}}
		observer := observePermissions(&cache, func() { changes++ })
		observer.pending = true
		target := observer.target
		observer.close()
		observer.close()
		if observer.target != 0 || observer.changed != nil || permissionObservers[target] != nil {
			t.Error("closing observer retained its target, callback, or registration")
		}
		center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
		center.Send(sel("postNotificationName:object:"), nsString("NSApplicationDidBecomeActiveNotification"), objc.ID(0))
		center.Send(sel("postNotificationName:object:"), nsString(windowDidBecomeKey), objc.ID(0))
		center.Send(sel("postNotificationName:object:"), nsString(windowDidResignKey), objc.ID(0))
		workspaceCenter := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace")).Send(sel("notificationCenter"))
		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidActivateApplicationNotification", settings)
		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidDeactivateApplicationNotification", settings)
		if checks != 1 || changes != 0 {
			t.Errorf("closed observer still refreshed: checks=%d changes=%d", checks, changes)
		}
	})
}
