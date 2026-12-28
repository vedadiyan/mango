# Security self-assessment

Written by the project. It is not an independent audit.

## Metadata

| | |
|---|---|
| Software | https://github.com/vedadiyan/mango |
| Language | Go |
| Security provider | No |
| Dependencies | `go.mod`. An SBOM is attached to each release |

## Overview

The command `mango` generates Go code and MongoDB validators from schemas. It runs on the computer of a developer or in CI. The packages `codec` and `driver` run inside the application and access the database with its permissions.

### Actors

- **The developer** writes the schemas and is trusted.
- **The application** provides types, filters and connection settings, and is trusted.
- **Documents** from the database can contain data from outside and are not trusted.

### Goals

- Schemas are read, but never run.
- Reading and writing documents does not change memory outside the value.

### Non-goals

- Checking filters and updates that the application creates from outside input.

## Security functions

- Authentication, TLS and field encryption are those of the MongoDB driver.
- Generated validators let the database reject documents that do not match the schema.

## Known risks

- `codec` and `internal/hack` use `unsafe` to treat a value as another type with the same layout.
- `WithCircRefHandle` changes type information of the Go runtime. It depends on internals that can change with a new version of Go, and is disabled by default.
- A validator only protects a collection that was created with it.

## Development practices

Pull requests are tested with the race detector, vetted, and scanned with `govulncheck` and CodeQL. Dependabot proposes updates. CI actions are pinned to commits. Releases have a signed provenance attestation.

## Security issues

See [SECURITY.md](../SECURITY.md).
