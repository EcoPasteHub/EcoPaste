package ui

import (
	"fmt"
	"testing"
	"time"
)

func BenchmarkHistoryRows(b *testing.B) {
	now := time.Now()
	items := make([]HistoryItem, 80)
	for index := range items {
		items[index] = HistoryItem{
			ID:        fmt.Sprint(index),
			Kind:      "text",
			Title:     fmt.Sprintf("clipboard entry %d with a line of copied text", index),
			CreatedAt: now.Add(-time.Duration(index) * time.Minute),
		}
	}
	b.Run("batched", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			historyRows(items)
		}
	})
	b.Run("per-row-clock", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			for _, item := range items {
				historyRow(item)
			}
		}
	})
}
