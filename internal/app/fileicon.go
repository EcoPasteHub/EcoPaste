package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

const (
	directoryFileIconKey = "<dir>"
	// fileIconCacheLimit bounds the in-memory result map. Extensionless files
	// are keyed by name, so long-lived sessions could otherwise retain every
	// unique name they ever displayed.
	fileIconCacheLimit = 512
)

// fileIconCache maps a file type to one cached Finder icon. Failed lookups
// are remembered in memory so scrolling does not repeatedly ask AppKit for
// a path that has no usable icon.
type fileIconCache struct {
	db    *database.DB
	store *storage.FileIconStore
	load  func(string) []byte

	mu    sync.Mutex
	limit int
	order []string
	files map[string]string
}

func newFileIconCache(db *database.DB, store *storage.FileIconStore) *fileIconCache {
	return &fileIconCache{
		db:    db,
		store: store,
		load:  macos.FileIconPNG,
		limit: fileIconCacheLimit,
		files: map[string]string{},
	}
}

// Files saves icons at capture time, before their sources can disappear while
// the history panel remains closed.
func (c *fileIconCache) Files(ctx context.Context, paths []string) {
	if c == nil {
		return
	}
	for _, path := range paths {
		if ctx.Err() != nil {
			return
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		c.Path(ctx, path, info.IsDir())
	}
}

// Path returns the cached icon for a path, extracting and persisting one
// on first use. Cached icons remain useful after their source disappears;
// only extraction requires a live path to avoid AppKit's generic fallback.
func (c *fileIconCache) Path(ctx context.Context, path string, isDir bool) string {
	if c == nil || c.store == nil || c.db == nil || path == "" {
		return ""
	}
	if ctx.Err() != nil {
		return ""
	}
	key := fileIconCacheKey(path, isDir)

	c.mu.Lock()
	defer c.mu.Unlock()
	if name, ok := c.files[key]; ok {
		if name == "" || c.store.Exists(name) {
			return c.iconPath(name)
		}
		c.forget(key)
	}
	if name, ok, err := c.db.FileIcon(ctx, key); err == nil && ok {
		if c.store.Exists(name) {
			c.remember(key, name)
			return c.iconPath(name)
		}
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}

	if name := storeIconPNG(c.store, c.load(path), storage.FileIconMaxEdge); name != nil {
		if err := c.db.UpsertFileIcon(ctx, key, *name); err == nil {
			c.remember(key, *name)
			return c.iconPath(*name)
		}
	}
	c.remember(key, "")
	return ""
}

// remember adds or updates one result and keeps the oldest keys bounded.
// The caller holds the cache lock.
func (c *fileIconCache) remember(key, name string) {
	if _, ok := c.files[key]; !ok {
		c.order = append(c.order, key)
	}
	c.files[key] = name
	for c.limit > 0 && len(c.order) > c.limit {
		oldest := c.order[0]
		c.order = c.order[1:]
		delete(c.files, oldest)
	}
}

// forget drops one key and its queue entry. The caller holds the cache lock.
func (c *fileIconCache) forget(key string) {
	if _, ok := c.files[key]; !ok {
		return
	}
	delete(c.files, key)
	for index, item := range c.order {
		if item == key {
			c.order = append(c.order[:index], c.order[index+1:]...)
			return
		}
	}
}

func (c *fileIconCache) iconPath(name string) string {
	if name == "" {
		return ""
	}
	return c.store.Path(name)
}

func fileIconCacheKey(path string, isDir bool) string {
	if isDir {
		return directoryFileIconKey
	}
	ext := filepath.Ext(path)
	if ext == "" {
		return filepath.Base(path)
	}
	return strings.ToLower(ext)
}
