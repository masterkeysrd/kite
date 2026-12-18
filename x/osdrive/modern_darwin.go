package osdrive

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"
)

const (
	contentTimeout = 5 * time.Second // Include framework startup and window enumeration.
	imageTimeout   = 5 * time.Second // Bound a stalled screenshot service independently.
	resolutionBest = 1               // SCCaptureResolutionBest requests backing pixels.
)

var hasScreenshots = sync.OnceValue(func() bool {
	var kit screenKit
	if kit.load() != nil {
		return false
	}
	loadClasses()

	return clsManager != 0 && (scObject{id: clsManager}).responds(selImage)
})

func (p capturePlan) snapshotImage(area Rect) (Capture, error) {
	content := scRequest{
		start: fetchContent,
		retain: func(id uintptr) uintptr {
			return uintptr(scObject{id: objc.ID(id)}.retain().id)
		},
		release: releaseObject,
	}
	ref, err := content.wait("SCShareableContent", contentTimeout)
	if err != nil {
		return Capture{}, err
	}

	shot := scRequest{
		start: func(block objc.Block) error {
			defer releaseObject(ref)

			return p.screenshot(scContent{id: objc.ID(ref)}, area, block)
		},
		retain:  cf.retain,
		release: cf.release,
	}
	image, err := shot.wait("SCScreenshotManager", imageTimeout)
	if err != nil {
		return Capture{}, err
	}

	return consumeImage(image, area)
}

func (p capturePlan) screenshot(content scContent, area Rect, block objc.Block) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer scObject{id: clsPool}.create().release()

	filter := p.filter(content)
	if filter.id == 0 {
		return fmt.Errorf("capture target: %w", ErrNotFound)
	}
	defer scObject(filter).release()

	origin := p.bounds.Origin
	if p.options == composite {
		origin = cg.bounds(p.display).points().Origin
	}

	config := scConfig(scObject{id: clsConfig}.create())
	defer scObject(config).release()
	if err := config.configure(p, area.relativeTo(origin), float64(filter.scale())); err != nil {
		return err
	}

	scManager{id: clsManager}.capture(filter, config, block)

	return nil
}

func (p capturePlan) filter(content scContent) scFilter {
	class := scFilter{id: clsFilter}
	if p.options == composite {
		list := content.displays()
		for i := range cf.count(list) {
			target := scTarget{id: objc.ID(cf.at(list, i))}
			if target.displayID() == p.display {
				excluded := scObject{id: clsArray}.create()
				defer excluded.release()

				return class.alloc().display(target, excluded)
			}
		}

		return scFilter{}
	}

	list := content.windows()
	for i := range cf.count(list) {
		target := scTarget{id: objc.ID(cf.at(list, i))}
		if target.windowID() == p.window && target.onScreen() {
			return class.alloc().window(target)
		}
	}

	return scFilter{}
}

func (c scConfig) configure(p capturePlan, source cgRect, scale float64) error {
	width := math.Round(source.Width * scale)
	height := math.Round(source.Height * scale)
	if !(width > 0 && height > 0) || c.id == 0 {
		return fmt.Errorf("invalid screenshot size: %w", ErrNotFound)
	}

	c.cursor(false)
	c.resolution(resolutionBest)
	c.width(uintptr(width))
	c.height(uintptr(height))
	c.source(source)
	if p.options == singleWindow {
		c.ignoreClip(true)
		c.ignoreShadow(p.flags&ignoreFrame != 0)
	}

	return nil
}

func fetchContent(block objc.Block) error {
	if !hasScreenshots() {
		return ErrUnsupported
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer scObject{id: clsPool}.create().release()
	scContent{id: clsContent}.fetch(block)

	return nil
}

func releaseObject(ref uintptr) {
	scObject{id: objc.ID(ref)}.release()
}
