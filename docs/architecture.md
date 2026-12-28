# Architecture

| Package | Task |
|---|---|
| `mango` | exports `Metadata` |
| `static` | types to declare schemas |
| `cmd/mango` | command that generates code from schemas |
| `internal/codegen` | reads schemas from Go source |
| `internal/codegen/generators` | generates Go types, MongoDB validators and indexes |
| `tools` | functions that generated code uses |
| `codec` | BSON codec that inlines embedded structs |
| `internal/hack` | creates the types that the codec uses |
| `driver` | typed collections on top of the MongoDB driver |

## Generating code

1. `codegen.Parse` parses and type-checks the file with the schemas. It does not run it.
2. `codegen.GetSchemas` finds the functions that return a `static.Schema`, and turns their literals into a tree of `TypedParam` values. Only literals and constants can be read this way.
3. `generators.ToGoTypeModel` turns the tree into a list of types, and `generators.GoGenSource` renders them with the template `gogen.go.tmpl`.
4. `generators.ToBsonSchema` turns the same tree into a schema for MongoDB, and `generators.ToMongoValidationSchema` renders it as JSON.
5. `generators.ToIndexes` collects the indexes of the tree, and `generators.IndexGenSource` renders them with the template `indexgen.go.tmpl`.

## Encoding documents

The MongoDB driver only inlines embedded structs that have the tag `bson:",inline"`. `hack.Rewrite` creates a copy of a type with these tags at runtime. Both types have the same layout in memory, so the codec passes the same value to the driver as the other type, without copying it.

A type that refers to itself cannot be created this way. By default this is an error. With `WithCircRefHandle`, a placeholder is replaced in the type information of the Go runtime afterwards.

`driver.Collection[T]` registers the codec of `T` once for each registry.
