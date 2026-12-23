// Package test compares ConfigCompatibleWithStandardLibrary with encoding/json.
// The standard library is always right here. Only the texts of errors may be different.
package test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	jsoniter "github.com/json-iterator/go"
)

var std = jsoniter.ConfigCompatibleWithStandardLibrary

type inner struct {
	A int
	B *string `json:"b,omitempty"`
}
type node struct {
	Name string
	Next *node            `json:",omitempty"`
	Kids map[string]*node `json:",omitempty"`
}
type ptrMarshaler struct{ v int }

func (p *ptrMarshaler) MarshalJSON() ([]byte, error) { return []byte(fmt.Sprintf(`"p%d"`, p.v)), nil }

type valMarshaler struct{ v int }

func (p valMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(fmt.Sprintf(`{ "v" : %d }`, p.v)), nil
}

type textKey struct{ A, B int }

func (k textKey) MarshalText() ([]byte, error) { return []byte(fmt.Sprintf("%d-%d", k.A, k.B)), nil }
func (k *textKey) UnmarshalText(b []byte) error {
	_, err := fmt.Sscanf(string(b), "%d-%d", &k.A, &k.B)
	return err
}

type nullAware struct{ Seen string }

func (n *nullAware) UnmarshalJSON(b []byte) error { n.Seen = string(b); return nil }

type omitMarshaler struct {
	P *ptrMarshaler `json:",omitempty"`
	V valMarshaler  `json:",omitempty"`
	Q ptrMarshaler  `json:",omitempty"`
}
type tagged struct {
	Str   int       `json:"str,string"`
	F     float64   `json:"f,string"`
	B     bool      `json:"b,string"`
	S     string    `json:"s,string"`
	P     *int      `json:"p,string"`
	Dash  int       `json:"-,"`
	Skip  int       `json:"-"`
	Slice []int     `json:"slice,string"`
	PS    *string   `json:"ps,string"`
	T     time.Time `json:"t,string"`
}
type raws struct {
	R json.RawMessage
	P *json.RawMessage
}
type embedded struct {
	inner
	*node
	C int
}
type namedKey string
type named struct{ M map[namedKey]int }

func text(s string) *string { return &s }

