package dbus

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// DBus protocol constants.
const (
	dbusProtocolVersion byte = 1
	dbusLittleEndian    byte = 'l'
	dbusMaxMessageBytes      = 128 * 1024 * 1024
	dbusMaxArrayBytes        = 64 * 1024 * 1024
)

// MessageType identifies a D-Bus message kind.
type MessageType uint8

const (
	TypeInvalid      MessageType = 0
	TypeMethodCall   MessageType = 1
	TypeMethodReturn MessageType = 2
	TypeError        MessageType = 3
	TypeSignal       MessageType = 4
)

// Message flags.
const (
	FlagNoReplyExpected uint8 = 1 << 0
	FlagNoAutoStart     uint8 = 1 << 1
)

// HeaderField identifies standard D-Bus header fields.
type HeaderField uint8

const (
	FieldPath        HeaderField = 1
	FieldInterface   HeaderField = 2
	FieldMember      HeaderField = 3
	FieldErrorName   HeaderField = 4
	FieldReplySerial HeaderField = 5
	FieldDestination HeaderField = 6
	FieldSender      HeaderField = 7
	FieldSignature   HeaderField = 8
)

// ObjectPath represents a D-Bus object path ('o').
type ObjectPath string

// Signature represents a D-Bus type signature ('g').
type Signature string

// Variant represents a D-Bus variant ('v') holding a signature and value.
type Variant struct {
	Signature string
	Value     any
}

// Message represents a decoded or outgoing D-Bus wire message.
type Message struct {
	Type        MessageType
	Flags       uint8
	Serial      uint32
	Path        ObjectPath
	Interface   string
	Member      string
	ErrorName   string
	ReplySerial uint32
	Destination string
	Sender      string
	Signature   Signature
	Body        []byte
}

// Encoder encodes D-Bus values in little-endian wire format.
type Encoder struct {
	buf []byte
}

// NewEncoder creates a new little-endian D-Bus encoder.
func NewEncoder() *Encoder {
	return &Encoder{}
}

// Bytes returns the encoded wire bytes.
func (e *Encoder) Bytes() []byte {
	return e.buf
}

// Align pads the buffer with zero bytes up to an n-byte boundary (n must be 1, 2, 4, or 8).
func (e *Encoder) Align(n int) {
	if n <= 1 {
		return
	}
	rem := len(e.buf) % n
	if rem == 0 {
		return
	}
	pad := n - rem
	for range pad {
		e.buf = append(e.buf, 0)
	}
}

func (e *Encoder) WriteUint8(v byte) {
	e.buf = append(e.buf, v)
}

func (e *Encoder) WriteBool(v bool) {
	e.Align(4)
	var u uint32
	if v {
		u = 1
	}
	e.buf = binary.LittleEndian.AppendUint32(e.buf, u)
}

func (e *Encoder) WriteInt16(v int16) {
	e.Align(2)
	e.buf = binary.LittleEndian.AppendUint16(e.buf, uint16(v))
}

func (e *Encoder) WriteUint16(v uint16) {
	e.Align(2)
	e.buf = binary.LittleEndian.AppendUint16(e.buf, v)
}

func (e *Encoder) WriteInt32(v int32) {
	e.Align(4)
	e.buf = binary.LittleEndian.AppendUint32(e.buf, uint32(v))
}

func (e *Encoder) WriteUint32(v uint32) {
	e.Align(4)
	e.buf = binary.LittleEndian.AppendUint32(e.buf, v)
}

func (e *Encoder) WriteInt64(v int64) {
	e.Align(8)
	e.buf = binary.LittleEndian.AppendUint64(e.buf, uint64(v))
}

func (e *Encoder) WriteUint64(v uint64) {
	e.Align(8)
	e.buf = binary.LittleEndian.AppendUint64(e.buf, v)
}

func (e *Encoder) WriteFloat64(v float64) {
	e.Align(8)
	e.buf = binary.LittleEndian.AppendUint64(e.buf, math.Float64bits(v))
}

func (e *Encoder) WriteString(s string) {
	e.Align(4)
	e.buf = binary.LittleEndian.AppendUint32(e.buf, uint32(len(s)))
	e.buf = append(e.buf, s...)
	e.buf = append(e.buf, 0)
}

func (e *Encoder) WriteObjectPath(p ObjectPath) {
	e.WriteString(string(p))
}

