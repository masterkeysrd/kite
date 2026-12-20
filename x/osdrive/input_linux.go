package osdrive

import (
	"errors"
	"slices"
	"unicode/utf8"
	"unsafe"
)

const (
	coreKeyboard   = 0x100   // XkbUseCoreKbd
	keyNamesMask   = 1 << 9  // XkbKeyNamesMask
	keySymbolsMask = 1 << 1  // XkbKeySymsMask
	groupNamesMask = 1 << 12 // XkbGroupNamesMask

	maxAtomName = 1 << 12 // Bound untrusted atom names read from the server.
)

// Prefixes of XkbDescRec and XkbNamesRec through the physical key names.
type xKeyboard struct {
	_           uintptr
	_, _        uint16
	first, last uint8
	_           [4]uintptr
	names       *xNames
}

type xNames struct {
	_      [5 + 16 + 32]uintptr // Components, virtual modifiers and indicators.
	groups [xkbGroupCount]uintptr
	keys   *[4]byte
}

type xState struct {
	group uint8
	_     [31]byte
}

type xInput struct {
	*xConnection
	keys        map[string]uint32
	first, last int
	literal     uint32
	shift       Mod
	borrowed    map[uint32]uintptr
	groups      layoutRuntime
	reset       func() error
}

// sources lists the XKB layout groups, or selects the matching one when want
// is set. Selection outlives the connection; Session restores it on Close.
func sources(want InputSource) ([]InputSource, error) {
	if waylandActive() {
		return nil, errWaylandSources
	}

	c, err := connectX()
	if err != nil {
		return nil, err
	}
	defer c.close()

	layouts, err := c.layouts()
	if err != nil {
		return nil, err
	}
	all, err := layouts.sources(want)
	if err != nil {
		return nil, err
	}

	return all, c.check()
}

// layouts reads the group names once and binds the active-group accessors.
func (c *xConnection) layouts() (layoutRuntime, error) {
	names, err := c.groupNames()
	if err != nil {
		return layoutRuntime{}, err
	}

	return xkbRuntime(names, c.activeGroup, c.lockGroup), nil
}

func (c *xConnection) groupNames() ([xkbGroupCount]string, error) {
	var names [xkbGroupCount]string
	board := xlib.keymap(c.d, keySymbolsMask, coreKeyboard)
	if board == nil {
		return names, ErrUnsupported
	}
	defer xlib.freeKeyboard(board, 0, 1)

	status := xlib.names(c.d, groupNamesMask, board)
	if status != 0 || board.names == nil {
		return names, ErrUnsupported
	}
	for i, atom := range board.names.groups {
		names[i] = c.atomName(atom)
	}

	return names, c.check()
}

func (c *xConnection) atomName(atom uintptr) string {
	if atom == 0 {
		return ""
	}
	name := xlib.atomName(c.d, atom)
	if name == nil {
		return ""
	}
	defer xlib.free(name)

	length := 0
	for length < maxAtomName && *(*byte)(unsafe.Add(unsafe.Pointer(name), length)) != 0 {
		length++
	}

	return string(unsafe.Slice(name, length))
}

func (c *xConnection) activeGroup() (uintptr, error) {
	var state xState
	if xlib.state(c.d, coreKeyboard, &state) != 0 {
		return 0, ErrUnsupported
	}

	return uintptr(state.group), nil
}

func (c *xConnection) lockGroup(group uintptr) error {
	if xlib.lockGroup(c.d, coreKeyboard, uint32(group)) == 0 {
		return ErrUnsupported
	}

	return c.check()
}

func open(g Guard) (*Session, error) {
	if waylandActive() {
		return waylandOpen(g)
	}

	c, err := connectX()
	if err != nil {
		return nil, err
	}
	if err := c.requireTest(); err != nil {
		c.close()

		return nil, err
	}
	input := &xInput{xConnection: c, borrowed: make(map[uint32]uintptr)}
	if err := input.loadNames(); err != nil {
		c.close()

		return nil, err
	}

	input.saveLayout()

	return &Session{
		guard:   g,
		send:    input.send,
		restore: input.restore,
		choose:  input.choose,
	}, nil
}

// saveLayout remembers the active XKB group so Close can restore it. Servers
// without readable group state simply skip the restore.
func (i *xInput) saveLayout() {
	layouts, err := i.xConnection.layouts()
	if err != nil {
		return
	}
	reset, err := layouts.restore()
	if err != nil {
		return
	}
	i.groups, i.reset = layouts, reset
}

func (i *xInput) choose(src InputSource) error {
	if i.groups.list == nil {
		return ErrUnsupported
	}
	_, err := i.groups.sources(src)

	return err
}

func (i *xInput) loadNames() error {
	board := xlib.keymap(i.d, keySymbolsMask, coreKeyboard)
	if board == nil {
		return ErrUnsupported
	}
	defer xlib.freeKeyboard(board, 0, 1)
	status := xlib.names(i.d, keyNamesMask, board)
	if status != 0 || board.names == nil || board.names.keys == nil {
		return ErrUnsupported
	}
	i.first, i.last = int(board.first), int(board.last)
	i.keys = xKeyNames(unsafe.Slice(board.names.keys, i.last+1))

	return i.check()
}

