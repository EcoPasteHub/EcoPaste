//go:build darwin

package macos

import (
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

func newPanelNavLayoutFixture() (*panelNav, func()) {
	nav := &panelNav{
		effect: objc.ID(class("NSView")).Send(sel("new")),
		tint:   objc.ID(class("NSView")).Send(sel("new")),
		plus:   objc.ID(class("NSButton")).Send(sel("new")),
	}
	for range panelNavFilters {
		nav.capsules = append(nav.capsules, objc.ID(class("NSButton")).Send(sel("new")))
	}
	return nav, func() {
		for _, capsule := range nav.capsules {
			capsule.Send(sel("release"))
		}
		nav.plus.Send(sel("release"))
		nav.tint.Send(sel("release"))
		nav.effect.Send(sel("release"))
	}
}

func referencePanelNavWidth(label string, pad float64) float64 {
	return pad*2 + panelNavDotSize + panelNavDotLabelGap + textWidth(label, panelNavTitleSize) + 1
}

func TestPanelNavLayoutMatchesReference(t *testing.T) {
	previous := i18n.Current()
	defer i18n.SetLanguage(string(previous))
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavLayoutFixture()
		defer close()
		for _, language := range []i18n.Language{i18n.LanguageZhCN, i18n.LanguageEnUS, i18n.LanguageZhCN} {
			i18n.SetLanguage(string(language))
			nav.refreshLanguage()
			labels := panelNavLabels()
			if want := referencePanelNavLabels(); !slices.Equal(labels, want) {
				t.Errorf("%s: labels = %v, want %v", language, labels, want)
			}
			threshold := panelNavPadding + panelNavPaddingEnd + panelNavActionSize
			for _, label := range labels {
				threshold += referencePanelNavWidth(label, panelNavCapsulePad) + panelNavCapsuleGap
			}
			for _, width := range []float64{320, 420, 600, threshold - 0.01, threshold, threshold + 0.01} {
				nav.width = width
				nav.layout()
				pad, gap := panelNavCapsulePad, panelNavCapsuleGap
				if threshold > width {
					pad, gap = 6, 2
				}
				if nav.pad != pad {
					t.Errorf("%s width %.2f: pad = %.2f, want %.2f", language, width, nav.pad, pad)
				}
				x := panelNavPadding
				for index, capsule := range nav.capsules {
					want := CGRect{
						Origin: CGPoint{X: x, Y: (panelNavHeight - panelNavCapsuleH) / 2},
						Size:   CGSize{Width: referencePanelNavWidth(labels[index], pad), Height: panelNavCapsuleH},
					}
					if frame := objc.Send[CGRect](capsule, sel("frame")); frame != want {
						t.Errorf("%s width %.2f capsule %d: frame = %+v, want %+v", language, width, index, frame, want)
					}
					x += want.Size.Width + gap
				}
				want := CGRect{
					Origin: CGPoint{X: width - panelNavPaddingEnd - panelNavActionSize, Y: (panelNavHeight - panelNavActionSize) / 2},
					Size:   CGSize{Width: panelNavActionSize, Height: panelNavActionSize},
				}
				if frame := objc.Send[CGRect](nav.plus, sel("frame")); frame != want {
					t.Errorf("%s width %.2f: plus frame = %+v, want %+v", language, width, frame, want)
				}
				if width == 420 {
					if x > want.Origin.X {
						t.Errorf("%s: capsules and gap end at %.2f, overlapping plus at %.2f", language, x, want.Origin.X)
					}
					wantPad := panelNavCapsulePad
					if language == i18n.LanguageEnUS {
						wantPad = 6
					}
					if nav.pad != wantPad {
						t.Errorf("%s: 420pt pad = %.2f, want %.2f", language, nav.pad, wantPad)
					}
				}
			}
			for index, capsule := range nav.capsules {
				if got := goString(capsule.Send(sel("accessibilityLabel"))); got != labels[index] {
					t.Errorf("%s capsule %d: accessibility label = %q, want %q", language, index, got, labels[index])
				}
			}
			if got, want := goString(nav.plus.Send(sel("accessibilityLabel"))), i18n.T(i18n.PanelNewGroup); got != want {
				t.Errorf("%s: plus accessibility label = %q, want %q", language, got, want)
			}
		}
	})
}

