//go:build darwin

package macos

import (
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

func TestNativeMetadataPoolsCopyValuesBeforeDraining(t *testing.T) {
	for _, test := range []struct {
		name        string
		class       string
		getter      string
		classMethod bool
		read        func() string
		want        string
	}{
		{name: "frontmost application", class: "NSWorkspace", getter: "frontmostApplication",
			read: func() string {
				app := FrontmostApp()
				return app.BundleID + "/" + app.Name
			}, want: "com.example.ecopaste.pool-test/Pool Test 应用"},
		{name: "bundle version", class: "NSBundle", getter: "mainBundle", classMethod: true,
			read: AppVersion, want: "2.0.0-pool-test"},
		{name: "preferred language", class: "NSUserDefaults", getter: "standardUserDefaults", classMethod: true,
			read: PreferredLanguage, want: "en-US"},
	} {
		t.Run(test.name, func(t *testing.T) {
			apple.WithAutoreleasePool(func() {
				fixture := newAutoreleaseFixture(t, false)
				defer fixture.object.Send(sel("release"))
				var temporary *autoreleaseFixture
				withNativeGetter(t, class(test.class), test.getter, test.classMethod,
					func(objc.ID, objc.SEL) objc.ID {
						temporary = newAutoreleaseFixture(t, true)
						return fixture.object
					}, func() {
						got := test.read()
						assertAutoreleaseDrained(t, temporary)
						if got != test.want {
							t.Errorf("metadata = %q, want %q", got, test.want)
						}
					})
			})
		})
	}
}

func TestFrontmostAppPoolPreservesMissingApplication(t *testing.T) {
	apple.WithAutoreleasePool(func() {
		var temporary *autoreleaseFixture
		fixture := newAutoreleaseFixture(t, false)
		fixture.object.Send(sel("release"))
		withNativeGetter(t, class("NSWorkspace"), "frontmostApplication", false,
			func(objc.ID, objc.SEL) objc.ID {
				temporary = newAutoreleaseFixture(t, true)
				return 0
			}, func() {
				if got := FrontmostApp(); got != (AppInfo{}) {
					t.Errorf("missing application = %+v", got)
				}
				assertAutoreleaseDrained(t, temporary)
			})
	})
}

func TestCopySoundPoolPreservesCachedSound(t *testing.T) {
	apple.WithAutoreleasePool(func() {
		cached := newAutoreleaseFixture(t, false)
		defer cached.object.Send(sel("release"))
		var temporary *autoreleaseFixture
		withNativeGetter(t, class("NSSound"), "soundNamed:", true,
			func(_ objc.ID, _ objc.SEL, name objc.ID) objc.ID {
				if got := goString(name); got != copySoundName {
					t.Errorf("sound name = %q, want %q", got, copySoundName)
				}
				temporary = newAutoreleaseFixture(t, true)
				return cached.object
			}, func() {
				PlayCopySound()
				assertAutoreleaseDrained(t, temporary)
				if got := cached.soundActions.Load(); got != 2 {
					t.Errorf("cached sound actions = %d, want stop then play", got)
				}
				if cached.drained.Load() {
					t.Error("pool released the sound cache's owned object")
				}
			})
	})
}