func TestMarshalLikeStandardLibrary(t *testing.T) {
	x := 7
	big := map[string]int{}
	for i := 0; i < 1000; i++ {
		big[fmt.Sprint("key", i)] = i
	}
	cases := map[string]interface{}{
		"map string string": map[string]string{"b": "1", "a": "2"}, "map string bool": map[string]bool{"b": true, "a": false},
		"map int": map[int]string{3: "c", 1: "a", 20: "b"}, "map uint8": map[uint8]int{3: 1, 200: 2}, "big map": big,
		"map of maps": map[string]map[string][]int{"x": {"y": {1, 2}}, "a": nil}, "map any": map[string]interface{}{"z": nil, "a": 1.5, "m": []interface{}{true, "x"}},
		"nil map": map[string]int(nil), "empty map": map[string]int{}, "one": map[string]int{"a": 1}, "map text key": map[textKey]int{{2, 1}: 1, {1, 2}: 2},
		"map named key": named{map[namedKey]int{"b": 1, "a": 2}}, "map ptr": map[string]*int{"a": &x, "b": nil}, "map struct": map[string]inner{"a": {A: 1}, "b": {B: text("x")}},
		"map big value": map[string][40]int{"a": {1}, "b": {2}}, "map iface": map[string]fmt.Stringer{"a": time.Second, "b": nil},
		"struct": inner{A: 1}, "tree": &node{Name: "a", Next: &node{Name: "b"}, Kids: map[string]*node{"k": {Name: "c"}, "j": nil}},
		"embedded": embedded{inner: inner{A: 1}, node: &node{Name: "n"}, C: 3}, "embedded nil": embedded{C: 3},
		"ptr marshaler value": ptrMarshaler{1}, "ptr marshaler": &ptrMarshaler{1}, "ptr marshaler slice": []ptrMarshaler{{1}, {2}},
		"value marshaler": valMarshaler{1}, "omit marshaler ptr": &omitMarshaler{},
		"string tags nil": tagged{}, "string tags": tagged{PS: text("a\"b"), Str: 1, F: 1.5, B: true, S: "x\"y", P: &x, Dash: 4, Skip: 5, Slice: []int{1}},
		"raw empty": json.RawMessage(""), "raw html": json.RawMessage(`"<a>"`), "field html": struct {
			A int `json:"a<&>b"`
		}{1}, "all omitted": inner2{}, "omit empty": &omitted{I: 0, S: ""}, "embedded in itself": personExample(), "conflicts": conflicts{l1: l1{X: 1, Y: 2, Z: 3}, l2: l2{X: 4, Y: 5, Z: 6}},
		"deep conflicts": deep{A1: A1{X: 1, l1: l1{X: 2, Y: 3}}, l2: l2{X: 4, Y: 5}}, "recursive slice": recSlice{nil, {}, {{}}}, "recursive map": recMap{"a": {"b": nil}},
		"recursive marshaler": recMarshaler{"a": nil}, "empty array": [0]int{}, "array of structs": [2]inner{{A: 1}}, "deep list": list(3000), "raw": raws{R: json.RawMessage(`{ "a" : 1 }`)}, "raw nil": raws{}, "raw alone": json.RawMessage(nil), "raw jsoniter alone": jsoniter.RawMessage(nil),
		"raw invalid": json.RawMessage(`{a}`), "floats": []float64{0, 1, -1, 1e20, 1e21, 1e-6, 1e-7, 1.7976931348623157e308, 5e-324, 0.1, 100000000, 123456.789},
		"floats32": []float32{0, 1, 1e20, 1e21, 1e-6, 1e-7, 3.4028235e38, 0.1, 16777216}, "NaN": math.NaN(), "infinite": math.Inf(1),
		"ints": []interface{}{int8(-128), int64(math.MinInt64), uint64(math.MaxUint64), int32(math.MinInt32), uint16(65535)},
		"html": "<a href='x'>&</a>\u2028\u2029", "control": "\x00\x01\b\f\n\r\t\x1f\x7f\"\\/", "bad utf8": "a\xffb\xc0\xafc", "emoji": "ü😀", "bytes": []byte("hello"), "nil bytes": []byte(nil),
		"byte array": [3]byte{1, 2, 3}, "time": time.Date(2020, 1, 2, 3, 4, 5, 6, time.UTC), "number": json.Number("12.50"), "number empty": json.Number(""), "number bad": json.Number("x"),
		"nil": nil, "nil ptr": (*inner)(nil), "channel": make(chan int), "func": func() {}, "channel in map": map[string]interface{}{"a": make(chan int)}, "complex": complex(1, 2),
		"slice of slices": [][]int{{1}, nil, {}}, "array": [2]string{"a", "b"}, "iface slice": []interface{}{1, "a", nil, inner{}},
	}
	for name, v := range cases {
		v := v
		t.Run(name, func(t *testing.T) {
			same(t, func(m marshaler) ([]byte, error) { return m.Marshal(v) })
			for _, indent := range []string{"  ", "\t"} {
				same(t, func(m marshaler) ([]byte, error) { return m.MarshalIndent(v, "", indent) })
			}
			for _, escape := range []bool{true, false} {
				a, b := &bytes.Buffer{}, &bytes.Buffer{}
				one, two := json.NewEncoder(a), std.NewEncoder(b)
				one.SetEscapeHTML(escape)
				two.SetEscapeHTML(escape)
				errA, errB := one.Encode(v), two.Encode(v)
				if (errA == nil) != (errB == nil) || errA == nil && a.String() != b.String() {
					t.Errorf("Encoder, escape %v\nwant %.300q %v\ngot  %.300q %v", escape, a, errA, b, errB)
				}
			}
		})
	}
}

type marshaler interface {
	Marshal(interface{}) ([]byte, error)
	MarshalIndent(interface{}, string, string) ([]byte, error)
}
type standard struct{}

func (standard) Marshal(v interface{}) ([]byte, error) { return json.Marshal(v) }
func (standard) MarshalIndent(v interface{}, p, i string) ([]byte, error) {
	return json.MarshalIndent(v, p, i)
}

func same(t *testing.T, do func(marshaler) ([]byte, error)) {
	t.Helper()
	want, errA := do(standard{})
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("panic: %v\nwant %.300q %v", r, want, errA)
		}
	}()
	got, errB := do(std)
	if (errA == nil) != (errB == nil) || errA == nil && !bytes.Equal(want, got) {
		t.Errorf("\nwant %.300q %v\ngot  %.300q %v", want, errA, got, errB)
	}
}

