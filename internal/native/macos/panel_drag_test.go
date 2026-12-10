//go:build darwin

package macos

import "testing"

func dragScreens() []ScreenBounds {
	return []ScreenBounds{
		{Frame: CGRect{Origin: CGPoint{X: 0, Y: 0}, Size: CGSize{Width: 1512, Height: 982}}},
		{Frame: CGRect{Origin: CGPoint{X: 0, Y: 982}, Size: CGSize{Width: 1512, Height: 982}}},
	}
}

func TestClampDragOriginAllowsMenuBarAndUpperScreen(t *testing.T) {
	size := CGSize{Width: 420, Height: 618}
	for _, origin := range []CGPoint{
		{X: 500, Y: 900},  // crossing from the lower screen into the upper one
		{X: 500, Y: 1400}, // fully on the screen above
		{X: 500, Y: 1000}, // over the lower screen's menu bar
	} {
		if got := clampDragOrigin(origin, size, dragScreens()); got != origin {
			t.Errorf("origin %+v was clamped to %+v", origin, got)
		}
	}
}

func TestClampDragOriginKeepsPartOfRectOnScreen(t *testing.T) {
	size := CGSize{Width: 420, Height: 618}
	screens := dragScreens()
	cases := []struct {
		name   string
		origin CGPoint
		want   CGPoint
	}{
		{name: "above every screen", origin: CGPoint{X: 500, Y: 1950}, want: CGPoint{X: 500, Y: 1940}},
		{name: "below every screen", origin: CGPoint{X: 500, Y: -700}, want: CGPoint{X: 500, Y: -594}},
		{name: "left of every screen", origin: CGPoint{X: -500, Y: 300}, want: CGPoint{X: -396, Y: 300}},
		{name: "right of every screen", origin: CGPoint{X: 2000, Y: 300}, want: CGPoint{X: 1488, Y: 300}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := clampDragOrigin(test.origin, size, screens); got != test.want {
				t.Fatalf("origin = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestClampDragOriginStillReachableOnSmallScreen(t *testing.T) {
	size := CGSize{Width: 420, Height: 618}
	screens := []ScreenBounds{{
		Frame: CGRect{Origin: CGPoint{X: -300, Y: 100}, Size: CGSize{Width: 300, Height: 400}},
	}}
	if got := clampDragOrigin(CGPoint{X: -800, Y: 300}, size, screens); got != (CGPoint{X: -696, Y: 300}) {
		t.Fatalf("origin = %+v", got)
	}
}

func TestClampDragOriginAllowsSideBySideScreens(t *testing.T) {
	size := CGSize{Width: 420, Height: 560}
	screens := []ScreenBounds{
		{Frame: CGRect{Origin: CGPoint{X: 0, Y: 0}, Size: CGSize{Width: 1512, Height: 982}}},
		{Frame: CGRect{Origin: CGPoint{X: 1512, Y: 0}, Size: CGSize{Width: 1920, Height: 1080}}},
	}
	for _, origin := range []CGPoint{
		{X: 1400, Y: 300}, // straddling the boundary
		{X: 2000, Y: 300}, // fully on the display to the right
	} {
		if got := clampDragOrigin(origin, size, screens); got != origin {
			t.Errorf("origin %+v was clamped to %+v", origin, got)
		}
	}
}
