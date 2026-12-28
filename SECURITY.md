# Security Policy

## Supported versions

Mango is in alpha. Security fixes are made on the latest release only.

| Version | Supported |
|---|---|
| Latest release | Yes |
| Older releases | No |

## Reporting a vulnerability

Please **do not** report security vulnerabilities in public GitHub issues,
pull requests or discussions.

Report them privately, either:

- through [GitHub private vulnerability reporting](https://github.com/vedadiyan/mango/security/advisories/new),
  or
- by email to [vedadiyan@gmail.com](mailto:vedadiyan@gmail.com).

Include:

- a description of the issue and its impact;
- the affected versions;
- steps to reproduce, or a proof of concept;
- any suggested fix.

The maintainers listed in [MAINTAINERS.md](MAINTAINERS.md) form the security
response team.

## What to expect

- We aim to acknowledge reports within 5 business days.
- We will confirm the issue, determine its impact and prepare a fix.
- We will agree a disclosure date with you, and credit you in the release
  notes unless you prefer to remain anonymous.

## Scope

Of particular interest are issues in:

- `internal/hack` and `codec`, which modify Go runtime type data and convert
  memory between types using `unsafe`;
- generated validators that accept documents they should reject;
- generated code that could expose or corrupt data.

The [security self-assessment](docs/security-self-assessment.md) describes the
design and known risks.