func (e *Encoder) WriteSignature(sig Signature) {
	if len(sig) > 255 {
		sig = sig[:255]
	}
	e.buf = append(e.buf, byte(len(sig)))
	e.buf = append(e.buf, sig...)
	e.buf = append(e.buf, 0)
}

// WriteArray encodes a D-Bus array with element alignment elemAlign.
// Per the D-Bus specification, alignment padding for the first element is emitted
// after the 4-byte length even when the array is empty.
func (e *Encoder) WriteArray(elemAlign int, fn func(e *Encoder)) {
	e.Align(4)
	lenOff := len(e.buf)
	e.buf = append(e.buf, 0, 0, 0, 0)
	e.Align(elemAlign)
	start := len(e.buf)
	if fn != nil {
		fn(e)
	}
	byteLen := uint32(len(e.buf) - start)
	binary.LittleEndian.PutUint32(e.buf[lenOff:lenOff+4], byteLen)
}

// WriteStruct encodes a D-Bus struct aligned on an 8-byte boundary.
func (e *Encoder) WriteStruct(fn func(e *Encoder)) {
	e.Align(8)
	if fn != nil {
		fn(e)
	}
}

// WriteDictEntry encodes a D-Bus dict entry aligned on an 8-byte boundary.
func (e *Encoder) WriteDictEntry(fn func(e *Encoder)) {
	e.Align(8)
	if fn != nil {
		fn(e)
	}
}

// WriteVariant encodes a D-Bus variant ('v').
func (e *Encoder) WriteVariant(v Variant) error {
	if v.Signature == "" {
		return errors.New("dbus: variant missing signature")
	}
	e.WriteSignature(Signature(v.Signature))
	return e.WriteValue(v.Signature, v.Value)
}

