package settings

import (
	"slices"
	"testing"
)

func BenchmarkNormalizeCaptureOrder(b *testing.B) {
	for _, test := range []struct {
		name  string
		order []CaptureKind
	}{
		{"default", DefaultCaptureOrder()},
		{"empty", nil},
		{"custom", []CaptureKind{CaptureText, CaptureRTF, CaptureHTML, CaptureImage, CaptureFiles}},
		{"duplicates", slices.Repeat([]CaptureKind{CaptureText, "unknown", CaptureText, CaptureHTML}, 64)},
	} {
		b.Run(test.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				NormalizeCaptureOrder(test.order)
			}
		})
	}
}
