//go:build darwin

package macos

import (
	"math"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestParseRowColor(t *testing.T) {
	for _, test := range []struct {
		name  string
		value string
		want  rowColor
	}{
		{"short hex", "#fff", rowColor{1, 1, 1, 1}},
		{"hex", "#f7788f", rowColor{247.0 / 255, 120.0 / 255, 143.0 / 255, 1}},
		{"hex alpha", "#f7788f80", rowColor{247.0 / 255, 120.0 / 255, 143.0 / 255, 128.0 / 255}},
		{"short hex alpha", "#f780", rowColor{1, 119.0 / 255, 136.0 / 255, 0}},
		{"rgb", "rgb(255, 128, 0)", rowColor{1, 128.0 / 255, 0, 1}},
		{"rgba", "rgba(0, 0, 0, 0.5)", rowColor{0, 0, 0, 0.5}},
		{"rgb percent", "rgb(100% 50% 0%)", rowColor{1, 0.5, 0, 1}},
		{"rgb slash alpha", "rgb(0 0 255 / 25%)", rowColor{0, 0, 1, 0.25}},
		{"hsl", "hsl(0, 100%, 50%)", rowColor{1, 0, 0, 1}},
		{"hsla", "hsla(120deg, 100%, 25%, 0.4)", rowColor{0, 0.5, 0, 0.4}},
		{"invalid hex", "#12", rowColor{}},
		{"invalid function", "rgb(1, 2)", rowColor{}},
		{"gradient", "linear-gradient(90deg, #fff, #000)", rowColor{}},
		{"unsafe", "url(#x)", rowColor{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, ok := parseRowColor(test.value)
			if test.want == (rowColor{}) {
				if ok {
					t.Fatalf("parseRowColor(%q) = %+v, want failure", test.value, got)
				}
				return
			}
			if !ok {
				t.Fatalf("parseRowColor(%q) failed", test.value)
			}
			if !colorNear(got, test.want) {
				t.Errorf("parseRowColor(%q) = %+v, want %+v", test.value, got, test.want)
			}
		})
	}
}

func colorNear(got, want rowColor) bool {
	const epsilon = 0.01
	return math.Abs(got.Red-want.Red) <= epsilon &&
		math.Abs(got.Green-want.Green) <= epsilon &&
		math.Abs(got.Blue-want.Blue) <= epsilon &&
		math.Abs(got.Alpha-want.Alpha) <= epsilon
}

func TestHistoryRowColorSwatchLayout(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Fatal(err)
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		display := presentation.PanelDisplay{TextMaxLines: 1}

		fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "#f7788f"},
			display, false, false, "", 0, false)
		swatch := rowColorSwatchView(cell)
		if hidden := send[bool](swatch, sel("isHidden")); hidden {
			t.Fatal("color swatch is hidden")
		}
		if got := send[CGRect](swatch, sel("frame")); got != (CGRect{
			Origin: CGPoint{X: 56, Y: 50}, Size: CGSize{Width: 20, Height: 20},
		}) {
			t.Errorf("swatch frame = %+v", got)
		}
		if got := send[CGRect](viewWithTag(cell, rowTitleTag), sel("frame")); got != (CGRect{
			Origin: CGPoint{X: 84, Y: 52}, Size: CGSize{Width: 310, Height: 16},
		}) {
			t.Errorf("title frame = %+v", got)
		}
		if layout := rowLayoutFor(cell); layout == nil || !layout.showColor {
			t.Errorf("row layout does not show color: %+v", layout)
		}

		fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", Title: "plain text"},
			display, false, false, "", 0, false)
		if hidden := send[bool](swatch, sel("isHidden")); !hidden {
			t.Error("swatch remains visible on a plain text row")
		}
		if layout := rowLayoutFor(cell); layout == nil || layout.showColor {
			t.Errorf("plain row layout shows color: %+v", layout)
		}
		if got := send[CGRect](viewWithTag(cell, rowTitleTag), sel("frame")); got.Origin.X != 56 {
			t.Errorf("plain title x = %.1f, want 56", got.Origin.X)
		}

		fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "hsl(120deg 100% 25%)"},
			display, false, false, "", 0, false)
		if hidden := send[bool](swatch, sel("isHidden")); hidden {
			t.Error("HSL color swatch is hidden")
		}
	})
}

func TestHistoryRowColorSwatchFollowsNoteReveal(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Fatal(err)
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		row := presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "#f7788f", Note: "a note"}
		display := presentation.PanelDisplay{ShowOriginal: true, TextMaxLines: 1}
		swatch := rowColorSwatchView(cell)

		fillHistoryRow(cell, row, display, false, false, "", 0, false)
		if hidden := send[bool](swatch, sel("isHidden")); !hidden {
			t.Error("swatch shows while the note replaces the color")
		}

		fillHistoryRow(cell, row, display, true, false, "", 0, false)
		if hidden := send[bool](swatch, sel("isHidden")); hidden {
			t.Error("swatch stays hidden while hovering reveals the color")
		}

		display.ShowOriginal = false
		fillHistoryRow(cell, row, display, false, false, "", 0, false)
		if hidden := send[bool](swatch, sel("isHidden")); !hidden {
			t.Error("swatch shows beside a note when original reveal is disabled")
		}
	})
}
