# Releases

Mango follows [Semantic Versioning](https://semver.org). Breaking changes are listed in the changelog and need a new major version, starting with version 1.0.

Releases are made when changes are ready. Security fixes are released as soon as possible.

## Steps

1. Move the entries under "Unreleased" in `CHANGELOG.md` to the new version and date, and merge that change.
2. Tag the commit on `master` and push the tag:

       git tag -s v0.0.3-alpha.1 -m v0.0.3-alpha.1
       git push origin v0.0.3-alpha.1

3. The `release` workflow runs the tests and publishes a source archive, an SBOM and checksums with a signed provenance attestation.

Published versions cannot be changed, because the Go module proxy keeps them. Fix mistakes in a new version, and add a `retract` directive to `go.mod` if needed.

## Verifying a release

    gh attestation verify mango-v0.0.3-alpha.1.tar.gz --repo vedadiyan/mango
