package clipboard

import (
	"strings"
	"testing"
)

var benchmarkMaskedSecret string

func BenchmarkMaskSecret(b *testing.B) {
	for name, text := range map[string]string{
		"long_line":  strings.Repeat("敏感text", 128*1024),
		"many_lines": strings.Repeat("abcdefghijklmnopqrstuvwx\n", 4096),
	} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchmarkMaskedSecret = MaskSecret(text)
			}
		})
	}
}
