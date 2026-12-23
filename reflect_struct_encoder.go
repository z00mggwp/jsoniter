package jsoniter

import (
	"fmt"
	"github.com/modern-go/reflect2"
	"io"
	"reflect"
	"unsafe"
)

func encoderOfStruct(ctx *ctx, typ reflect2.Type) ValEncoder {
	structDescriptor := describeStruct(ctx, typ)
	finalOrderedFields := []structFieldTo{}
	for _, field := range visibleFields(ctx.frozenConfig, structDescriptor.Fields, func(b *Binding) []string { return b.ToNames }) {
		finalOrderedFields = append(finalOrderedFields, structFieldTo{
			encoder: field.binding.Encoder.(*structFieldEncoder),
			toName:  field.name,
		})
	}
	if len(finalOrderedFields) == 0 {
		return &emptyStructEncoder{}
	}
	return &structEncoder{typ, finalOrderedFields}
}

func createCheckIsEmpty(ctx *ctx, typ reflect2.Type) checkIsEmpty {
	encoder := createEncoderOfNative(ctx, typ)
	if encoder != nil {
		return encoder
	}
	kind := typ.Kind()
	switch kind {
	case reflect.Interface:
		return &dynamicEncoder{typ}
	case reflect.Struct:
		return &structEncoder{typ: typ}
	case reflect.Array:
		return &arrayEncoder{}
	case reflect.Slice:
		return &sliceEncoder{}
	case reflect.Map:
		return encoderOfMap(ctx, typ)
	case reflect.Ptr:
		return &OptionalEncoder{}
	default:
		return &lazyErrorEncoder{err: fmt.Errorf("unsupported type: %v", typ)}
	}
}

type namedBinding struct {
	binding *Binding
	name    string
}

// visibleFields leaves out the fields that others hide. These are the rules of Go and encoding/json:
// the field that is embedded less deeply wins, then the one that has its name from a tag.
// If there are still several, none of them is used.
func visibleFields(cfg *frozenConfig, bindings []*Binding, namesOf func(*Binding) []string) []namedBinding {
	all := []namedBinding{}
	hidden := []bool{}
	sameName := map[string][]int{}
	for _, binding := range bindings {
		for _, name := range namesOf(binding) {
			all = append(all, namedBinding{binding, name})
			hidden = append(hidden, false)
			for _, other := range sameName[name] {
				hidesOther, isHidden := compareBindings(cfg, binding, all[other].binding)
				hidden[other] = hidden[other] || hidesOther
				hidden[len(all)-1] = hidden[len(all)-1] || isHidden
			}
			sameName[name] = append(sameName[name], len(all)-1)
		}
	}
	visible := all[:0]
	for i, field := range all {
		if !hidden[i] {
			visible = append(visible, field)
		}
	}
	return visible
}

func compareBindings(cfg *frozenConfig, a, b *Binding) (aHidesB, bHidesA bool) {
	if len(a.levels) != len(b.levels) {
		return len(a.levels) < len(b.levels), len(b.levels) < len(a.levels)
	}
	hasName := func(b *Binding) bool {
		tag := b.Field.Tag().Get(cfg.getTagKey())
		return tag != "" && tag[0] != ','
	}
	if hasName(a) != hasName(b) {
		return hasName(a), hasName(b)
	}
	return true, true
}

type structFieldEncoder struct {
	field        reflect2.StructField
	fieldEncoder ValEncoder
	omitempty    bool
	isZero       func(fieldPtr unsafe.Pointer) bool // only for omitzero
}

// IsZero tells whether the field should be left out because of omitzero
func (encoder *structFieldEncoder) IsZero(ptr unsafe.Pointer) bool {
	return encoder.isZero != nil && encoder.isZero(encoder.field.UnsafeGet(ptr))
}

type isZeroer interface{ IsZero() bool }

var isZeroerType = reflect.TypeOf((*isZeroer)(nil)).Elem()

// zeroCheckOf returns the check for omitzero, with the rules of Go 1.24
func zeroCheckOf(typ reflect2.Type) func(unsafe.Pointer) bool {
	t := typ.Type1()
	return func(ptr unsafe.Pointer) bool {
		v := reflect.NewAt(t, ptr).Elem()
		switch {
		case t.Implements(isZeroerType):
			if t.Kind() == reflect.Interface && (v.IsNil() || v.Elem().Kind() == reflect.Ptr && v.Elem().IsNil()) {
				return true
			}
			if t.Kind() == reflect.Ptr && v.IsNil() {
				return true
			}
			return v.Interface().(isZeroer).IsZero()
		case reflect.PtrTo(t).Implements(isZeroerType):
			return v.Addr().Interface().(isZeroer).IsZero()
		}
		return v.IsZero()
	}
}