func TestUnmarshalLikeStandardLibrary(t *testing.T) {
	seven := func() interface{} { x := 7; p := &x; return &p }
	for _, c := range []struct {
		name string
		to   func() interface{}
		in   []string
	}{
		{"any", func() interface{} { return new(interface{}) }, []string{`null`, `true`, `tru`, `1`, `-1.5e3`, `01`, `-`, `1.`, `.5`, `1e`, `+1`, `"a"`, `"\u00fc\ud83d\ude00"`, `"\ud83d"`, `"\x"`, "\"a\nb\"", "\"\xff\"", `[]`, `[1,]`, `[1 2]`, `{"a":1,"a":2}`, `{"a":1,}`, `{a:1}`, `{"a" 1}`, ` {"a" : [ {} ] } `, `1 2`, `nullx`, ``, ` `, `{`, `[`, `"`, `{"a":1}}`, `-01`, `-.5`, `[01]`, `[-]`, `[1e5,-0.5]`, `[1.2.3]`, "1\n", `1e400`}},
		{"map any", func() interface{} { m := map[string]interface{}{"old": 1}; return &m }, []string{`null`, `n`, `nope`, `nul`, `{}`, `{"a":null}`, `[]`, `"x"`, `1`, `{"old":{"a":1}}`, `abc`}},
		{"map int", func() interface{} { return &map[int]string{} }, []string{`{"1":"a","-2":"b"}`, `{"x":"a"}`, `{"1.5":"a"}`, `{"1":null}`}},
		{"embedded in itself", func() interface{} { return &Person{} }, []string{`{"Name":"a","City":"b"}`}},
		{"conflicts", func() interface{} { return &conflicts{} }, []string{`{"X":1,"Y":2,"Z":3}`}},
		{"deep conflicts", func() interface{} { return &deep{} }, []string{`{"X":1,"Y":2,"Z":3}`}},
		{"empty array", func() interface{} {
			return &struct {
				A [0]int64
				B int64
			}{B: 7}
		}, []string{`{"A":[1,2,3]}`, `{"A":[]}`}},
		{"map string", func() interface{} { return &map[string]string{} }, []string{`{null:"a"}`, `{"a":null}`, `{1:"a"}`}},
		{"map uint8", func() interface{} { return &map[uint8]int{} }, []string{`{"255":1}`, `{"256":1}`, `{"-1":1}`}},
		{"map text key", func() interface{} { return &map[textKey]int{} }, []string{`{"1-2":3}`, `{"x":3}`}},
		{"map named key", func() interface{} { return &named{} }, []string{`{"M":{"a":1,"b":2}}`}},
		{"map struct", func() interface{} { m := map[string]inner{"a": {A: 9}}; return &m }, []string{`{"a":{"b":"x"}}`, `{"a":null}`}},
		{"struct", func() interface{} { return &inner{A: 5} }, []string{`{"A":1}`, `{"a":1}`, `{"B":"x"}`, `{"b":null}`, `{"A":null}`, `{"A":"1"}`, `{"A":1.5}`, `{"A":1e2}`, `null`, `[]`, `{"x":[1,{"y":2}],"A":3}`, `{"x":[1,{"y":2],"A":3}`, `{"\u0041":3}`, `{"A":1}x`, `{"A":99999999999999999999}`}},
		{"tree", func() interface{} { return &node{} }, []string{`{"Name":"a","Next":{"Name":"b"},"Kids":{"x":{"Name":"c"},"y":null}}`}},
		{"embedded", func() interface{} { return &embedded{} }, []string{`{"A":1,"C":2}`}},
		{"string tags", func() interface{} { return &tagged{} }, []string{`{"str":"1","f":"1.5","b":"true","s":"\"x\"","p":"3","-":4}`, `{"str":1}`, `{"str":"x"}`, `{"str":""}`, `{"p":null}`, `{"str":null}`, `{"slice":[1]}`, `{"ps":"\"x\""}`, `{"ps":null}`, `{"s":null}`, `{"s":"x"}`, `{"t":"2020-01-02T03:04:05Z"}`}},
		{"raw", func() interface{} { return &raws{} }, []string{`{"R": { "a" : 1 } ,"P":3}`, `{"R":null,"P":null}`, `{"R":{]}`}},
		{"null aware", func() interface{} { return &struct{ N nullAware }{} }, []string{`{"N":null}`, `{"N":1}`}},
		{"null aware ptr", func() interface{} { return &struct{ N *nullAware }{} }, []string{`{"N":null}`, `{"N":1}`}},
		{"ptr", seven, []string{`null`, `8`, `"x"`}},
		{"int8", func() interface{} { return new(int8) }, []string{`127`, `128`, `-128`, `-129`, `1.0`, `null`, `"1"`, `-0`}},
		{"uint8", func() interface{} { return new(uint8) }, []string{`255`, `256`, `-1`}},
		{"int32", func() interface{} { return new(int32) }, []string{`2147483647`, `2147483648`, `-2147483648`, `-2147483649`, `4294967297`}},
		{"uint32", func() interface{} { return new(uint32) }, []string{`4294967295`, `4294967296`, `6442450943`, `42949672950`, `99999999999`}},
		{"int64", func() interface{} { return new(int64) }, []string{`9223372036854775807`, `9223372036854775808`, `-9223372036854775808`, `-9223372036854775809`}},
		{"uint64", func() interface{} { return new(uint64) }, []string{`18446744073709551615`, `18446744073709551616`, `184467440737095516150`, `27670116110564327424`}},
		{"float32", func() interface{} { return new(float32) }, []string{`1.5`, `3.4028235e38`, `1e39`, `-0`, `0.1`, `16777217`}},
		{"float64", func() interface{} { return new(float64) }, []string{`1.5`, `1e308`, `1e309`, `5e-324`, `123456789012345678901234567890`, `0.30000000000000004`, `1E5`, `1.e5`, `00.5`}},
		{"bool", func() interface{} { return new(bool) }, []string{`true`, `false`, `null`, `1`, `"true"`, `truex`, `fals`}},
		{"string", func() interface{} { s := "old"; return &s }, []string{`"a"`, `null`, `1`, `"\t"`, "\"\t\"", `"\u12"`, `"\/\b\f"`, `"\ud800\ud800"`, `"\udc00x"`}},
		{"bytes", func() interface{} { return new([]byte) }, []string{`"aGVsbG8="`, `"\/\/\/\/"`, `"aGVs\nbG8="`, `"aGVsbG8"`, `null`, `[1,2]`, `""`, `"!"`}},
		{"slice", func() interface{} { s := []int{9, 9, 9}; return &s }, []string{`[1]`, `[]`, `null`, `{}`, `[1,null,3]`, `[1,"a"]`}},
		{"array", func() interface{} { return &[2]int{9, 9} }, []string{`[1]`, `[1,2,3]`, `[]`, `null`, `[1,2,x]`}},
		{"number", func() interface{} { return new(json.Number) }, []string{`1`, `1.50`, `"2"`, `"x"`, `""`, `null`, `-`, `01`, `1.`, `1e5`}},
		{"time", func() interface{} { return new(time.Time) }, []string{`"2020-01-02T03:04:05Z"`, `"x"`, `null`}},
		{"iface with value", func() interface{} { var v interface{} = &inner{A: 3}; return &v }, []string{`{"b":"x"}`, `null`, `[1]`}},
	} {
		for _, in := range c.in {
			c, in := c, in
			t.Run(c.name+" "+in, func(t *testing.T) {
				want, got := c.to(), c.to()
				errA := json.Unmarshal([]byte(in), want)
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("panic: %v", r)
					}
				}()
				errB := std.Unmarshal([]byte(in), got)
				if (errA == nil) != (errB == nil) {
					t.Errorf("want error %v\ngot        %v", errA, errB)
				} else if errA == nil && !reflect.DeepEqual(want, got) {
					t.Errorf("want %s\ngot  %s", show(want), show(got))
				}
				if a, b := json.Valid([]byte(in)), std.Valid([]byte(in)); a != b {
					t.Errorf("Valid: want %v, got %v", a, b)
				}
			})
		}
	}
}