// WriteValue encodes val according to the single complete D-Bus signature sig.
func (e *Encoder) WriteValue(sig string, val any) error {
	if sig == "" {
		return errors.New("dbus: empty signature")
	}
	switch sig[0] {
	case 'y':
		v, ok := val.(byte)
		if !ok {
			return fmt.Errorf("dbus: expected byte for 'y', got %T", val)
		}
		e.WriteUint8(v)
	case 'b':
		v, ok := val.(bool)
		if !ok {
			return fmt.Errorf("dbus: expected bool for 'b', got %T", val)
		}
		e.WriteBool(v)
	case 'n':
		v, ok := val.(int16)
		if !ok {
			return fmt.Errorf("dbus: expected int16 for 'n', got %T", val)
		}
		e.WriteInt16(v)
	case 'q':
		v, ok := val.(uint16)
		if !ok {
			return fmt.Errorf("dbus: expected uint16 for 'q', got %T", val)
		}
		e.WriteUint16(v)
	case 'i':
		v, ok := val.(int32)
		if !ok {
			return fmt.Errorf("dbus: expected int32 for 'i', got %T", val)
		}
		e.WriteInt32(v)
	case 'u':
		v, ok := val.(uint32)
		if !ok {
			return fmt.Errorf("dbus: expected uint32 for 'u', got %T", val)
		}
		e.WriteUint32(v)
	case 'x':
		v, ok := val.(int64)
		if !ok {
			return fmt.Errorf("dbus: expected int64 for 'x', got %T", val)
		}
		e.WriteInt64(v)
	case 't':
		v, ok := val.(uint64)
		if !ok {
			return fmt.Errorf("dbus: expected uint64 for 't', got %T", val)
		}
		e.WriteUint64(v)
	case 'd':
		v, ok := val.(float64)
		if !ok {
			return fmt.Errorf("dbus: expected float64 for 'd', got %T", val)
		}
		e.WriteFloat64(v)
	case 's':
		v, ok := val.(string)
		if !ok {
			return fmt.Errorf("dbus: expected string for 's', got %T", val)
		}
		e.WriteString(v)
	case 'o':
		switch v := val.(type) {
		case ObjectPath:
			e.WriteObjectPath(v)
		case string:
			e.WriteObjectPath(ObjectPath(v))
		default:
			return fmt.Errorf("dbus: expected ObjectPath for 'o', got %T", val)
		}
	case 'g':
		switch v := val.(type) {
		case Signature:
			e.WriteSignature(v)
		case string:
			e.WriteSignature(Signature(v))
		default:
			return fmt.Errorf("dbus: expected Signature for 'g', got %T", val)
		}
	case 'v':
		v, ok := val.(Variant)
		if !ok {
			return fmt.Errorf("dbus: expected Variant for 'v', got %T", val)
		}
		return e.WriteVariant(v)
	case 'a':
		return e.writeArrayValue(sig[1:], val)
	case '(':
		fields, err := splitStructSignature(sig)
		if err != nil {
			return err
		}
		elems, ok := val.([]any)
		if !ok {
			return fmt.Errorf("dbus: expected []any for struct %q, got %T", sig, val)
		}
		if len(elems) != len(fields) {
			return fmt.Errorf("dbus: struct %q expects %d fields, got %d", sig, len(fields), len(elems))
		}
		e.Align(8)
		for i, fsig := range fields {
			if err := e.WriteValue(fsig, elems[i]); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("dbus: unsupported signature %q", sig)
	}
	return nil
}

func (e *Encoder) writeArrayValue(elemSig string, val any) error {
	elemAlign, err := signatureAlign(elemSig)
	if err != nil {
		return err
	}
	switch elemSig {
	case "y":
		b, ok := val.([]byte)
		if !ok {
			return fmt.Errorf("dbus: expected []byte for 'ay', got %T", val)
		}
		e.WriteArray(1, func(e *Encoder) {
			e.buf = append(e.buf, b...)
		})
		return nil
	case "s":
		ss, ok := val.([]string)
		if !ok {
			return fmt.Errorf("dbus: expected []string for 'as', got %T", val)
		}
		e.WriteArray(4, func(e *Encoder) {
			for _, s := range ss {
				e.WriteString(s)
			}
		})
		return nil
	case "as":
		aas, ok := val.([][]string)
		if !ok {
			return fmt.Errorf("dbus: expected [][]string for 'aas', got %T", val)
		}
		e.WriteArray(4, func(e *Encoder) {
			for _, ss := range aas {
				e.WriteArray(4, func(e *Encoder) {
					for _, s := range ss {
						e.WriteString(s)
					}
				})
			}
		})
		return nil
	case "i":
		is, ok := val.([]int32)
		if !ok {
			return fmt.Errorf("dbus: expected []int32 for 'ai', got %T", val)
		}
		e.WriteArray(4, func(e *Encoder) {
			for _, v := range is {
				e.WriteInt32(v)
			}
		})
		return nil
	case "u":
		us, ok := val.([]uint32)
		if !ok {
			return fmt.Errorf("dbus: expected []uint32 for 'au', got %T", val)
		}
		e.WriteArray(4, func(e *Encoder) {
			for _, v := range us {
				e.WriteUint32(v)
			}
		})
		return nil
	case "v":
		vs, ok := val.([]Variant)
		if !ok {
			return fmt.Errorf("dbus: expected []Variant for 'av', got %T", val)
		}
		e.WriteArray(1, func(e *Encoder) {
			for _, v := range vs {
				_ = e.WriteVariant(v)
			}
		})
		return nil
	case "{sv}":
		m, ok := val.(map[string]Variant)
		if !ok {
			return fmt.Errorf("dbus: expected map[string]Variant for 'a{sv}', got %T", val)
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var writeErr error
		e.WriteArray(8, func(e *Encoder) {
			for _, k := range keys {
				e.WriteDictEntry(func(e *Encoder) {
					e.WriteString(k)
					if err := e.WriteVariant(m[k]); err != nil && writeErr == nil {
						writeErr = err
					}
				})
			}
		})
		return writeErr
	default:
		items, ok := val.([]any)
		if !ok {
			return fmt.Errorf("dbus: expected []any for 'a%s', got %T", elemSig, val)
		}
		var writeErr error
		e.WriteArray(elemAlign, func(e *Encoder) {
			for _, it := range items {
				if err := e.WriteValue(elemSig, it); err != nil && writeErr == nil {
					writeErr = err
				}
			}
		})
		return writeErr
	}
}

// Decoder decodes little-endian D-Bus wire bytes.
type Decoder struct {
	data []byte
	pos  int
}

// NewDecoder returns a Decoder reading from data.
func NewDecoder(data []byte) *Decoder {
	return &Decoder{data: data}
}

// Remaining returns the number of unread bytes.
func (d *Decoder) Remaining() int {
	return len(d.data) - d.pos
}

// Align advances the cursor to an n-byte boundary.
func (d *Decoder) Align(n int) error {
	if n <= 1 {
		return nil
	}
	rem := d.pos % n
	if rem == 0 {
		return nil
	}
	pad := n - rem
	if d.pos+pad > len(d.data) {
		return io.ErrUnexpectedEOF
	}
	d.pos += pad
	return nil
}

func (d *Decoder) ReadByte() (byte, error) {
	if d.pos >= len(d.data) {
		return 0, io.ErrUnexpectedEOF
	}
	b := d.data[d.pos]
	d.pos++
	return b, nil
}

func (d *Decoder) ReadBool() (bool, error) {
	u, err := d.ReadUint32()
	if err != nil {
		return false, err
	}
	if u != 0 && u != 1 {
		return false, fmt.Errorf("dbus: invalid boolean value %d", u)
	}
	return u == 1, nil
}

func (d *Decoder) ReadInt16() (int16, error) {
	u, err := d.ReadUint16()
	return int16(u), err
}

func (d *Decoder) ReadUint16() (uint16, error) {
	if err := d.Align(2); err != nil {
		return 0, err
	}
	if d.pos+2 > len(d.data) {
		return 0, io.ErrUnexpectedEOF
	}
	v := binary.LittleEndian.Uint16(d.data[d.pos : d.pos+2])
	d.pos += 2
	return v, nil
}

func (d *Decoder) ReadInt32() (int32, error) {
	u, err := d.ReadUint32()
	return int32(u), err
}

func (d *Decoder) ReadUint32() (uint32, error) {
	if err := d.Align(4); err != nil {
		return 0, err
	}
	if d.pos+4 > len(d.data) {
		return 0, io.ErrUnexpectedEOF
	}
	v := binary.LittleEndian.Uint32(d.data[d.pos : d.pos+4])
	d.pos += 4
	return v, nil
}

func (d *Decoder) ReadInt64() (int64, error) {
	u, err := d.ReadUint64()
	return int64(u), err
}

func (d *Decoder) ReadUint64() (uint64, error) {
	if err := d.Align(8); err != nil {
		return 0, err
	}
	if d.pos+8 > len(d.data) {
		return 0, io.ErrUnexpectedEOF
	}
	v := binary.LittleEndian.Uint64(d.data[d.pos : d.pos+8])
	d.pos += 8
	return v, nil
}

func (d *Decoder) ReadFloat64() (float64, error) {
	u, err := d.ReadUint64()
	if err != nil {
		return 0, err
	}
	return math.Float64frombits(u), nil
}

func (d *Decoder) ReadString() (string, error) {
	byteLen, err := d.ReadUint32()
	if err != nil {
		return "", err
	}
	if int(byteLen) > dbusMaxArrayBytes || d.pos+int(byteLen)+1 > len(d.data) {
		return "", io.ErrUnexpectedEOF
	}
	s := string(d.data[d.pos : d.pos+int(byteLen)])
	if d.data[d.pos+int(byteLen)] != 0 {
		return "", errors.New("dbus: string missing NUL terminator")
	}
	d.pos += int(byteLen) + 1
	return s, nil
}

func (d *Decoder) ReadObjectPath() (ObjectPath, error) {
	s, err := d.ReadString()
	return ObjectPath(s), err
}

func (d *Decoder) ReadSignature() (Signature, error) {
	n, err := d.ReadByte()
	if err != nil {
		return "", err
	}
	if d.pos+int(n)+1 > len(d.data) {
		return "", io.ErrUnexpectedEOF
	}
	s := string(d.data[d.pos : d.pos+int(n)])
	if d.data[d.pos+int(n)] != 0 {
		return "", errors.New("dbus: signature missing NUL terminator")
	}
	d.pos += int(n) + 1
	return Signature(s), nil
}

// ReadArray reads a D-Bus array whose element alignment is elemAlign, invoking fn
// once per element.
func (d *Decoder) ReadArray(elemAlign int, fn func(d *Decoder) error) error {
	byteLen, err := d.ReadUint32()
	if err != nil {
		return err
	}
	if byteLen > dbusMaxArrayBytes {
		return fmt.Errorf("dbus: array byte length %d exceeds limit", byteLen)
	}
	if err := d.Align(elemAlign); err != nil {
		return err
	}
	end := d.pos + int(byteLen)
	if end > len(d.data) {
		return io.ErrUnexpectedEOF
	}
	for d.pos < end {
		if err := d.Align(elemAlign); err != nil {
			return err
		}
		before := d.pos
		if err := fn(d); err != nil {
			return err
		}
		if d.pos <= before {
			return errors.New("dbus: array element decoder made no progress")
		}
	}
	if d.pos != end {
		return fmt.Errorf("dbus: array overrun: pos=%d end=%d", d.pos, end)
	}
	return nil
}

// ReadStruct aligns on an 8-byte boundary and calls fn.
func (d *Decoder) ReadStruct(fn func(d *Decoder) error) error {
	if err := d.Align(8); err != nil {
		return err
	}
	return fn(d)
}

// ReadVariant reads a D-Bus variant ('v').
func (d *Decoder) ReadVariant() (Variant, error) {
	sig, err := d.ReadSignature()
	if err != nil {
		return Variant{}, err
	}
	val, err := d.ReadValue(string(sig))
	if err != nil {
		return Variant{}, err
	}
	return Variant{Signature: string(sig), Value: val}, nil
}

// ReadValue reads one complete value matching the D-Bus signature sig.
func (d *Decoder) ReadValue(sig string) (any, error) {
	if sig == "" {
		return nil, errors.New("dbus: empty signature")
	}
	switch sig[0] {
	case 'y':
		return d.ReadByte()
	case 'b':
		return d.ReadBool()
	case 'n':
		return d.ReadInt16()
	case 'q':
		return d.ReadUint16()
	case 'i':
		return d.ReadInt32()
	case 'u':
		return d.ReadUint32()
	case 'x':
		return d.ReadInt64()
	case 't':
		return d.ReadUint64()
	case 'd':
		return d.ReadFloat64()
	case 's':
		return d.ReadString()
	case 'o':
		return d.ReadObjectPath()
	case 'g':
		return d.ReadSignature()
	case 'v':
		return d.ReadVariant()
	case 'a':
		elemSig := sig[1:]
		elemAlign, err := signatureAlign(elemSig)
		if err != nil {
			return nil, err
		}
		switch elemSig {
		case "y":
			var out []byte
			if err := d.ReadArray(1, func(d *Decoder) error {
				b, err := d.ReadByte()
				if err != nil {
					return err
				}
				out = append(out, b)
				return nil
			}); err != nil {
				return nil, err
			}
			return out, nil
		case "s":
			var out []string
			if err := d.ReadArray(4, func(d *Decoder) error {
				s, err := d.ReadString()
				if err != nil {
					return err
				}
				out = append(out, s)
				return nil
			}); err != nil {
				return nil, err
			}
			return out, nil
		case "i":
			var out []int32
			if err := d.ReadArray(4, func(d *Decoder) error {
				v, err := d.ReadInt32()
				if err != nil {
					return err
				}
				out = append(out, v)
				return nil
			}); err != nil {
				return nil, err
			}
			return out, nil
		case "u":
			var out []uint32
			if err := d.ReadArray(4, func(d *Decoder) error {
				v, err := d.ReadUint32()
				if err != nil {
					return err
				}
				out = append(out, v)
				return nil
			}); err != nil {
				return nil, err
			}
			return out, nil
		case "v":
			var out []Variant
			if err := d.ReadArray(1, func(d *Decoder) error {
				v, err := d.ReadVariant()
				if err != nil {
					return err
				}
				out = append(out, v)
				return nil
			}); err != nil {
				return nil, err
			}
			return out, nil
		case "{sv}":
			out := make(map[string]Variant)
			if err := d.ReadArray(8, func(d *Decoder) error {
				k, err := d.ReadString()
				if err != nil {
					return err
				}
				v, err := d.ReadVariant()
				if err != nil {
					return err
				}
				out[k] = v
				return nil
			}); err != nil {
				return nil, err
			}
			return out, nil
		default:
			var out []any
			if err := d.ReadArray(elemAlign, func(d *Decoder) error {
				v, err := d.ReadValue(elemSig)
				if err != nil {
					return err
				}
				out = append(out, v)
				return nil
			}); err != nil {
				return nil, err
			}
			return out, nil
		}
	case '(':
		fields, err := splitStructSignature(sig)
		if err != nil {
			return nil, err
		}
		if err := d.Align(8); err != nil {
			return nil, err
		}
		out := make([]any, len(fields))
		for i, fsig := range fields {
			v, err := d.ReadValue(fsig)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	case '{':
		fields, err := splitDictSignature(sig)
		if err != nil {
			return nil, err
		}
		if err := d.Align(8); err != nil {
			return nil, err
		}
		k, err := d.ReadValue(fields[0])
		if err != nil {
			return nil, err
		}
		v, err := d.ReadValue(fields[1])
		if err != nil {
			return nil, err
		}
		return [2]any{k, v}, nil
	default:
		return nil, fmt.Errorf("dbus: unsupported signature %q", sig)
	}
}

func signatureAlign(sig string) (int, error) {
	if sig == "" {
		return 0, errors.New("dbus: empty signature")
	}
	switch sig[0] {
	case 'y', 'g', 'v':
		return 1, nil
	case 'n', 'q':
		return 2, nil
	case 'b', 'i', 'u', 's', 'o', 'a':
		return 4, nil
	case 'x', 't', 'd', '(', '{':
		return 8, nil
	default:
		return 0, fmt.Errorf("dbus: unsupported type %q", sig[0])
	}
}

func nextCompleteType(sig string) (string, string, error) {
	if sig == "" {
		return "", "", errors.New("dbus: empty signature")
	}
	switch sig[0] {
	case 'a':
		elem, rest, err := nextCompleteType(sig[1:])
		if err != nil {
			return "", "", err
		}
		return "a" + elem, rest, nil
	case '(':
		depth := 0
		for i := 0; i < len(sig); i++ {
			switch sig[i] {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					return sig[:i+1], sig[i+1:], nil
				}
			}
		}
		return "", "", fmt.Errorf("dbus: unterminated struct in %q", sig)
	case '{':
		depth := 0
		for i := 0; i < len(sig); i++ {
			switch sig[i] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					return sig[:i+1], sig[i+1:], nil
				}
			}
		}
		return "", "", fmt.Errorf("dbus: unterminated dict entry in %q", sig)
	default:
		return sig[:1], sig[1:], nil
	}
}

