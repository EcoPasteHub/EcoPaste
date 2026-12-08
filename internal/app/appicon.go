package app

import (
	"sync"

	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// appIconCacheLimit bounds how many resolved bundle identifiers stay in
// memory; the stored icon files remain available and are reloaded by key.
const appIconCacheLimit = 256

// appIconCache resolves an application icon once and stores it in the app
// icon directory. Missing icons are cached as nil so a failed AppKit lookup
// does not repeat on every pasteboard change.
type appIconCache struct {
	store    *storage.AppIconStore
	load     func(string) []byte
	loadPath func(string) []byte

	mu    sync.Mutex
	limit int
	order []string
	files map[string]*string
}

func newAppIconCache(store *storage.AppIconStore) *appIconCache {
	return &appIconCache{
		store:    store,
		load:     macos.AppIconPNG,
		loadPath: macos.AppIconForPath,
		limit:    appIconCacheLimit,
		files:    map[string]*string{},
	}
}

func (c *appIconCache) File(bundleID string) *string {
	if c == nil || c.store == nil || bundleID == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if file, ok := c.files[bundleID]; ok {
		return file
	}
	file := storeIconPNG(c.store, c.load(bundleID), storage.AppIconMaxEdge)
	c.remember(bundleID, file)
	return file
}

// FileAtPath resolves an icon for an application that may not be running, using
// its bundle path. The result is cached under the bundle identifier.
func (c *appIconCache) FileAtPath(bundleID, path string) *string {
	if c == nil || c.store == nil || c.loadPath == nil || bundleID == "" || path == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if file, ok := c.files[bundleID]; ok {
		return file
	}
	file := storeIconPNG(c.store, c.loadPath(path), storage.AppIconMaxEdge)
	c.remember(bundleID, file)
	return file
}

// remember adds or updates one resolved icon and keeps the oldest bundle
// identifiers bounded. The caller holds the cache lock.
func (c *appIconCache) remember(bundleID string, file *string) {
	if _, ok := c.files[bundleID]; !ok {
		c.order = append(c.order, bundleID)
	}
	c.files[bundleID] = file
	for c.limit > 0 && len(c.order) > c.limit {
		oldest := c.order[0]
		c.order = c.order[1:]
		delete(c.files, oldest)
	}
}

// forget drops one bundle identifier and its queue entry. The caller holds
// the cache lock.
func (c *appIconCache) forget(bundleID string) {
	if _, ok := c.files[bundleID]; !ok {
		return
	}
	delete(c.files, bundleID)
	for index, item := range c.order {
		if item == bundleID {
			c.order = append(c.order[:index], c.order[index+1:]...)
			return
		}
	}
}

func (c *appIconCache) Forget(bundleID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.forget(bundleID)
	c.mu.Unlock()
}
