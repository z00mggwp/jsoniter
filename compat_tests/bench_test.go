package test

import (
	"io/ioutil"
	"strings"
	"testing"

	jsoniter "github.com/json-iterator/go"
)

type benchItem struct {
	ID    int               `json:"id"`
	Name  string            `json:"name"`
	Tags  []string          `json:"tags,omitempty"`
	Price float64           `json:"price"`
	Next  *benchItem        `json:"next,omitempty"`
	Attrs map[string]string `json:"attrs"`
}

func benchValue(name string) []benchItem {
	items := make([]benchItem, 100)
	for i := range items {
		items[i] = benchItem{ID: i * 1000, Name: name, Tags: []string{"a", "bcd", "efghijkl"}, Price: float64(i) * 1.25,
			Next: &benchItem{ID: 1, Name: "next"}, Attrs: map[string]string{"color": "red", "size": "xl"}}
	}
	return items
}

// The same file runs with the original code, see .github/workflows/bench.yml
func BenchmarkCompare(b *testing.B) {
	for _, api := range []struct {
		name string
		jsoniter.API
	}{{"compatible", jsoniter.ConfigCompatibleWithStandardLibrary}, {"default", jsoniter.ConfigDefault}, {"fastest", jsoniter.ConfigFastest}} {
		for _, text := range []struct{ name, value string }{{"ascii", strings.Repeat("some text ", 5)}, {"unicode", strings.Repeat("ağır iş ", 5)}} {
			value := benchValue(text.value)
			data, err := api.Marshal(value)
			if err != nil {
				b.Fatal(err)
			}
			name := api.name + "/" + text.name
			b.Run(name+"/marshal", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					api.Marshal(value)
				}
			})
			b.Run(name+"/encoder", func(b *testing.B) {
				b.ReportAllocs()
				enc := api.NewEncoder(ioutil.Discard)
				for i := 0; i < b.N; i++ {
					enc.Encode(value)
				}
			})
			b.Run(name+"/unmarshal", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					var v []benchItem
					api.Unmarshal(data, &v)
				}
			})
			b.Run(name+"/valid", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					api.Valid(data)
				}
			})
		}
	}
}
