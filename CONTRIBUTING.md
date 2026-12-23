# Contributing

`encoding/json` is the referee. If `ConfigCompatibleWithStandardLibrary` does something else, that is a bug.

1. Add your value or input to one of the tables in `compat_tests/std_test.go`. It should fail.
2. Fix it, then run `go test ./...` and `gofmt -l .`
3. If you touch reading or writing, look at the workflow "Speed compared with v1.1.12" of your pull request.

The module keeps the path `github.com/json-iterator/go`. Exported names are not removed or changed.
