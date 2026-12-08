package macos

import (
	"sync"

	"github.com/ebitengine/purego/objc"
)

// iconImageCacheLimit bounds how many app and file icons stay decoded while
// the panel scrolls. Icon files are named by content hash, so a cached path
// never changes content; clipboard content images are not cached here.
const iconImageCacheLimit = 256

var iconImageCache = struct {
	sync.Mutex
	order []string
	files map[string]objc.ID
}{files: map[string]objc.ID{}}

// loadIconImage loads a small immutable icon once and returns the same
// NSImage to every row and settings view that references it. The cache owns
// one retain per image and releases the oldest entry past the limit.
func loadIconImage(path string) objc.ID {
	if path == "" {
		return 0
	}
	iconImageCache.Lock()
	defer iconImageCache.Unlock()
	if image, ok := iconImageCache.files[path]; ok {
		return image
	}
	image := objc.ID(class("NSImage")).Send(sel("alloc")).Send(sel("initWithContentsOfFile:"), nsString(path))
	if image == 0 {
		return 0
	}
	iconImageCache.files[path] = image
	iconImageCache.order = append(iconImageCache.order, path)
	if len(iconImageCache.order) > iconImageCacheLimit {
		oldest := iconImageCache.order[0]
		iconImageCache.order = iconImageCache.order[1:]
		oldestImage := iconImageCache.files[oldest]
		delete(iconImageCache.files, oldest)
		oldestImage.Send(sel("release"))
	}
	return image
}

// resetIconImageCache releases every cached image. Tests call it between
// cases so one test cannot observe another test's decoded icons.
func resetIconImageCache() {
	iconImageCache.Lock()
	defer iconImageCache.Unlock()
	for _, image := range iconImageCache.files {
		image.Send(sel("release"))
	}
	iconImageCache.files = map[string]objc.ID{}
	iconImageCache.order = nil
}
