# Changelog

## Unreleased

### Added

- `mango` generates a function such as `UserIndexes` with the indexes of a schema, in `user.index.autogen.go`. Indexes are declared with `Index` on a field, also of enums, or with `Indexes` on the schema for several fields.
- `static.Index` has the options `ExpireAfterSeconds`, `Filter` and `Name`.
- Text, 2dsphere, 2d and hashed indexes with the option `Type`, and wildcard indexes with fields such as `settings.$**`.

### Changed

Run `go generate` after the update, because generated code changes.

- Validators always contain `$jsonSchema`. Before, only those of schemas with `Conditions` did. Remove code that adds it, because MongoDB does not accept it twice.
- Each condition of a schema is an entry of `$and` in the validator. Before, conditions were merged, which rejected valid ones, such as two `$or`, and let a condition on `$jsonSchema` replace the schema.
- The Go type of `TypeDecimal` is `bson.Decimal128`. It was `float64`, which is stored as a double, so it did not match the validator.
- The value of a combinator spec with an `ObjectName` is in a field with that name in the validator, as in the generated Go types. Before, the validator rejected these values.
- Nested arrays are stored under the name in the schema, such as `grid`. They were stored as `Grid`, which did not match the validator. Rename the field in existing documents.

### Security

- `github.com/klauspost/compress` v1.20.2 fixes a panic when compressing messages to the server ([GO-2026-6865](https://pkg.go.dev/vuln/GO-2026-6865)).

### Fixed

- Getters of dates and binary data work for documents from the database. They returned an error or panicked.
- Lists of dates, object IDs and other types with their own encoding have the tag `opaque`, so the codec encodes and decodes them correctly.
- The codec no longer loses the content of types such as `time.Time` in structs without the tag `opaque`. Types that encode themselves keep their encoding.
- The codec inlines private embedded structs and embedded maps, and does not reject types because of private fields.
- Getters work for documents that the driver decodes to `bson.M`.
- Values of enums can contain quotes and backslashes. They were replaced with spaces.
- Fields named `type`, `name` or `2fa`, and fields that have another type in each spec of a combinator, generate valid code. Fields that would have the same Go name are an error.
- `MultipleOf` is part of the validator.
- Fields of the type `TypeObject` have the Go type `bson.D`. The generated code did not compile.
- Enums of `static.Float` can contain whole numbers. The generated code did not compile for `{1, 0.5}`.
- `tools.Copy` returns an error for values of another type. It panicked.
- The documentation describes the names that `mango` generates: `user.schema.autogen.go`, `USER_JSON_SCHEMA`, `SetName` and `GetName`. It no longer lists the flag `-nullable-items`, which does not exist.

## 0.0.2 - 2026-12-22

### Added

- JSON tags on the generated structs.

### Fixed

- Generated setters and getters for enums.

## 0.0.1 - 2026-12-08

First version.