func splitStructSignature(sig string) ([]string, error) {
	if len(sig) < 3 || sig[0] != '(' || sig[len(sig)-1] != ')' {
		return nil, fmt.Errorf("dbus: invalid struct signature %q", sig)
	}
	inner := sig[1 : len(sig)-1]
	var out []string
	for inner != "" {
		part, rest, err := nextCompleteType(inner)
		if err != nil {
			return nil, err
		}
		out = append(out, part)
		inner = rest
	}
	return out, nil
}

func splitDictSignature(sig string) ([2]string, error) {
	if len(sig) < 4 || sig[0] != '{' || sig[len(sig)-1] != '}' {
		return [2]string{}, fmt.Errorf("dbus: invalid dict entry signature %q", sig)
	}
	inner := sig[1 : len(sig)-1]
	k, rest, err := nextCompleteType(inner)
	if err != nil {
		return [2]string{}, err
	}
	v, rem, err := nextCompleteType(rest)
	if err != nil {
		return [2]string{}, err
	}
	if rem != "" {
		return [2]string{}, fmt.Errorf("dbus: extra fields in dict entry %q", sig)
	}
	return [2]string{k, v}, nil
}

// MarshalMessage encodes m into a little-endian D-Bus wire message.
func MarshalMessage(m Message) ([]byte, error) {
	if m.Serial == 0 {
		return nil, errors.New("dbus: message serial must be non-zero")
	}
	if m.Type < TypeMethodCall || m.Type > TypeSignal {
		return nil, fmt.Errorf("dbus: invalid message type %d", m.Type)
	}

	e := NewEncoder()
	e.WriteUint8(dbusLittleEndian)
	e.WriteUint8(byte(m.Type))
	e.WriteUint8(m.Flags)
	e.WriteUint8(dbusProtocolVersion)
	e.WriteUint32(uint32(len(m.Body)))
	e.WriteUint32(m.Serial)

	var fieldsErr error
	e.WriteArray(8, func(e *Encoder) {
		writeField := func(code HeaderField, sig string, val any) {
			e.WriteStruct(func(e *Encoder) {
				e.WriteUint8(byte(code))
				if err := e.WriteVariant(Variant{Signature: sig, Value: val}); err != nil && fieldsErr == nil {
					fieldsErr = err
				}
			})
		}
		if m.Path != "" {
			writeField(FieldPath, "o", m.Path)
		}
		if m.Interface != "" {
			writeField(FieldInterface, "s", m.Interface)
		}
		if m.Member != "" {
			writeField(FieldMember, "s", m.Member)
		}
		if m.ErrorName != "" {
			writeField(FieldErrorName, "s", m.ErrorName)
		}
		if m.ReplySerial != 0 {
			writeField(FieldReplySerial, "u", m.ReplySerial)
		}
		if m.Destination != "" {
			writeField(FieldDestination, "s", m.Destination)
		}
		if m.Sender != "" {
			writeField(FieldSender, "s", m.Sender)
		}
		if m.Signature != "" {
			writeField(FieldSignature, "g", m.Signature)
		}
	})
	if fieldsErr != nil {
		return nil, fieldsErr
	}
	e.Align(8)
	e.buf = append(e.buf, m.Body...)
	return e.buf, nil
}

