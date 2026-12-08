//go:build darwin

package macos

import (
	"fmt"
	"testing"

	"github.com/ebitengine/purego/objc"
)

// BenchmarkPanelSetRowsShifted simulates the common reload after a new
// clipboard item arrives: every existing row moves one position while its
// rendering inputs stay the same.
func BenchmarkPanelSetRowsShifted(b *testing.B) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := &Panel{display: PanelDisplay{TextMaxLines: 2, ImageMaxHeight: 32, FileMaxCount: 3}}
		rows := make([]HistoryRow, 80)
		for index := range rows {
			rows[index] = HistoryRow{
				ID:     fmt.Sprint(index),
				Kind:   "text",
				Title:  fmt.Sprintf("clipboard entry %d with a line of copied text", index),
				Detail: "Text · just now",
			}
		}
		next := make([]HistoryRow, len(rows)+1)
		next[0] = HistoryRow{ID: "new", Kind: "text", Title: "fresh clipboard entry", Detail: "Text · just now"}
		copy(next[1:], rows)
		panel.setRows(next)
		b.ReportAllocs()
		for b.Loop() {
			panel.setRows(next)
		}
	})
}
