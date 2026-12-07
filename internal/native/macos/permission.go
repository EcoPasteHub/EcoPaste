//go:build darwin

package macos

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	accessibilitySettingsURL  = "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"
	fullDiskAccessSettingsURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"
)

var (
	accessibilityCheckOnce sync.Once
	axIsProcessTrusted     func() bool
	permissionGrants       = permissionCache{detect: func() permissionState {
		return permissionState{
			accessibility:  detectAccessibility(),
			fullDiskAccess: detectFullDiskAccess(),
		}
	}}
)

type permissionState struct {
	accessibility  bool
	fullDiskAccess bool
}

type permissionCache struct {
	mu          sync.Mutex
	initialized bool
	state       permissionState
	detect      func() permissionState
}

func (c *permissionCache) current() permissionState {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.initialized {
		c.refreshLocked()
	}
	return c.state
}

func (c *permissionCache) refresh() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.refreshLocked()
}

func (c *permissionCache) refreshLocked() bool {
	previous := c.state
	c.state = c.detect()
	c.initialized = true
	return previous != c.state
}

// AccessibilityGranted returns the shared cached grant used by automatic paste.
func AccessibilityGranted() bool {
	return permissionGrants.current().accessibility
}

// FullDiskAccessGranted returns the shared cached grant used by file previews.
func FullDiskAccessGranted() bool {
	return permissionGrants.current().fullDiskAccess
}

func detectAccessibility() bool {
	accessibilityCheckOnce.Do(func() {
		services, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices",
			purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&axIsProcessTrusted, services, "AXIsProcessTrusted")
	})
	return axIsProcessTrusted != nil && axIsProcessTrusted()
}

// A readable TCC database provides the existing full-disk-access capability probe.
func detectFullDiskAccess() bool {
	paths := []string{"/Library/Application Support/com.apple.TCC/TCC.db"}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, "Library/Application Support/com.apple.TCC/TCC.db"))
	}
	return fullDiskAccessGranted(paths, probeReadable)
}

func fullDiskAccessGranted(paths []string, probe func(string) error) bool {
	for _, path := range paths {
		if probe(path) == nil {
			return true
		}
	}
	return false
}

func probeReadable(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	return file.Close()
}

// OpenAccessibilitySettings opens the privacy pane for accessibility.
func OpenAccessibilitySettings() {
	openSettingsURL(accessibilitySettingsURL)
}

// OpenFullDiskAccessSettings opens the privacy pane for full disk access.
func OpenFullDiskAccessSettings() {
	openSettingsURL(fullDiskAccessSettingsURL)
}

func openSettingsURL(raw string) {
	workspace := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace"))
	url := objc.ID(class("NSURL")).Send(sel("URLWithString:"), nsString(raw))
	workspace.Send(sel("openURL:"), url)
}