// ReadMessage reads and decodes one D-Bus wire message from r.
func ReadMessage(r *bufio.Reader) (Message, error) {
	var prefix [16]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return Message{}, err
	}
	if prefix[0] != dbusLittleEndian {
		return Message{}, fmt.Errorf("dbus: unsupported endianness %q", prefix[0])
	}
	if prefix[3] != dbusProtocolVersion {
		return Message{}, fmt.Errorf("dbus: unsupported protocol version %d", prefix[3])
	}
	bodyLen := binary.LittleEndian.Uint32(prefix[4:8])
	serial := binary.LittleEndian.Uint32(prefix[8:12])
	fieldsLen := binary.LittleEndian.Uint32(prefix[12:16])

	if fieldsLen > dbusMaxArrayBytes || bodyLen > dbusMaxMessageBytes {
		return Message{}, errors.New("dbus: message exceeds maximum size")
	}
	headerTotal := (16 + int(fieldsLen) + 7) &^ 7
	total := headerTotal + int(bodyLen)
	if total > dbusMaxMessageBytes {
		return Message{}, errors.New("dbus: message exceeds maximum size")
	}

	raw := make([]byte, total)
	copy(raw[:16], prefix[:])
	if _, err := io.ReadFull(r, raw[16:]); err != nil {
		return Message{}, err
	}

	msg := Message{
		Type:   MessageType(prefix[1]),
		Flags:  prefix[2],
		Serial: serial,
	}

	d := NewDecoder(raw[:headerTotal])
	d.pos = 12
	if err := d.ReadArray(8, func(d *Decoder) error {
		code, err := d.ReadByte()
		if err != nil {
			return err
		}
		v, err := d.ReadVariant()
		if err != nil {
			return err
		}
		switch HeaderField(code) {
		case FieldPath:
			if p, ok := v.Value.(ObjectPath); ok {
				msg.Path = p
			}
		case FieldInterface:
			if s, ok := v.Value.(string); ok {
				msg.Interface = s
			}
		case FieldMember:
			if s, ok := v.Value.(string); ok {
				msg.Member = s
			}
		case FieldErrorName:
			if s, ok := v.Value.(string); ok {
				msg.ErrorName = s
			}
		case FieldReplySerial:
			if u, ok := v.Value.(uint32); ok {
				msg.ReplySerial = u
			}
		case FieldDestination:
			if s, ok := v.Value.(string); ok {
				msg.Destination = s
			}
		case FieldSender:
			if s, ok := v.Value.(string); ok {
				msg.Sender = s
			}
		case FieldSignature:
			if g, ok := v.Value.(Signature); ok {
				msg.Signature = g
			}
		}
		return nil
	}); err != nil {
		return Message{}, err
	}

	if bodyLen > 0 {
		msg.Body = raw[headerTotal:]
	}
	return msg, nil
}

