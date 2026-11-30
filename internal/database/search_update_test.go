package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const unconditionalSearchUpdateTrigger = `CREATE TRIGGER clipboard_items_au AFTER UPDATE ON clipboard_items BEGIN
    INSERT INTO clipboard_items_fts(clipboard_items_fts, rowid, search_text, note)
    VALUES ('delete', old.rowid, old.search_text, old.note);
    INSERT INTO clipboard_items_fts(rowid, search_text, note)
    VALUES (new.rowid, new.search_text, new.note);
END;`

func TestMetadataUpdatesDoNotRewriteSearchIndex(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	note := "searchable note"
	item := testItem(KindText, "searchable body", "searchable body")
	item.Note = &note
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	group, err := db.CreateGroup(ctx, "group")
	if err != nil {
		t.Fatal(err)
	}
	operations := []struct {
		name string
		run  func() error
	}{
		{"reuse", func() error { _, _, err := db.Upsert(ctx, item); return err }},
		{"favorite", func() error { _, err := db.ToggleFavorite(ctx, id); return err }},
		{"pinned", func() error { _, err := db.TogglePinned(ctx, id); return err }},
		{"mark-favorite", func() error { return db.MarkFavorite(ctx, id) }},
		{"group", func() error { return db.SetGroup(ctx, id, &group.ID) }},
		{"same-note", func() error { return db.SetNote(ctx, id, &note) }},
		{"same-search-text", func() error {
			_, err := db.sql.ExecContext(ctx, "UPDATE clipboard_items SET search_text = search_text WHERE id = ?", id)
			return err
		}},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			before := databaseInteger(t, db.sql, "SELECT total_changes()")
			if err := operation.run(); err != nil {
				t.Fatal(err)
			}
			if changed := databaseInteger(t, db.sql, "SELECT total_changes()") - before; changed != 1 {
				t.Fatalf("SQLite changed %d rows, want only the history row", changed)
			}
			assertSearchCount(t, db, "searchable", 1)
			assertSearchIntegrity(t, db)
		})
	}
}

func TestSearchIndexTracksIndexedValuesAndRowID(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	note := "oldnote"
	item := testItem(KindText, "oldbody", "oldbody")
	item.Note = &note
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	note = "newnote"
	if err := db.SetNote(ctx, id, &note); err != nil {
		t.Fatal(err)
	}
	assertSearchCount(t, db, "oldnote", 0)
	assertSearchCount(t, db, "newnote", 1)
	assertSearchIntegrity(t, db)
	for _, note := range []*string{nil, new(string), nil} {
		if err := db.SetNote(ctx, id, note); err != nil {
			t.Fatal(err)
		}
		assertSearchCount(t, db, "newnote", 0)
		assertSearchIntegrity(t, db)
	}
	if _, err := db.sql.ExecContext(ctx, "UPDATE clipboard_items SET search_text = ? WHERE id = ?", "newbody", id); err != nil {
		t.Fatal(err)
	}
	assertSearchCount(t, db, "oldbody", 0)
	assertSearchCount(t, db, "newbody", 1)
	assertSearchIntegrity(t, db)
	// All three aliases update the external-content row key, even though
	// only rowid appears in the trigger condition.
	for _, alias := range []string{"rowid", "oid", "_rowid_"} {
		if _, err := db.sql.ExecContext(ctx, "UPDATE clipboard_items SET "+alias+" = "+alias+" + 100 WHERE id = ?", id); err != nil {
			t.Fatal(err)
		}
		var indexedID, contentID int64
		if err := db.sql.QueryRowContext(ctx,
			"SELECT rowid FROM clipboard_items_fts WHERE clipboard_items_fts MATCH 'newbody'").Scan(&indexedID); err != nil {
			t.Fatal(err)
		}
		if err := db.sql.QueryRowContext(ctx, "SELECT rowid FROM clipboard_items WHERE id = ?", id).Scan(&contentID); err != nil {
			t.Fatal(err)
		}
		if indexedID != contentID {
			t.Fatalf("%s: indexed rowid = %d, content rowid = %d", alias, indexedID, contentID)
		}
		assertSearchCount(t, db, "newbody", 1)
		assertSearchIntegrity(t, db)
	}
	if _, err := db.sql.ExecContext(ctx, "UPDATE clipboard_items SET search_text = NULL WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	assertSearchCount(t, db, "newbody", 0)
	assertSearchIntegrity(t, db)
}

func TestOpenUpdatesSearchTriggerWithoutChangingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clipboard.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if db != nil {
			db.Close()
		}
	}()
	ctx := context.Background()
	item := testItem(KindText, "searchable body", "searchable body")
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	before, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.sql.ExecContext(ctx, "DROP TRIGGER clipboard_items_au; "+unconditionalSearchUpdateTrigger); err != nil {
		t.Fatal(err)
	}
	changes := databaseInteger(t, db.sql, "SELECT total_changes()")
	if _, err := db.sql.ExecContext(ctx, "UPDATE clipboard_items SET is_pinned = is_pinned WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	if changed := databaseInteger(t, db.sql, "SELECT total_changes()") - changes; changed <= 1 {
		t.Fatalf("unconditional trigger changed only %d rows", changed)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	after, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("opening the database changed history data")
	}
	if version := databaseInteger(t, db.sql, "PRAGMA user_version"); version != schemaVersion {
		t.Fatalf("database version = %d, want %d", version, schemaVersion)
	}
	changes = databaseInteger(t, db.sql, "SELECT total_changes()")
	if _, err := db.sql.ExecContext(ctx, "UPDATE clipboard_items SET is_pinned = is_pinned WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	if changed := databaseInteger(t, db.sql, "SELECT total_changes()") - changes; changed != 1 {
		t.Fatalf("updated trigger changed %d rows, want 1", changed)
	}
	assertSearchCount(t, db, "searchable", 1)
	assertSearchIntegrity(t, db)
	schemaVersionBefore := databaseInteger(t, db.sql, "PRAGMA schema_version")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if version := databaseInteger(t, db.sql, "PRAGMA schema_version"); version != schemaVersionBefore {
		t.Fatalf("reopening changed schema_version from %d to %d", schemaVersionBefore, version)
	}
	assertSearchIntegrity(t, db)
}