func (encoder *structFieldEncoder) Encode(ptr unsafe.Pointer, stream *Stream) {
	fieldPtr := encoder.field.UnsafeGet(ptr)
	encoder.fieldEncoder.Encode(fieldPtr, stream)
	if stream.Error != nil && stream.Error != io.EOF && stream.addsToError() {
		stream.Error = fmt.Errorf("%s: %s", encoder.field.Name(), stream.Error.Error())
	}
}

func (encoder *structFieldEncoder) IsEmpty(ptr unsafe.Pointer) bool {
	fieldPtr := encoder.field.UnsafeGet(ptr)
	return encoder.fieldEncoder.IsEmpty(fieldPtr)
}

func (encoder *structFieldEncoder) IsEmbeddedPtrNil(ptr unsafe.Pointer) bool {
	isEmbeddedPtrNil, converted := encoder.fieldEncoder.(IsEmbeddedPtrNil)
	if !converted {
		return false
	}
	fieldPtr := encoder.field.UnsafeGet(ptr)
	return isEmbeddedPtrNil.IsEmbeddedPtrNil(fieldPtr)
}

type IsEmbeddedPtrNil interface {
	IsEmbeddedPtrNil(ptr unsafe.Pointer) bool
}

type structEncoder struct {
	typ    reflect2.Type
	fields []structFieldTo
}

type structFieldTo struct {
	encoder *structFieldEncoder
	toName  string
}

func (encoder *structEncoder) Encode(ptr unsafe.Pointer, stream *Stream) {
	isNotFirst := false
	for _, field := range encoder.fields {
		if field.encoder.omitempty && field.encoder.IsEmpty(ptr) {
			continue
		}
		if field.encoder.IsEmbeddedPtrNil(ptr) || field.encoder.IsZero(ptr) {
			continue
		}
		if isNotFirst {
			stream.WriteMore()
		} else {
			stream.WriteObjectStart()
		}
		stream.WriteObjectField(field.toName)
		field.encoder.Encode(ptr, stream)
		isNotFirst = true
	}
	if isNotFirst {
		stream.WriteObjectEnd()
	} else {
		stream.WriteEmptyObject()
	}
	if stream.Error != nil && stream.Error != io.EOF && stream.addsToError() {
		stream.Error = fmt.Errorf("%v.%s", encoder.typ, stream.Error.Error())
	}
}

func (encoder *structEncoder) IsEmpty(ptr unsafe.Pointer) bool {
	return false
}

type emptyStructEncoder struct {
}

func (encoder *emptyStructEncoder) Encode(ptr unsafe.Pointer, stream *Stream) {
	stream.WriteEmptyObject()
}

func (encoder *emptyStructEncoder) IsEmpty(ptr unsafe.Pointer) bool {
	return false
}

type stringModeNumberEncoder struct {
	elemEncoder ValEncoder
}

func (encoder *stringModeNumberEncoder) Encode(ptr unsafe.Pointer, stream *Stream) {
	stream.writeByte('"')
	encoder.elemEncoder.Encode(ptr, stream)
	stream.writeByte('"')
}

func (encoder *stringModeNumberEncoder) IsEmpty(ptr unsafe.Pointer) bool {
	return encoder.elemEncoder.IsEmpty(ptr)
}

type stringModeStringEncoder struct {
	elemEncoder ValEncoder
	cfg         *frozenConfig
}

func (encoder *stringModeStringEncoder) Encode(ptr unsafe.Pointer, stream *Stream) {
	tempStream := encoder.cfg.BorrowStream(nil)
	tempStream.Attachment = stream.Attachment
	defer encoder.cfg.ReturnStream(tempStream)
	encoder.elemEncoder.Encode(ptr, tempStream)
	stream.WriteString(string(tempStream.Buffer()))
}

func (encoder *stringModeStringEncoder) IsEmpty(ptr unsafe.Pointer) bool {
	return encoder.elemEncoder.IsEmpty(ptr)
}
