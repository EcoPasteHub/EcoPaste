//go:build darwin

package macos

import (
	"os"
	"sync"

	"github.com/ebitengine/purego/objc"
)

const (
	// thumbnailCacheLimit keeps roughly a page of list thumbnails decoded so
	// scrolling and periodic reloads do not hit the disk for every row.
	thumbnailCacheLimit = 128
	// thumbnailCacheMaxBytes skips unusually large files (for example when a
	// missing thumbnail falls back to the original) to bound decoded memory.
	thumbnailCacheMaxBytes = 512 << 10
)

// thumbnailCache stores list thumbnails keyed by their content-addressed
// path. Stored images never change content for a given path, so a cached
// image stays valid until it is evicted or its data directory is replaced.
type thumbnailImageCache struct {
	sync.Mutex
	order  []string
	images map[string]objc.ID
}

var thumbnailCache = thumbnailImageCache{images: map[string]objc.ID{}}

// loadThumbnail returns a cached list thumbnail when possible and otherwise
// loads the file directly. The cache owns one retain per image; callers keep
// using the returned image without releasing it. A cached path is revalidated
// against the filesystem so a deleted image still falls back to the missing
// file row instead of showing stale pixels.
func loadThumbnail(path string) objc.ID {
	if path == "" {
		return 0
	}
	thumbnailCache.Lock()
	if image, ok := thumbnailCache.images[path]; ok {
		if _, err := os.Stat(path); err == nil {
			thumbnailCache.Unlock()
			return image
		}
		thumbnailCache.remove(path)
		thumbnailCache.Unlock()
		return loadImage(path)
	}
	thumbnailCache.Unlock()

	info, err := os.Stat(path)
	if err != nil || info.Size() > thumbnailCacheMaxBytes {
		return loadImage(path)
	}
	image := objc.ID(class("NSImage")).Send(sel("alloc")).Send(sel("initWithContentsOfFile:"), nsString(path))
	if image == 0 {
		return 0
	}
	thumbnailCache.Lock()
	defer thumbnailCache.Unlock()
	if existing, ok := thumbnailCache.images[path]; ok {
		image.Send(sel("release"))
		return existing
	}
	thumbnailCache.images[path] = image
	thumbnailCache.order = append(thumbnailCache.order, path)
	if len(thumbnailCache.order) > thumbnailCacheLimit {
		thumbnailCache.remove(thumbnailCache.order[0])
	}
	return image
}

func (c *thumbnailImageCache) remove(path string) {
	image, ok := c.images[path]
	if !ok {
		return
	}
	delete(c.images, path)
	for index, item := range c.order {
		if item == path {
			c.order = append(c.order[:index], c.order[index+1:]...)
			break
		}
	}
	image.Send(sel("release"))
}

// resetThumbnailCache releases every cached thumbnail. Tests call it between
// cases so one test cannot observe another test's decoded images.
func resetThumbnailCache() {
	thumbnailCache.Lock()
	defer thumbnailCache.Unlock()
	for _, image := range thumbnailCache.images {
		image.Send(sel("release"))
	}
	thumbnailCache.images = map[string]objc.ID{}
	thumbnailCache.order = nil
}