func (i *xInput) send(e event) error {
	key := i.keys[positions[e.code].name]
	if e.literal != "" {
		if e.action == Down {
			r, _ := utf8.DecodeRuneInString(e.literal)
			i.literal, i.shift = i.lookup(unicodeSymbol(r))
		}
		key = i.literal
		e.mod |= i.shift
	}
	if key == 0 && e.mouse == nil && e.scroll == nil {
		return ErrUnsupported
	}

	mods := modifierPositions(e.mod)
	if e.action != Up {
		for _, p := range mods {
			if err := i.key(i.keys[p.name], Down); err != nil {
				return err
			}
		}
	}
	var err error
	switch {
	case e.mouse != nil:
		err = i.mouse(*e.mouse)
	case e.scroll != nil:
		err = i.scroll(*e.scroll)
	default:
		err = i.key(key, e.action)
	}
	if e.action != Down || err != nil {
		for _, p := range slices.Backward(mods) {
			err = errors.Join(err, i.key(i.keys[p.name], Up))
		}
	}

	return errors.Join(err, i.check())
}

func (i *xInput) key(code uint32, a KeyAction) error {
	if code == 0 {
		return ErrUnsupported
	}
	if xtest.key(i.d, code, transition(a), 0) == 0 {
		return ErrPermission
	}

	return nil
}

func transition(a KeyAction) int32 {
	if a == Down {
		return 1
	}

	return 0
}

func (i *xInput) lookup(symbol uintptr) (uint32, Mod) {
	var state xState
	if xlib.state(i.d, coreKeyboard, &state) != 0 {
		return 0, 0
	}
	key, mod := mappedSymbol(i.first, i.last, symbol, func(code uint8, level int32) uintptr {
		return xlib.symbol(i.d, code, int32(state.group), level)
	})
	if key != 0 || symbol == 0 {
		return key, mod
	}

	return i.borrow(symbol), 0
}

func (i *xInput) mapping(key uint32) []uintptr {
	var width int32
	ptr := xlib.mapping(i.d, uint8(key), 1, &width)
	if ptr == nil {
		return nil
	}
	defer xlib.free((*byte)(unsafe.Pointer(ptr)))

	return slices.Clone(unsafe.Slice(ptr, width))
}

// Keep each temporary Unicode binding stable until Close for asynchronous clients.
func (i *xInput) borrow(symbol uintptr) uint32 {
	for key, sym := range i.borrowed {
		if sym == symbol {
			return key
		}
	}
	for key := i.last; key >= i.first; key-- {
		row := i.mapping(uint32(key))
		if len(row) == 0 || slices.ContainsFunc(row, nonzero) {
			continue
		}
		row[0] = symbol
		xlib.change(i.d, int32(key), int32(len(row)), &row[0], 1)
		i.borrowed[uint32(key)] = symbol

		return uint32(key)
	}

	return 0
}

func nonzero(v uintptr) bool { return v != 0 }

func (i *xInput) restore() error {
	defer i.close()

	var layoutErr error
	if i.reset != nil {
		layoutErr = i.reset()
	}
	for key, symbol := range i.borrowed {
		row := i.mapping(key)
		if len(row) > 0 && row[0] == symbol {
			clear(row)
			xlib.change(i.d, int32(key), int32(len(row)), &row[0], 1)
		}
	}

	return errors.Join(layoutErr, i.check())
}

func (i *xInput) mouse(e MouseEvent) error {
	d, err := i.desktop()
	if err != nil {
		return err
	}
	p, err := d.pointer(e.Position, 0)
	if err != nil {
		return err
	}
	if xtest.move(i.d, -1, int32(p.X), int32(p.Y), 0) == 0 {
		return ErrPermission
	}
	if e.Action == Move || e.Action == Drag {
		return nil
	}
	const (
		left   = 1 // X core button numbering.
		middle = 2
		right  = 3
	)
	button := [...]uint32{left, right, middle}[e.Button]
	action := Up
	if e.Action == MouseDown {
		action = Down
	}
	if xtest.button(i.d, button, transition(action), 0) == 0 {
		return ErrPermission
	}

	return nil
}

func (i *xInput) scroll(e ScrollEvent) error {
	const (
		up       = 4 // X wheel buttons are consecutive up/down and left/right pairs.
		left     = 6
		maxSteps = 4096 // Bound work per guarded wheel event.
	)
	for axis, delta := range []int{e.DeltaY, e.DeltaX} {
		button := [...]uint32{up, left}[axis]
		steps := wheelSteps(delta, e.Unit)
		if steps < -maxSteps || steps > maxSteps {
			return ErrUnsupported
		}
		if steps < 0 {
			button++
			steps = -steps
		}
		for range steps {
			if xtest.button(i.d, button, 1, 0) == 0 || xtest.button(i.d, button, 0, 0) == 0 {
				return ErrPermission
			}
		}
	}

	return nil
}