func show(v interface{}) string {
	b, _ := json.Marshal(v)
	return fmt.Sprintf("%s %#v", b, reflect.ValueOf(v).Elem())
}

func TestDecoderLikeStandardLibrary(t *testing.T) {
	for _, in := range []string{`{"A":1} {"A":2}` + "\n", "1 2 3\n\n", "[1]\n[2]", "", "\n", `{"A":1`, `1 x`} {
		read := func(d interface{ Decode(interface{}) error }) (out []string) {
			for i := 0; i < 10; i++ {
				var v interface{}
				if err := d.Decode(&v); err != nil {
					if err.Error() == "EOF" {
						return append(out, "EOF")
					}
					return append(out, "error")
				}
				out = append(out, fmt.Sprint(v))
			}
			return append(out, "endless")
		}
		want, got := read(json.NewDecoder(strings.NewReader(in))), read(std.NewDecoder(strings.NewReader(in)))
		if !reflect.DeepEqual(want, got) {
			t.Errorf("%q\nwant %q\ngot  %q", in, want, got)
		}
	}
}

type inner2 struct {
	A int     `json:",omitempty"`
	B *string `json:",omitempty"`
}
type ptrString string

func (p *ptrString) MarshalJSON() ([]byte, error) { return json.Marshal("<" + string(*p) + ">") }

