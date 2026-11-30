CREATE TRIGGER clipboard_items_au AFTER UPDATE ON clipboard_items
WHEN old.rowid IS NOT new.rowid
    OR old.search_text IS NOT new.search_text
    OR old.note IS NOT new.note
BEGIN
    INSERT INTO clipboard_items_fts(clipboard_items_fts, rowid, search_text, note)
    VALUES ('delete', old.rowid, old.search_text, old.note);
    INSERT INTO clipboard_items_fts(rowid, search_text, note)
    VALUES (new.rowid, new.search_text, new.note);
END;
