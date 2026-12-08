//go:build darwin

package macos

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ebitengine/purego/objc"
)

// BenchmarkPanelSetRowsShifted simulates the common reload after a new
// clipboard item arrives: every existing row moves one position while its
// rendering inputs stay the same.
func BenchmarkPanelSetRowsNewItem(b *testing.B) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := &Panel{display: PanelDisplay{TextMaxLines: 3, ImageMaxHeight: 32, FileMaxCount: 3}}
		rows := make([]HistoryRow, 80)
		for index := range rows {
			rows[index] = HistoryRow{
				ID:      fmt.Sprint(index),
				Kind:    "text",
				Title:   fmt.Sprintf("clipboard entry %d with a line of copied text", index),
				Preview: strings.Repeat("正文 content ", 24),
				Detail:  "Text · just now",
			}
		}
		panel.setRows(rows)
		b.ReportAllocs()
		for index := 0; b.Loop(); index++ {
			next := make([]HistoryRow, len(rows))
			next[0] = HistoryRow{ID: fmt.Sprint(index), Kind: "text",
				Title:   fmt.Sprintf("fresh clipboard entry %d", index),
				Preview: strings.Repeat("正文 content ", 24), Detail: "Text · just now"}
			copy(next[1:], rows[:len(rows)-1])
			panel.setRows(next)
		}
	})
}
