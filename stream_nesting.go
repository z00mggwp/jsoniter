package jsoniter

import (
	"errors"
	"unsafe"
)

var errCycle = errors.New("encountered a cycle: the value contains itself")

// Values that are nested deeper than this are remembered, as encoding/json does
const startDetectCyclesAfter = 1000

// nesting finds values that contain themselves. Without it they end the program with a stack overflow.
type nesting struct {
	depth  int
	seen   map[nestedValue]struct{}
	cyclic bool
}

type nestedValue struct {
	ptr  unsafe.Pointer
	kind int // the length of a slice, or one of these
}

const (
	nestedPtr = -1
	nestedMap = -2
)

// enter returns false if the value must not be written. Otherwise leave has to be called.
func (stream *Stream) enter(ptr unsafe.Pointer, kind int) bool {
	if stream.nesting == nil {
		stream.nesting = &nesting{}
	}
	n := stream.nesting
	if n.cyclic {
		return false
	}
	if n.depth >= startDetectCyclesAfter {
		value := nestedValue{ptr, kind}
		if _, found := n.seen[value]; found {
			n.cyclic = true
			stream.Error = errCycle
			return false
		}
		if n.seen == nil {
			n.seen = map[nestedValue]struct{}{}
		}
		n.seen[value] = struct{}{}
	}
	n.depth++
	return true
}

func (stream *Stream) leave(ptr unsafe.Pointer, kind int) {
	n := stream.nesting
	n.depth--
	if n.depth >= startDetectCyclesAfter {
		delete(n.seen, nestedValue{ptr, kind})
	}
}

// addsToError tells whether the type should be added to the error.
// The path to a cycle has a thousand parts and helps nobody.
func (stream *Stream) addsToError() bool {
	return stream.nesting == nil || !stream.nesting.cyclic
}
