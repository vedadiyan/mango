# Mango

[![Go Reference](https://pkg.go.dev/badge/github.com/vedadiyan/mango.svg)](https://pkg.go.dev/github.com/vedadiyan/mango)
[![Test](https://github.com/vedadiyan/mango/actions/workflows/test.yml/badge.svg)](https://github.com/vedadiyan/mango/actions/workflows/test.yml)
[![Go Version](https://img.shields.io/badge/go-1.27.1%2B-00ADD8?logo=go)](go.mod)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)

Mango is a schema-first toolkit for MongoDB in Go. You describe a collection
once, as Go code, and Mango generates both the Go types you program against
and the `$jsonSchema` validator MongoDB enforces, so the two cannot drift
apart.

> **Status: alpha.** APIs may change between releases. Code generation runs
> through the `mango` command, usually from `go generate`.
> See [Project status](#project-status).

## Table of contents

- [Why Mango](#why-mango)
- [Features](#features)
- [Requirements](#requirements)
- [Installation](#installation)
- [Quick start](#quick-start)
- [Concepts](#concepts)
- [Project status](#project-status)
- [Project layout](#project-layout)
- [Development](#development)
- [Contributing](#contributing)
- [Code of conduct](#code-of-conduct)
- [Security](#security)
- [License](#license)

## Why Mango

In most Go projects that use MongoDB, three things describe the same data:
the Go structs, the collection's validator (if there is one) and the
documentation. They are written by hand and drift apart, and the drift is
found in production.

Mango makes the schema the single source of truth:

- **Schemas are Go code.** They are checked by the compiler and supported by
  editors and refactoring tools, with no new language to learn. Schemas are
  read from source and never executed.
- **Types and validator come from the same schema.** Field names, types,
  required fields and enum values match by construction.
- **Documents are composed from typed fields.** Every field is generated as a
  small embeddable struct, so projections and partial documents are plain Go
  structs that the compiler checks, and Mango's codec stores embedded fields
  inline.

## Features

- Declarative schema DSL (`static`): scalars, objects, arrays, enums,
  `OneOf`/`AnyOf`/`AllOf`/`Not` combinators, dependencies and query
  conditions.
- Generation of Go document types with typed setters and getters, field-name
  helpers and embeddable field structs.
- Generation of MongoDB `$jsonSchema` validators, including query conditions.
- Generation of indexes: compound, unique, sparse, partial, expiring, text,
  geospatial, hashed and wildcard.
- A BSON codec (`codec`) that inlines embedded structs without
  `bson:",inline"` tags, with configurable handling of circular types.
- Type-level tags through `mango.Metadata`.
- A thin wrapper around the official driver (`driver`) with functional
  options, a client-wide BSON registry and typed collections that register
  the auto-inlining codec for their document type.

## Requirements

- Go 1.27.1 or later
- MongoDB Go driver v2.9.1 or later (`go.mongodb.org/mongo-driver/v2`)
- MongoDB 5.0 or later for validators with detailed error reporting

## Installation

```sh
go get github.com/vedadiyan/mango
```

## Quick start

### 1. Declare a schema

A schema is an exported function that returns a `static.Schema` literal.
Return a string first to name the schema explicitly; otherwise the name is
the function name without its `Define` prefix.

```go
package schemas

import "github.com/vedadiyan/mango/static"

// DefineUser declares the users collection.
func DefineUser() (string, static.Schema) {
	return "User", static.Schema{
		Title: "User",
		Properties: static.Properties{
			"name": static.Scalar{Type: []static.BasicType{static.TypeString}, Required: true, MaxLen: 64},
			"age":  static.Scalar{Type: []static.BasicType{static.TypeInt}, Min: 0},
			"role": static.Enum[static.String]{Enum: []static.String{"admin", "member"}, Required: true},
		},
		Conditions: static.Conditions{
			{"age": static.Condition{"$gte": 18}},
		},
	}
}
```

Values must be literals or constants, because schemas are read from source.

### 2. Generate the validator and Go types

From the schema above, Mango produces this validator:

```json
{
  "$jsonSchema": {
    "title": "User",
    "properties": {
      "age":  { "bsonType": ["int"], "minimum": 0 },
      "name": { "bsonType": ["string"], "maxLength": 64 },
      "role": { "enum": ["admin", "member"] }
    },
    "required": ["name", "role"]
  },
  "$and": [{ "age": { "$gte": 18 } }]
}
```

and Go code along these lines:

```go
type User bson.D

func NewUser() User
func (x User) SetName(v string) User
func (x User) GetName() (string, error)
func (x User) SetAge(v *int32) User // optional fields are pointers
func UserNameName() string              // "name": the field's BSON key

// One embeddable struct per field.
type UserNameSpecs struct {
	Name string `bson:"name" json:"name"`
}
```

#### Running the generator

Add a `go:generate` directive to the file that declares the schemas:

```go
package schemas

import "github.com/vedadiyan/mango/static"

//go:generate go run github.com/vedadiyan/mango/cmd/mango

func DefineUser() (string, static.Schema) { /* ... */ }
```

or register `mango` as a tool once and use `go tool`:

```sh
go get -tool github.com/vedadiyan/mango/cmd/mango
```

```go
//go:generate go tool mango
```

Then run `go generate ./...`. For each schema in the file, `mango` writes
next to it:

| File | Contents |
|---|---|
| `user.autogen.go` | The Go types, setters, getters and field structs. |
| `user.schema.autogen.go` | `const USER_JSON_SCHEMA`, the validator as JSON. |
| `user.index.autogen.go` | `func UserIndexes`, the indexes of the collection |

File names are the snake_case schema names. Output is deterministic, so
regenerating unchanged schemas leaves the files unchanged.

| Flag | Default | Effect |
|---|---|---|
| `-out dir` | the schema file's directory | Where to write generated files. |
| `-package name` | `$GOPACKAGE`, else the schema file's package | Package of the generated code. |
| `-validator` | `true` | Generate the validator constants. |
| `-indexes` | `true` | Generate the index functions. |

Without file arguments `mango` reads `$GOFILE`, which `go generate` sets;
`mango [flags] file ...` works outside `go generate` too. The constant is a
complete validator that already contains `$jsonSchema`, so do not add it. The
`Conditions` are listed under `$and`, so documents must match the schema and
every condition. Use the constant when creating the collection:

```go
var validator bson.M
if err := bson.UnmarshalExtJSON([]byte(schemas.USER_JSON_SCHEMA), false, &validator); err != nil {
	log.Fatal(err)
}
err := db.Unwrap().CreateCollection(ctx, "users",
	options.CreateCollection().SetValidator(validator))
```

Then create the indexes:

```go
if indexes := schemas.UserIndexes(); len(indexes) != 0 {
	if _, err := users.Indexes().CreateMany(ctx, indexes); err != nil {
		log.Fatal(err)
	}
}
```

See [Indexes](#indexes) for how to declare them.

### 3. Build documents and queries

```go
user := schemas.NewUser().
	SetName("Ada").
	SetAge(&age)

filter := bson.M{schemas.UserNameName(): "Ada"} // renaming the field breaks the build, not the query
```

### 4. Compose documents from fields

Embed the generated field structs to describe exactly the shape you need,
then register an auto-inlining codec so the embedded fields are stored as
top-level keys:

```go
type UserCard struct {
	schemas.UserNameSpecs
	schemas.UserRoleSpecs
}

registry := bson.NewRegistry()
if err := codec.RegisterCodec[UserCard](registry); err != nil {
	log.Fatal(err)
}

client, err := mongo.Connect(options.Client().
	ApplyURI("mongodb://localhost:27017").
	SetRegistry(registry))
```

A `UserCard` is now stored as `{ "name": …, "role": … }` and decoded the same
way.

### 5. Use typed collections

The `driver` package does the registration for you. `Collection[T]`
registers the auto-inlining codec for `T` in the registry the first time `T`
is used with it, and returns a collection whose methods take and return `T`:

```go
client, err := driver.Connect("mongodb://localhost:27017")
if err != nil {
	log.Fatal(err)
}
defer client.Disconnect(ctx)

cards, err := client.Database("app").Collection[UserCard]("users")
if err != nil {
	log.Fatal(err)
}

_, err = cards.InsertOne(ctx, card)
found, err := cards.FindOne(ctx, bson.D{{Key: "name", Value: "alice"}})

cursor, err := cards.Find(ctx, bson.D{})
for card, err := range cursor.Documents(ctx) {
	// ...
}
```

Only struct types get a codec; the `bson.D` based types generated by Mango
are encoded by the registry's existing codecs. Pointer document types are
rejected with `driver.ErrPointerDocument`. Use `driver.AggregateAs[R]` when an
aggregation's output has a different shape, and `Unwrap` on any handle to
reach the official driver.

The codec is registered in the collection's registry: the one set with
`WithCollectionRegistry`, else `WithDatabaseRegistry`, else the client's. Set
the circular reference policy with `WithCollectionCircRefPolicy`; a type
keeps the policy it was first registered with in a registry, and a different
one returns `driver.ErrCodecConflict`.

## Concepts

### Schema DSL

| Type | Describes |
|---|---|
| `static.Schema` | The root of a collection: properties, dependencies, conditions, indexes and combinators. |
| `static.Scalar` | A single value of one or more BSON types, with bounds, length and pattern constraints. |
| `static.Composite` | A nested object with its own properties. |
| `static.Array[T]` | A list of `T`; `AllowNull` permits null elements. |
| `static.Enum[T]` | A fixed set of `Int`, `Float` or `String` values. |
| `static.Combinator[T]` | `OneOf`, `AnyOf`, `AllOf` or `Not` over a set of specs. The value of a spec with an `ObjectName` is in a field with that name. |
| `static.Conditions` | MongoDB query expressions that documents must also satisfy. |
| `static.Index` | An index of a field, or of several fields. |

BSON types are named by `static.BasicType` constants such as `TypeString`,
`TypeInt`, `TypeLong`, `TypeDouble`, `TypeDecimal`, `TypeBool`, `TypeDate`
(generated as `time.Time`), `TypeObjectId` and `TypeNil`. Use `TypeDate`
for points in time; `TypeTimeStamp` is MongoDB's internal timestamp type
(generated as `bson.Timestamp`). `TypeDecimal` is generated as
`bson.Decimal128`, and a scalar of `TypeObject` as `bson.D`; use
`static.Composite` for objects with known fields.

### Indexes

Set `Index` on a field to index it. `static.Index{}` is an ascending index.
Indexes of several fields are in the `Indexes` of the schema:

```go
const NOTICE_LIFETIME = 90 * 24 * 3600

func DefineNotice() static.Schema {
	return static.Schema{
		Properties: static.Properties{
			"code":    static.Scalar{Type: []static.BasicType{static.TypeString}, Index: static.Index{Unique: true}},
			"user_id": static.Scalar{Type: []static.BasicType{static.TypeObjectId}},
			"status":  static.Scalar{Type: []static.BasicType{static.TypeString}},
			"at":      static.Scalar{Type: []static.BasicType{static.TypeDate}, Index: static.Index{ExpireAfterSeconds: NOTICE_LIFETIME}},
		},
		Indexes: static.Indexes{
			{Keys: static.Keys{{Field: "user_id"}, {Field: "at", Order: -1}}},
			{Keys: static.Keys{{Field: "user_id"}}, Unique: true, Filter: static.Condition{"status": "open"}},
		},
	}
}
```

| Option | Effect |
|---|---|
| `Order` | `1` for ascending, which is the default, or `-1` for descending. |
| `Unique` | Reject documents with values that already exist. |
| `Sparse` | Leave out documents without the fields. |
| `ExpireAfterSeconds` | Delete documents this long after the date in the field. |
| `Filter` | Only index documents that match this query. |
| `Name` | Name of the index. MongoDB needs different names for indexes with the same keys. |
| `Type` | Another type than ascending and descending; see below. |

`Type` replaces `Order`, on a field or in `Keys`:

| Type | Finds | Options |
|---|---|---|
| `static.IndexText` | Words in text | `Weights`, `DefaultLanguage`, `LanguageOverride` |
| `static.Index2DSphere` | Places on the earth, stored as GeoJSON | |
| `static.Index2D` | Points on a flat plane, stored as pairs of coordinates | `Min`, `Max`, `Bits` |
| `static.IndexHashed` | Equal values, for hashed sharding | |

A collection can have one text index, so list all its fields in one index:

```go
Indexes: static.Indexes{
	{
		Keys:    static.Keys{{Field: "title", Type: static.IndexText}, {Field: "body", Type: static.IndexText}},
		Weights: static.Weights{"title": 10},
	},
	{Keys: static.Keys{{Field: "settings.$**"}}}, // every field below settings
},
```

`mango` reports an error if an index has a field that the schema does not
declare, or a combination that MongoDB 8 refuses. MongoDB does not change existing indexes: to change the options of an
index, drop it first.

### Inlining and opaque fields

The codec rewrites each registered type into an equivalent type with
`bson:",inline"` on embedded fields, and encodes and decodes through it.
Structs without embedded fields, and types that encode themselves, such as
`time.Time` or `bson.ObjectID`, are left unchanged.

Use the tag option `opaque` for a type that has embedded structs and a codec
in your own registry, so that this codec is used:

```go
type Event struct {
	ID    bson.ObjectID `bson:"_id"`
	Place Place         `bson:"place,opaque"`
}
```

Embedded values that are not structs or maps, and an embedded `time.Time`, are
an error. Two embedded fields with the same BSON key are not detected; avoid
them when composing.

### Type-level tags with Metadata

`mango.Metadata` attaches tags to a type instead of to each field:

```go
type Values struct {
	mango.Metadata `bson:"values,omitempty"`
	SomeKey        string
}

type Document struct {
	Values Values // encoded as if tagged `bson:"values,omitempty"`
}
```

### Circular types

Types that refer to themselves are handled by a policy chosen when the codec
is created:

| Option | Behaviour |
|---|---|
| `codec.WithCircRefBlock()` (default) | Return an error. |
| `codec.WithCircRefIgnore()` | Leave circular fields out of encoding and decoding. |
| `codec.WithCircRefHandle()` | Support them by patching Go's runtime type data. |

With typed collections, use `driver.WithCollectionCircRefPolicy` with
`driver.CircRefBlock`, `driver.CircRefIgnore` or `driver.CircRefHandle`.

> **`WithCircRefHandle` is experimental.** It relies on Go runtime internals
> and may break with new Go releases. ABI patching must be enabled once, at
> program start, before any codec is in use: create codecs that use
> `WithCircRefHandle` during start-up.

## Project status

Mango is in alpha. Known limitations:

- Code generation has no Go API; use the `mango` command.
- A schema must be in a single file; it cannot reference constants from
  other files in its package.
- A package that declares schemas should not contain other exported
  functions that return composite literals.
- Atlas Search and vector search indexes cannot be declared in a schema.
- Complex-number constants are not supported.
- `driver.Collection` wraps the common CRUD, count, distinct and aggregate
  operations; use `Unwrap` for change streams, bulk writes and sessions.

## Project layout

| Path | Contents |
|---|---|
| `cmd/mango/` | The code generator command, for use with `go generate`. |
| `static/` | The schema DSL. |
| `codec/` | The auto-inlining BSON codec. |
| `driver/` | A thin wrapper around the MongoDB driver with typed collections. |
| `tools/` | Helpers used by generated code (`Copy`, `FieldName`). |
| `exports.go` | Public re-exports, such as `mango.Metadata`. |
| `internal/codegen/` | Schema parsing and discovery. |
| `internal/codegen/generators/` | Go code and validator generation. |
| `internal/hack/` | Runtime type rewriting used by the codec. |

## Development

```sh
go build ./...
go test ./...
```

Tests that need a running MongoDB are skipped unless `MANGO_TEST_MONGO_URI`
is set:

```sh
MANGO_TEST_MONGO_URI=mongodb://localhost:27017 go test ./driver/
```

Run the race detector before submitting changes:

```sh
go test -race ./...
```

## Contributing

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) for how to
set up a development environment, the coding and testing conventions, and
how to submit a pull request. The [architecture](docs/architecture.md)
describes how the parts work together, [CHANGELOG.md](CHANGELOG.md) lists the
changes, and [ROADMAP.md](ROADMAP.md) shows what is planned.

## Code of conduct

This project follows the
[CNCF Code of Conduct](https://github.com/cncf/foundation/blob/main/code-of-conduct.md).
See [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).

## Security

Please do not report security issues in public issues. See
[SECURITY.md](SECURITY.md) for how to report a vulnerability.

## License

Mango is licensed under the Apache License, Version 2.0. See
[LICENSE](LICENSE).
