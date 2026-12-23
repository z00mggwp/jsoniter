> **Note:** This fork is no longer actively maintained. The code and releases stay available.

[![CI](https://github.com/z00mggwp/jsoniter/actions/workflows/ci.yml/badge.svg)](https://github.com/z00mggwp/jsoniter/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

# jsoniter, maintained

A fast replacement for `encoding/json`. This is a fork of [json-iterator/go](https://github.com/json-iterator/go), which is archived. The API is the same, the bugs below are fixed.

## Take it without changing your code

The name of the module is still `github.com/json-iterator/go`, so one line in `go.mod` is enough:

```
go mod edit -replace github.com/json-iterator/go=github.com/z00mggwp/jsoniter@v1.1.13
go mod tidy
```

All imports stay as they are, and packages you depend on use the fork too. To go back, delete the `replace` line. (`go get github.com/z00mggwp/jsoniter` does not work, and `replace` only counts in the main module, so a library cannot choose the fork for its users.)

## What is fixed

`ConfigCompatibleWithStandardLibrary` is compared with `encoding/json` with [about 280 values and inputs](compat_tests/std_test.go), with Go 1.18, 1.23, 1.24 and the newest version, on amd64, 386 and arm64, with the race detector and `checkptr`. v1.1.12 differs in dozens of them ([see for yourself](https://github.com/z00mggwp/jsoniter/actions/workflows/bench.yml), job "original").

**Crashes and damaged memory**

| | Reported |
| --- | --- |
| Data race and crash when many goroutines first encode a `map[interface{}]…` | #618, #682 |
| Stack overflow for values that contain themselves. Now an error | #696 |
| Stack overflow for structs that embed each other | #718 |
| Decoding `[1]` into a `[0]T` wrote over the memory behind it | |

**Wrong results without an error**

| | Reported |
| --- | --- |
| `uint32` took 6442450943 and other numbers that are too large, `uint64` too | #693 |
| `none` or `nul` set a map, slice or pointer to nil | #720 |
| A stream could return the last digits of a number a second time | |
| `Decode` returned an error instead of `io.EOF` if the input ends with a newline | #698 |
| `Valid` said no to numbers and yes to `{"a":1}}` | #519 |
| `json.Number` took `-` and `"x"` | |
| Rest of an array kept its old values, `null` emptied a string | |
| Wrong field chosen when embedded structs have fields of the same name | |
| `Any.ToVal` lost the error | #709 |

**Wrong output**

| | Reported |
| --- | --- |
| `MarshalIndent`: maps were not aligned, tabs and prefixes caused a panic | #273, #331, #448, #604 |
| Invalid UTF-8 was written as it is with `EscapeHTML: false` | #664 |
| `omitempty` with a marshaler that has a pointer receiver | #627, #688 |
| `string` in a tag made invalid JSON for `*string`, slices and structs | |
| Output of `MarshalJSON` and `RawMessage` was not checked | |
| An `Encoder` wrote half of a value that fails, and failed for ever after that | |

New: `omitzero` works as in Go 1.24, with every version of Go (#714).

The numbers are issues of [the original project](https://github.com/json-iterator/go/issues).

## Before you switch

These changes can show in your program. They are what `encoding/json` does.

- With `ConfigCompatibleWithStandardLibrary`, an invalid `json.RawMessage` is an error. It was written as `null`.
- With the same configuration, `null` read into a `json.RawMessage` is the text `null`, not nil.
- `null` leaves a string as it is. It became `""`.
- Values that were wrong and accepted are errors now, see above.

Two differences from `encoding/json` are kept, because programs rely on them: `MarshalJSON` with a pointer receiver is also called for values in maps, and `UnmarshalJSON` is used for the keys of maps.

**Speed.** The checks are not free. Compared with v1.1.12 most operations take 1 to 6 % longer. Reading text that is not ASCII with the compatible configuration takes about 9 % longer, writing it with `ConfigFastest` about 14 %. An `Encoder` with the compatible configuration is 3 to 9 % faster and needs half of the memory. [Measured in CI](https://github.com/z00mggwp/jsoniter/actions/workflows/bench.yml), old and new code in turns on the same machine.

## Use

Replace

```go
import "encoding/json"
json.Marshal(&data)
```

with

```go
import jsoniter "github.com/json-iterator/go"

var json = jsoniter.ConfigCompatibleWithStandardLibrary
json.Marshal(&data)
```

Replace

```go
import "encoding/json"
json.Unmarshal(input, &data)
```

with

```go
import jsoniter "github.com/json-iterator/go"

var json = jsoniter.ConfigCompatibleWithStandardLibrary
json.Unmarshal(input, &data)
```

`ConfigDefault` does not sort the keys of maps and trusts what `MarshalJSON` returns. `ConfigFastest` also writes floats with 6 digits only.

## Help

Bugs that are still open in the original project are welcome here, best with an input and what `encoding/json` does with it. A new case in [std_test.go](compat_tests/std_test.go) is often one line. See [CONTRIBUTING.md](CONTRIBUTING.md).

The library was written by [Tao Wen](https://github.com/taowen) and [many others](https://github.com/json-iterator/go/graphs/contributors). MIT license.
