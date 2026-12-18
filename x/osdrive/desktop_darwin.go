package osdrive

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"unicode/utf8"
)

func (r cgRect) points() Rect {
	return Rect{Origin: Point{X: r.X, Y: r.Y}, Size: Size{Width: r.Width, Height: r.Height}}
}

func displays() ([]Display, error) {
	if err := load(); err != nil {
		return nil, err
	}

	var count uint32
	if cg.active(0, nil, &count) != 0 || count == 0 {
		return nil, fmt.Errorf("active displays: %w", ErrNotFound)
	}
	ids := make([]DisplayID, count)
	if cg.active(count, &ids[0], &count) != 0 {
		return nil, errors.New("osdrive: display list failed")
	}

	result := make([]Display, count)
	for i, id := range ids[:count] {
		bounds := cg.bounds(id).points()
		mode := cg.mode(id)
		if mode == 0 {
			return nil, fmt.Errorf("display %d mode: %w", id, ErrNotFound)
		}
		width := cg.pixels(mode)
		cf.release(mode)
		if width <= 0 || bounds.Size.Width <= 0 {
			return nil, fmt.Errorf("invalid display %d size", id)
		}

		result[i] = Display{
			ID:      id,
			Bounds:  bounds,
			Scale:   float64(width) / bounds.Size.Width,
			Main:    cg.main(id) != 0,
			Builtin: cg.builtin(id) != 0,
			Asleep:  cg.asleep(id) != 0,
		}
		if result[i].Main {
			result[0], result[i] = result[i], result[0]
		}
	}

	return result, nil
}

func frontmost() (App, error) {
	if err := load(); err != nil {
		return App{}, err
	}

	var serial uint64
	var pid int32
	if tis.front(&serial) != 0 || tis.pid(&serial, &pid) != 0 || pid <= 0 {
		return App{}, fmt.Errorf("frontmost application: %w", ErrNotFound)
	}

	return application(int(pid)), nil
}

func application(pid int) App {
	app := App{PID: pid}
	var serial uint64
	if tis.serial(int32(pid), &serial) != 0 {
		return app
	}

	dict := tis.metadata(&serial, 0)
	if dict == 0 {
		return app
	}
	defer cf.release(dict)

	app.Name = scalar(entry(dict, "LSDisplayName"))
	if app.Name == "" {
		app.Name = scalar(entry(dict, "CFBundleName"))
	}
	app.BundleID = scalar(entry(dict, "CFBundleIdentifier"))

	return app
}

func windows(opts WindowOptions) ([]Window, error) {
	screens, err := Displays()
	if err != nil {
		return nil, err
	}
	if !cg.trusted() {
		return nil, fmt.Errorf("window list: %w", ErrPermission)
	}

	list := cg.windows(0, 0)
	if list == 0 {
		return nil, errors.New("osdrive: window list failed")
	}
	defer cf.release(list)

	owners := make(map[int]App)
	var result []Window
	for i := range cf.count(list) {
		dict := cf.at(list, i)
		pid := int(number(entry(dict, "kCGWindowOwnerPID")))
		if opts.PID != 0 && opts.PID != pid {
			continue
		}

		w := windowInfo(dict)
		sized := w.Bounds.Size.Width > 0 && w.Bounds.Size.Height > 0
		if !opts.IncludeAll && (!w.OnScreen || w.Layer != 0 || (w.Title == "" && !sized)) {
			continue
		}

		owner, ok := owners[pid]
		if !ok {
			owner = application(pid)
			if name := scalar(entry(dict, "kCGWindowOwnerName")); name != "" {
				owner.Name = name
			}
			owners[pid] = owner
		}
		w.Owner = owner
		w.Display = w.Bounds.display(screens)
		result = append(result, w)
	}

	return result, nil
}

func windowInfo(dict uintptr) Window {
	var bounds cgRect
	if value := entry(dict, "kCGWindowBounds"); value != 0 {
		cg.rect(value, &bounds)
	}

	return Window{
		ID:       WindowID(number(entry(dict, "kCGWindowNumber"))),
		Bounds:   bounds.points(),
		Title:    scalar(entry(dict, "kCGWindowName")),
		Layer:    int(number(entry(dict, "kCGWindowLayer"))),
		OnScreen: entry(dict, "kCGWindowIsOnscreen") == cf.booleanTrue,
	}
}

// entry borrows a value for the lifetime of its dictionary.
func entry(dict uintptr, name string) uintptr {
	key := cf.create(0, name, utf8Encoding)
	if key == 0 {
		return 0
	}
	defer cf.release(key)

	return cf.get(dict, key)
}

func number(value uintptr) float64 {
	const double = 13 // kCFNumberDoubleType
	var n float64
	if value != 0 && cf.typeID(value) == cf.numberType() {
		cf.number(value, double, &n)
	}

	return n
}

// scalar copies only plain AX and window metadata types.
func scalar(value uintptr) string {
	if value == 0 {
		return ""
	}

	switch cf.typeID(value) {
	case cf.boolType():
		return strconv.FormatBool(cf.boolean(value))
	case cf.numberType():
		return strconv.FormatFloat(number(value), 'f', -1, 64)
	case cf.stringType():
		buf := make([]byte, cf.chars(value)*utf8.UTFMax+1)
		if cf.read(value, &buf[0], len(buf), utf8Encoding) {
			return string(buf[:bytes.IndexByte(buf, 0)])
		}
	}

	return ""
}