type ptrText int

func (p *ptrText) MarshalText() ([]byte, error) { return []byte(fmt.Sprint("t", int(*p))), nil }

type omitted struct {
	I interface{}     `json:",omitempty"`
	S ptrString       `json:",omitempty"`
	T ptrText         `json:",omitempty"`
	A [0]int          `json:",omitempty"`
	M map[string]int  `json:",omitempty"`
	R json.RawMessage `json:",omitempty"`
	N json.Number     `json:",omitempty"`
}
type Address struct {
	City string
	*Person
}
type Person struct {
	Name string
	*Address
}

func personExample() interface{} {
	a := &Address{City: "X"}
	p := &Person{Name: "Alice", Address: a}
	a.Person = p
	return p
}

type l1 struct {
	X int
	Y int `json:"Y"`
	Z int `json:",omitempty"`
}
type l2 struct{ X, Y, Z int }
type conflicts struct {
	l1
	l2
}
type A1 struct {
	X int `json:"X"`
	l1
}
type deep struct {
	A1
	l2
}
type recSlice []recSlice
type recMap map[string]recMap
type recMarshaler map[string]recMarshaler

func (r recMarshaler) MarshalJSON() ([]byte, error) { return []byte(fmt.Sprint(len(r))), nil }

func list(n int) *node {
	var first *node
	for i := 0; i < n; i++ {
		first = &node{Next: first}
	}
	return first
}

// A value that contains itself is an error, not the end of the program
func TestCycles(t *testing.T) {
	n := &node{Name: "a"}
	n.Next = &node{Next: n, Kids: map[string]*node{"x": n, "y": n}}
	m := map[string]interface{}{}
	m["a"], m["b"] = m, m
	s := []interface{}{nil, nil}
	s[0], s[1] = s, s
	for _, v := range []interface{}{n, *n, m, s} {
		for _, api := range []jsoniter.API{std, jsoniter.ConfigDefault, jsoniter.ConfigFastest} {
			if b, err := api.Marshal(v); err == nil || len(err.Error()) > 3000 {
				t.Errorf("%T: %d bytes, error %.200v", v, len(b), err)
			}
			// the stream is used again
			if b, err := api.Marshal(list(1500)); err != nil || len(b) < 1500 {
				t.Error(err)
			}
		}
	}
}

func TestInvalidNullChangesNothing(t *testing.T) {
	m, s, x := map[string]int{"a": 1}, []int{1}, 1
	p := &x
	for _, in := range []string{"none", "nul", "n"} {
		for _, to := range []interface{}{&m, &s, &p} {
			if err := std.Unmarshal([]byte(in), to); err == nil {
				t.Errorf("no error for %q", in)
			}
		}
	}
	if m == nil || s == nil || p == nil {
		t.Error("became nil", m, s, p)
	}
}

type always struct{ A int }

func (always) IsZero() bool { return true }

type byPtr struct{ A int }

func (b *byPtr) IsZero() bool { return b.A == 5 }

func TestOmitZero(t *testing.T) {
	type in struct {
		E int `json:",omitzero"`
	}
	type zero struct {
		A int                        `json:"a,omitzero"`
		B time.Time                  `json:"b,omitzero"`
		C []int                      `json:"c,omitzero"`
		D always                     `json:"d,omitzero"`
		P byPtr                      `json:"p,omitzero"`
		Q *always                    `json:"q,omitzero"`
		I interface{ IsZero() bool } `json:"i,omitzero"`
		S struct{ X, Y int }         `json:"s,omitzero"`
		in
	}
	for _, c := range []struct {
		v    zero
		want string
	}{
		{zero{}, `{"p":{"A":0}}`},
		{zero{A: 1, C: []int{}, P: byPtr{5}, D: always{1}, S: struct{ X, Y int }{0, 1}, in: in{2}}, `{"a":1,"c":[],"s":{"X":0,"Y":1},"E":2}`},
	} {
		if b, err := std.Marshal(&c.v); err != nil || string(b) != c.want {
			t.Errorf("want %s\ngot  %s %v", c.want, b, err)
		}
	}
}