func TestOpenSnapshotDoesNotUpdateSearchTrigger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clipboard.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.sql.Exec("DROP TRIGGER clipboard_items_au; " + unconditionalSearchUpdateTrigger); err != nil {
		t.Fatal(err)
	}
	version := databaseInteger(t, db.sql, "PRAGMA schema_version")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	snapshot, err := OpenSnapshot(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	var definition string
	if err := snapshot.sql.QueryRow("SELECT sql FROM sqlite_schema WHERE name = 'clipboard_items_au'").Scan(&definition); err != nil {
		t.Fatal(err)
	}
	if definition != strings.TrimSuffix(unconditionalSearchUpdateTrigger, ";") {
		t.Fatal("opening the snapshot changed its search trigger")
	}
	if got := databaseInteger(t, snapshot.sql, "PRAGMA schema_version"); got != version {
		t.Fatalf("snapshot schema_version = %d, want %d", got, version)
	}
}

func TestSearchTriggerReplacementRollsBackOnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.db")
	raw, err := sql.Open("sqlite", databaseURI(path))
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	const trigger = "CREATE TRIGGER clipboard_items_au AFTER UPDATE ON other BEGIN SELECT 1; END"
	if _, err := raw.Exec("CREATE TABLE other (value TEXT); " + trigger + "; PRAGMA user_version = 1"); err != nil {
		t.Fatal(err)
	}
	if db, err := Open(path); err == nil {
		db.Close()
		t.Fatal("opened an incomplete database")
	}
	var definition string
	if err := raw.QueryRow("SELECT sql FROM sqlite_schema WHERE name = 'clipboard_items_au'").Scan(&definition); err != nil {
		t.Fatal(err)
	}
	if definition != trigger {
		t.Fatal("failed replacement did not restore the original trigger")
	}
}

func databaseInteger(t *testing.T, db *sql.DB, query string) int64 {
	t.Helper()
	var value int64
	if err := db.QueryRow(query).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func assertSearchCount(t *testing.T, db *DB, keyword string, want int64) {
	t.Helper()
	var count int64
	if err := db.sql.QueryRow("SELECT COUNT(*) FROM clipboard_items_fts WHERE clipboard_items_fts MATCH ?", keyword).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != want {
		t.Fatalf("search %q returned %d rows, want %d", keyword, count, want)
	}
}

func assertSearchIntegrity(t *testing.T, db *DB) {
	t.Helper()
	if _, err := db.sql.Exec("INSERT INTO clipboard_items_fts(clipboard_items_fts, rank) VALUES ('integrity-check', 1)"); err != nil {
		t.Fatalf("FTS integrity check: %v", err)
	}
}
