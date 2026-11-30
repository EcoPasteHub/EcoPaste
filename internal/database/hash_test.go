package database

import (
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/zeebo/blake3"
)

func TestHashMatchesBLAKE3Input(t *testing.T) {
	contents := []string{"", "hello", "中文🙂\n", "a\x00b", "\xff\xfe\x80"}
	for _, size := range []int{63, 64, 65, 1023, 1024, 1025, 32 * 1024, 1024 * 1024} {
		contents = append(contents, strings.Repeat("x", size))
	}
	for _, kind := range []Kind{KindText, KindImage, KindFiles, "", "custom:kind"} {
		for index, content := range contents {
			t.Run(fmt.Sprintf("%s/%d", kind, index), func(t *testing.T) {
				digest := blake3.Sum256([]byte(string(kind) + ":" + content))
				if got, want := Hash(kind, content), hex.EncodeToString(digest[:]); got != want {
					t.Fatalf("hash differs for kind %q, input length %d", kind, len(content))
				}
			})
		}
	}
}

func BenchmarkHash(b *testing.B) {
	for _, size := range []int{0, 32, 1024, 1024 * 1024} {
		b.Run(fmt.Sprintf("%dB", size), func(b *testing.B) {
			content := strings.Repeat("x", size)
			b.ReportAllocs()
			b.SetBytes(int64(size))
			for b.Loop() {
				_ = Hash(KindText, content)
			}
		})
	}
}
