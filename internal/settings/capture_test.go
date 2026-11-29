package settings

import (
	"slices"
	"testing"
)

func TestNormalizeCaptureOrder(t *testing.T) {
	for _, test := range []struct {
		name  string
		order []CaptureKind
		want  []CaptureKind
	}{
		{"empty", nil, DefaultCaptureOrder()},
		{"default", DefaultCaptureOrder(), DefaultCaptureOrder()},
		{"custom", []CaptureKind{CaptureText, CaptureRTF, CaptureHTML, CaptureImage, CaptureFiles},
			[]CaptureKind{CaptureText, CaptureRTF, CaptureHTML, CaptureImage, CaptureFiles}},
		{"partial", []CaptureKind{CaptureRTF, CaptureImage},
			[]CaptureKind{CaptureRTF, CaptureImage, CaptureFiles, CaptureHTML, CaptureText}},
		{"duplicates and invalid", []CaptureKind{"unknown", CaptureText, CaptureText, "", CaptureHTML},
			[]CaptureKind{CaptureText, CaptureHTML, CaptureFiles, CaptureImage, CaptureRTF}},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := slices.Clone(test.order)
			got := NormalizeCaptureOrder(test.order)
			if !slices.Equal(got, test.want) {
				t.Fatalf("order = %v, want %v", got, test.want)
			}
			if next := NormalizeCaptureOrder(got); !slices.Equal(got, next) {
				t.Fatalf("normalizing twice changed order: %v -> %v", got, next)
			}
			got[0] = "changed"
			if !slices.Equal(test.order, original) {
				t.Fatal("normalization modified or aliased the configured order")
			}
		})
	}
}