func referencePanelNavLabels() []string {
	return []string{
		i18n.T(i18n.PanelAll), i18n.T(i18n.PanelTextCategory), i18n.T(i18n.PanelImageCategory),
		i18n.T(i18n.PanelFilesCategory), i18n.T(i18n.PanelFavorites),
	}
}

func TestPanelNavDrawingMatchesReference(t *testing.T) {
	previous := i18n.Current()
	defer i18n.SetLanguage(string(previous))
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavLayoutFixture()
		defer close()
		nav.width = 420
		for index, capsule := range nav.capsules {
			capsule.Send(sel("setTag:"), int64(index))
			navsByCapsule[capsule] = nav
			defer delete(navsByCapsule, capsule)
		}
		for _, language := range []i18n.Language{i18n.LanguageZhCN, i18n.LanguageEnUS, i18n.LanguageZhCN} {
			i18n.SetLanguage(string(language))
			nav.layout()
			for index, capsule := range nav.capsules {
				for _, state := range []string{"idle", "hover", "selected"} {
					nav.selected = "unselected"
					hover := &transition{}
					if state == "hover" {
						hover.value = 0.5
					} else if state == "selected" {
						nav.selected = panelNavFilters[index]
					}
					navCapsuleHovers[capsule] = hover
					actual := renderPanelNavCapsule(capsule, drawNavCapsule)
					want := renderPanelNavCapsule(capsule, referenceDrawNavCapsule)
					if !objc.Send[bool](actual, sel("isEqualToData:"), want) {
						t.Errorf("%s capsule %d %s: rendered output differs from reference", language, index, state)
					}
					actual.Send(sel("release"))
					want.Send(sel("release"))
					delete(navCapsuleHovers, capsule)
				}
			}
		}
	})
}

func renderPanelNavCapsule(capsule objc.ID, draw func(objc.ID, objc.SEL, CGRect)) objc.ID {
	image := objc.ID(class("NSImage")).Send(sel("alloc")).Send(sel("initWithSize:"), bounds(capsule).Size)
	defer image.Send(sel("release"))
	image.Send(sel("lockFocus"))
	draw(capsule, sel("drawRect:"), bounds(capsule))
	image.Send(sel("unlockFocus"))
	return image.Send(sel("TIFFRepresentation")).Send(sel("retain"))
}

func referenceDrawNavCapsule(self objc.ID, _ objc.SEL, _ CGRect) {
	nav := navsByCapsule[self]
	index := int(objc.Send[int64](self, sel("tag")))
	capsuleRect := bounds(self)
	labels := referencePanelNavLabels()
	selected := panelNavFilters[index] == nav.selected
	hover := navCapsuleHovers[self].value
	if selected {
		fillRoundedRect(capsuleRect, panelNavCapsuleH/2, navCapsuleFill(self, true))
	} else if hover > 0.001 {
		fillRoundedRect(capsuleRect, panelNavCapsuleH/2, fadeColor(navCapsuleFill(self, false), hover))
	}
	dotRect := CGRect{
		Origin: CGPoint{X: nav.pad, Y: (capsuleRect.Size.Height - panelNavDotSize) / 2},
		Size:   CGSize{Width: panelNavDotSize, Height: panelNavDotSize},
	}
	dotColor := objc.ID(classNSColor).Send(sel(panelNavDots[index]))
	path := objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithOvalInRect:"), dotRect)
	dotColor.Send(sel("setFill"))
	path.Send(sel("fill"))
	label := labels[index]
	textColor := objc.ID(classNSColor).Send(sel("labelColor"))
	if !selected {
		textColor = textColor.Send(sel("colorWithAlphaComponent:"), panelNavLabelAlpha)
	}
	attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
	attributes.Send(sel("setObject:forKey:"), systemFont(panelNavTitleSize), nsString("NSFont"))
	attributes.Send(sel("setObject:forKey:"), textColor, nsString("NSColor"))
	textSize := objc.Send[CGSize](nsString(label), sel("sizeWithAttributes:"), attributes)
	textX := nav.pad + panelNavDotSize + panelNavDotLabelGap
	textRect := CGRect{
		Origin: CGPoint{X: textX, Y: (capsuleRect.Size.Height - textSize.Height) / 2},
		Size:   CGSize{Width: capsuleRect.Size.Width - textX - nav.pad, Height: textSize.Height},
	}
	nsString(label).Send(sel("drawInRect:withAttributes:"), textRect, attributes)
}
