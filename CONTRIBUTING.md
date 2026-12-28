# Contributing to Mango

Thank you for your interest in contributing. This document explains how to
report issues, set up a development environment and submit changes.

## Ways to contribute

- Report bugs and request features through
  [GitHub issues](https://github.com/vedadiyan/mango/issues).
- Improve documentation and examples.
- Fix bugs or implement features through pull requests.

For security issues, follow [SECURITY.md](SECURITY.md) instead of opening a
public issue.

## Reporting issues

A good report includes:

- the Mango, Go and MongoDB driver versions;
- a minimal schema or Go program that reproduces the problem;
- what you expected and what happened, including any generated code,
  validator output or error message.

## Development environment

Requirements:

- Go 1.27.1 or later
- Optionally, a MongoDB server for integration tests

```sh
git clone https://github.com/vedadiyan/mango.git
cd mango
go build ./...
go test ./...
```

Tests that need a running MongoDB are skipped unless `MANGO_TEST_MONGO_URI`
is set, for example `MANGO_TEST_MONGO_URI=mongodb://localhost:27017`. CI runs
them.

## Making changes

1. Open an issue first for anything larger than a small fix, so the approach
   can be agreed before you invest time in it.
2. Fork the repository and create a branch from `master`.
3. Make your change, with tests.
4. Run the checks below.
5. Open a pull request that describes the change and links the issue.

### Checks

```sh
gofmt -l .        # must print nothing
go mod tidy -diff # must print nothing
go vet ./...
go test -race -cover -coverpkg=./... ./...
```

Total test coverage must stay at 90% or more. Add user-visible changes to
`CHANGELOG.md`.

### Coding conventions

- Format code with `gofmt`.
- Every type, field, constant, function and method has a doc comment that
  starts with its name, including those that are not exported.
- Return errors instead of panicking. Code that has to recover from a panic
  converts it into an error at the package boundary.
- Keep `internal/hack` changes small and well tested: it modifies Go runtime
  type data through `unsafe`.

### Test conventions

- Tests live next to the code they test, in a file named after it
  (`type_rewrite.go` → `type_rewrite_test.go`).
- Test names follow `TestFunction_Behaviour`, for example
  `TestRewrite_CacheKeyedByPolicy`, with a doc comment that states the
  expected behaviour.
- Tests that need MongoDB must skip when `MANGO_TEST_MONGO_URI` is not set.
- Tests write temporary files to `t.TempDir()`. Schema files go in `testdata/`,
  because they import `static`; tests delete the ones they create.

## Commits and sign-off

Write commit messages in the imperative mood, with a short summary line and,
where useful, a body explaining why the change is needed.

Contributions must be signed off under the
[Developer Certificate of Origin](https://developercertificate.org/). Sign
off each commit with:

```sh
git commit -s
```

This adds a `Signed-off-by` line certifying that you wrote the change or have
the right to submit it under the project's license.

## Pull request review

A maintainer reviews each pull request. Changes are merged once checks pass
and review comments are resolved. Please keep pull requests focused: one
logical change per pull request makes review faster.

## License

By contributing, you agree that your contributions are licensed under the
Apache License, Version 2.0.
