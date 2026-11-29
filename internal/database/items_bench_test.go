package database

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkPageTextItems(b *testing.B) {
	db, err := Open(filepath.Join(b.TempDir(), "clipboard.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	for i := range 80 {
		if _, _, err := db.Upsert(ctx, testItem(KindText, fmt.Sprintf("text %d", i), "summary")); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		page, err := db.Page(ctx, Query{Limit: 80})
		if err != nil || len(page.Items) != 80 {
			b.Fatalf("page length = %d, err = %v", len(page.Items), err)
		}
	}
}

func BenchmarkUpsertRepeatedRichText(b *testing.B) {
	db, err := Open(filepath.Join(b.TempDir(), "clipboard.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	item := testItem(KindText, strings.Repeat("<b>formatted</b>", 16*1024), "formatted")
	ctx := context.Background()
	if _, _, err := db.Upsert(ctx, item); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, deduplicated, err := db.Upsert(ctx, item); err != nil || !deduplicated {
			b.Fatalf("deduplicated = %v, err = %v", deduplicated, err)
		}
	}
}
