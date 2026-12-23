# Changelog

## 1.1.13

First version of this fork, based on json-iterator/go v1.1.12.

- All bugs in the tables of the [README](README.md) are fixed
- `omitzero` in tags
- `MarshalIndent` and `Encoder.SetIndent` take tabs and a prefix
- `\b`, `\f` and U+FFFD are written the way encoding/json of your Go version writes them
- Needs Go 1.13
