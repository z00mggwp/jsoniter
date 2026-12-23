//go:build !jsoniter_sloppy
// +build !jsoniter_sloppy

package jsoniter

import (
	"fmt"
	"unsafe"
)

func (iter *Iterator) skipNumber() {
	iter.unreadByte()
	for i := iter.head; i < iter.tail; i++ {
		switch iter.buf[i] {
		case '+', '-', '.', 'e', 'E', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			continue
		}
		number := iter.buf[iter.head:i]
		if !isValidNumber(*(*string)(unsafe.Pointer(&number))) {
			iter.ReportError("skipNumber", "invalid number")
			return
		}
		iter.head = i
		return
	}
	// the number continues in the next part of the input, or the input ends here
	str := iter.readNumberAsString()
	if !iter.failed() && !isValidNumber(str) {
		iter.ReportError("skipNumber", "invalid number")
	}
}

func (iter *Iterator) skipString() {
	if !iter.trySkipString() {
		iter.unreadByte()
		iter.ReadString()
	}
}

func (iter *Iterator) trySkipString() bool {
	for i := iter.head; i < iter.tail; i++ {
		c := iter.buf[i]
		if c == '"' {
			iter.head = i + 1
			return true // valid
		} else if c == '\\' {
			return false
		} else if c < ' ' {
			iter.ReportError("trySkipString",
				fmt.Sprintf(`invalid control character found: %d`, c))
			return true // already failed
		}
	}
	return false
}

func (iter *Iterator) skipObject() {
	iter.unreadByte()
	iter.ReadObjectCB(func(iter *Iterator, field string) bool {
		iter.Skip()
		return true
	})
}

func (iter *Iterator) skipArray() {
	iter.unreadByte()
	iter.ReadArrayCB(func(iter *Iterator) bool {
		iter.Skip()
		return true
	})
}