// One byte at a time: every value has to survive the borders between two parts of the input
func TestSmallReads(t *testing.T) {
	in := `{"a":"x\u00fcy","n":[10,-1.5e3,0,123456789012],"r":{"q":[1,2]}} 100 "end" -20`
	type value struct {
		A string
		N []float64
		R json.RawMessage
	}
	for _, size := range []int{1, 2, 3, 7, 64} {
		dec := std.NewDecoder(&small{strings.NewReader(in), size})
		var v value
		var a, c int
		var b string
		for _, to := range []interface{}{&v, &a, &b, &c} {
			if err := dec.Decode(to); err != nil {
				t.Fatal(size, err)
			}
		}
		if v.A != "xüy" || fmt.Sprint(v.N) != "[10 -1500 0 1.23456789012e+11]" || string(v.R) != `{"q":[1,2]}` || a != 100 || b != "end" || c != -20 {
			t.Error(size, v, string(v.R), a, b, c)
		}
		if err := dec.Decode(&a); err != io.EOF {
			t.Error("want EOF, got", err)
		}
		var raw json.RawMessage
		if err := std.NewDecoder(&small{strings.NewReader("12345"), size}).Decode(&raw); err != nil || string(raw) != "12345" {
			t.Errorf("%d: %q %v", size, raw, err)
		}
	}
}

type small struct {
	r    io.Reader
	size int
}

func (s *small) Read(p []byte) (int, error) {
	if len(p) > s.size {
		p = p[:s.size]
	}
	return s.r.Read(p)
}

func TestReadStringAsSlice(t *testing.T) {
	for _, size := range []int{1, 100} {
		iter := jsoniter.Parse(std, &small{strings.NewReader(`"a\"b\u00fc" "plain" 1`), size}, 16)
		a := string(iter.ReadStringAsSlice())
		b := string(iter.ReadStringAsSlice())
		if a != `a\"b\u00fc` || b != "plain" || iter.ReadInt() != 1 {
			t.Errorf("%q %q %v", a, b, iter.Error)
		}
	}
}

func TestAnyKeepsErrors(t *testing.T) {
	api := jsoniter.Config{DisallowUnknownFields: true}.Froze()
	for in, to := range map[string]interface{}{`{"bar":true}`: &struct{ Foo string }{}, `["a"]`: &[]int{}} {
		any := api.Get([]byte(in))
		any.ToVal(to)
		if any.LastError() == nil {
			t.Error("no error for", in)
		}
	}
}

// The one difference that is kept: MarshalJSON of a pointer is also called where encoding/json
// cannot get a pointer. Programs rely on it.
func TestPointerReceiversAreAlwaysCalled(t *testing.T) {
	b, err := std.Marshal(map[string]ptrMarshaler{"a": {1}})
	if err != nil || string(b) != `{"a":"p1"}` {
		t.Errorf("%s %v", b, err)
	}
}

// Nothing of a value that fails is written, the next one is fine
func TestEncoderAfterError(t *testing.T) {
	var buf bytes.Buffer
	enc := std.NewEncoder(&buf)
	if enc.Encode([]interface{}{1, make(chan int)}) == nil {
		t.Error("no error")
	}
	enc.SetIndent(">", "\t")
	if err := enc.Encode([]int{1}); err != nil || buf.String() != "[\n>\t1\n>]\n" {
		t.Errorf("%q %v", buf.String(), err)
	}
}

// Many goroutines use a type for the first time
func TestFirstUseAtTheSameTime(t *testing.T) {
	for round := 0; round < 20; round++ {
		api := jsoniter.Config{SortMapKeys: true, EscapeHTML: true}.Froze()
		var wait sync.WaitGroup
		for i := 0; i < 16; i++ {
			wait.Add(1)
			go func() {
				defer wait.Done()
				if _, err := api.Marshal(map[interface{}]interface{}{"a": &node{Kids: map[string]*node{"x": {}}}, 1: 2}); err != nil {
					t.Error(err)
				}
				var n node
				if err := api.Unmarshal([]byte(`{"Kids":{"a":{"Name":"x"}}}`), &n); err != nil || n.Kids["a"].Name != "x" {
					t.Error(n, err)
				}
			}()
		}
		wait.Wait()
	}
}
