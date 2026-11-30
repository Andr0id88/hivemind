package antigravity

import (
	"errors"
	"time"
)

// agy's step payloads are protocol buffers without a published schema. They
// are read here by field number only, with a minimal wire-format reader: the
// field numbers that matter are named in conversation.go, where the layout
// observed in agy 1.5.9 is described.

const (
	wireVarint = 0
	wire64     = 1
	wireBytes  = 2
	wire32     = 5
)

var errWire = errors.New("not a protocol buffer message")

type field struct {
	num   int
	wire  int
	value uint64 // a varint's value
	bytes []byte // a length-delimited field's content
}

func varint(b []byte) (uint64, int) {
	var v uint64
	for i := 0; i < len(b) && i < 10; i++ {
		v |= uint64(b[i]&0x7f) << (7 * i)
		if b[i] < 0x80 {
			return v, i + 1
		}
	}
	return 0, 0
}

// fields splits one message into its fields, in order. A message that does
// not parse to its end is an error, never a shorter list.
func fields(b []byte) ([]field, error) {
	var out []field
	for len(b) > 0 {
		key, n := varint(b)
		if n == 0 || key>>3 == 0 {
			return nil, errWire
		}
		b = b[n:]
		f := field{num: int(key >> 3), wire: int(key & 7)}
		switch f.wire {
		case wireVarint:
			v, n := varint(b)
			if n == 0 {
				return nil, errWire
			}
			f.value, b = v, b[n:]
		case wire64:
			if len(b) < 8 {
				return nil, errWire
			}
			b = b[8:]
		case wire32:
			if len(b) < 4 {
				return nil, errWire
			}
			b = b[4:]
		case wireBytes:
			l, n := varint(b)
			if n == 0 || uint64(len(b)-n) < l {
				return nil, errWire
			}
			f.bytes, b = b[n:n+int(l)], b[n+int(l):]
		default:
			return nil, errWire
		}
		out = append(out, f)
	}
	return out, nil
}

// get follows a path of field numbers through nested messages and returns
// the first field found at its end.
func get(b []byte, path ...int) (field, bool, error) {
	fs, err := fields(b)
	if err != nil {
		return field{}, false, err
	}
	for _, f := range fs {
		if f.num != path[0] {
			continue
		}
		if len(path) == 1 {
			return f, true, nil
		}
		if f.wire != wireBytes {
			return field{}, false, errWire
		}
		return get(f.bytes, path[1:]...)
	}
	return field{}, false, nil
}

// all is every field numbered num at the end of path, for a repeated field.
func all(b []byte, num int, path ...int) ([]field, error) {
	if len(path) > 0 {
		f, ok, err := get(b, path...)
		if err != nil || !ok {
			return nil, err
		}
		b = f.bytes
	}
	fs, err := fields(b)
	if err != nil {
		return nil, err
	}
	var out []field
	for _, f := range fs {
		if f.num == num {
			out = append(out, f)
		}
	}
	return out, nil
}

// text is the string at path, "" when absent.
func text(b []byte, path ...int) (string, error) {
	f, ok, err := get(b, path...)
	if err != nil || !ok {
		return "", err
	}
	if f.wire != wireBytes {
		return "", errWire
	}
	return string(f.bytes), nil
}

// timestamp is a google.protobuf.Timestamp (1 seconds, 2 nanos) at path,
// zero when absent.
func timestamp(b []byte, path ...int) (time.Time, error) {
	f, ok, err := get(b, path...)
	if err != nil || !ok {
		return time.Time{}, err
	}
	if f.wire != wireBytes {
		return time.Time{}, errWire
	}
	var sec, nsec uint64
	fs, err := fields(f.bytes)
	if err != nil {
		return time.Time{}, err
	}
	for _, x := range fs {
		switch x.num {
		case 1:
			sec = x.value
		case 2:
			nsec = x.value
		}
	}
	return time.Unix(int64(sec), int64(nsec)).UTC(), nil
}
