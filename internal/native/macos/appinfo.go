//go:build darwin

package macos

import (
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

// SourceURL is EcoPaste's public source repository.
const SourceURL = "https://github.com/EcoPasteHub/EcoPaste"

// IssuesURL is EcoPaste's public issue tracker.
const IssuesURL = SourceURL + "/issues"

// AppVersion is the bundle's short version, empty where the app runs
// without an Info.plist.
func AppVersion() string {
	var version string
	apple.WithAutoreleasePool(func() {
		bundle := objc.ID(class("NSBundle")).Send(sel("mainBundle"))
		info := bundle.Send(sel("infoDictionary"))
		if info != 0 {
			version = goString(info.Send(sel("objectForKey:"), nsString("CFBundleShortVersionString")))
		}
	})
	return version
}
