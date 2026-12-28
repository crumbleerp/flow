# Contributing to Flow

Start with the [design](docs/design.md) and [development rules](AGENTS.md).
Check existing issues before opening a [report or proposal](https://github.com/crumbleerp/flow/issues/new/choose).
Discuss public API and storage changes before implementing them. Remove secrets
and personal data from examples and logs.

Use the Go version in go.mod. Run these checks from the repository root.

~~~sh
go mod download
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
~~~

Formatting should produce no output. Use a disposable PostgreSQL database for
integration tests. Keep changes atomic, include regression tests and update
the English reference with each public change. Describe any migration impact
and list the checks you ran in the pull request.
