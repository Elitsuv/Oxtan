# Third-Party Notices

OxtanDB is licensed under the **Apache License, Version 2.0** (see [LICENSE](LICENSE)).

## Go Engine Dependencies

The Go engine (`cmd/`, `internal/`, `go.mod`) uses only the Go standard library plus:

1. **`github.com/go-sql-driver/mysql`** (v1.8.1)
   - **License:** Mozilla Public License 2.0 (MPL-2.0)
   - **Source:** https://github.com/go-sql-driver/mysql
   - **Notes:** Independent pure-Go implementation of the MySQL wire protocol. Not affiliated with Oracle and not licensed under GPLv2. No source files from this dependency are modified in Oxtan.

2. **`golang.org/x/term`** (v0.27.0)
   - **License:** BSD 3-Clause License
   - **Source:** https://pkg.go.dev/golang.org/x/term
   - **Notes:** Used only for terminal detection and masked password input.

### Transitive Go Dependencies

3. **`filippo.io/edwards25519`** (v1.1.1)
   - **License:** BSD 3-Clause License
   - **Source:** https://github.com/FiloSottile/edwards25519
   - **Notes:** Transitive dependency of `github.com/go-sql-driver/mysql`.

4. **`golang.org/x/sys`** (v0.28.0)
   - **License:** BSD 3-Clause License
   - **Source:** https://pkg.go.dev/golang.org/x/sys
   - **Notes:** Transitive dependency of `golang.org/x/term`.

## Python Engine Dependency (Legacy `src/oxtan/`)

- **`mysql-connector-python`** (Oracle Corporation) — GPLv2 with the Universal FOSS Exception. Installed separately via Python packaging and not bundled into this repository.

## Trademarks & Independence

OxtanDB is an independent open-source project and is not affiliated with, endorsed by, or sponsored by Oracle, MySQL, or Google.

- "Oracle", "Java", "MySQL", and "NetSuite" are registered trademarks of Oracle and/or its affiliates.
- "Go" is a trademark of Google LLC.

These names are used solely to describe the database and programming language Oxtan works with.