// BusAddress represents one parsed D-Bus transport entry.
type BusAddress struct {
	Transport string
	Params    map[string]string
}

// ParseBusAddress parses a DBUS_SESSION_BUS_ADDRESS string (semicolon-separated
// entries with percent-escaped parameter values).
func ParseBusAddress(raw string) ([]BusAddress, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("dbus: empty bus address")
	}
	entries := strings.Split(raw, ";")
	out := make([]BusAddress, 0, len(entries))
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		transport, rest, ok := strings.Cut(entry, ":")
		if !ok || transport == "" {
			return nil, fmt.Errorf("dbus: invalid address entry %q", entry)
		}
		params := make(map[string]string)
		if rest != "" {
			for kv := range strings.SplitSeq(rest, ",") {
				if kv == "" {
					continue
				}
				k, v, hasEq := strings.Cut(kv, "=")
				if !hasEq || k == "" {
					return nil, fmt.Errorf("dbus: invalid address parameter %q", kv)
				}
				unescaped, err := unescapeBusValue(v)
				if err != nil {
					return nil, fmt.Errorf("dbus: invalid escaped value %q: %w", v, err)
				}
				params[k] = unescaped
			}
		}
		out = append(out, BusAddress{
			Transport: transport,
			Params:    params,
		})
	}
	if len(out) == 0 {
		return nil, errors.New("dbus: no valid bus addresses found")
	}
	return out, nil
}

func unescapeBusValue(s string) (string, error) {
	if !strings.ContainsRune(s, '%') {
		return s, nil
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' {
			if i+2 >= len(s) {
				return "", errors.New("truncated percent escape")
			}
			hi, ok1 := unhex(s[i+1])
			lo, ok2 := unhex(s[i+2])
			if !ok1 || !ok2 {
				return "", errors.New("invalid hex digit in percent escape")
			}
			b.WriteByte((hi << 4) | lo)
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String(), nil
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func defaultSessionBusAddress() string {
	if addr := strings.TrimSpace(os.Getenv("DBUS_SESSION_BUS_ADDRESS")); addr != "" {
		return addr
	}
	if dir := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); dir != "" {
		return "unix:path=" + filepath.Join(dir, "bus")
	}
	return fmt.Sprintf("unix:path=/run/user/%d/bus", os.Getuid())
}

// DialSessionBus connects to the Linux D-Bus session bus and completes SASL EXTERNAL auth.
func DialSessionBus() (net.Conn, *bufio.Reader, error) {
	addrs, err := ParseBusAddress(defaultSessionBusAddress())
	if err != nil {
		return nil, nil, err
	}
	var lastErr error
	for _, addr := range addrs {
		if addr.Transport != "unix" {
			lastErr = fmt.Errorf("dbus: unsupported transport %q", addr.Transport)
			continue
		}
		var networkAddr string
		switch {
		case addr.Params["path"] != "":
			networkAddr = addr.Params["path"]
		case addr.Params["abstract"] != "":
			networkAddr = "@" + addr.Params["abstract"]
		case addr.Params["runtime"] == "yes":
			if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
				networkAddr = filepath.Join(dir, "bus")
			}
		}
		if networkAddr == "" {
			lastErr = errors.New("dbus: unix address missing path or abstract")
			continue
		}
		conn, derr := net.Dial("unix", networkAddr)
		if derr != nil {
			lastErr = derr
			continue
		}
		br, aerr := AuthenticateExternal(conn, os.Getuid())
		if aerr != nil {
			_ = conn.Close()
			lastErr = aerr
			continue
		}
		return conn, br, nil
	}
	if lastErr == nil {
		lastErr = errors.New("dbus: no usable session bus address")
	}
	return nil, nil, lastErr
}

// AuthenticateExternal performs the D-Bus SASL EXTERNAL handshake on conn for uid,
// returning a buffered reader aligned at the start of the binary D-Bus stream.
func AuthenticateExternal(conn net.Conn, uid int) (*bufio.Reader, error) {
	uidHex := hex.EncodeToString([]byte(strconv.Itoa(uid)))
	authLine := fmt.Sprintf("\x00AUTH EXTERNAL %s\r\n", uidHex)
	if _, err := io.WriteString(conn, authLine); err != nil {
		return nil, fmt.Errorf("dbus: sasl write AUTH: %w", err)
	}
	br := bufio.NewReader(conn)
	line, err := br.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("dbus: sasl read response: %w", err)
	}
	if !strings.HasPrefix(line, "OK ") {
		return nil, fmt.Errorf("dbus: sasl auth rejected: %q", strings.TrimSpace(line))
	}
	if _, err := io.WriteString(conn, "BEGIN\r\n"); err != nil {
		return nil, fmt.Errorf("dbus: sasl write BEGIN: %w", err)
	}
	return br, nil
}
