# Repository Guidelines

## Project Structure & Module Organization

This checkout currently contains only `go.mod` plus project documentation; source code, tests, assets, and build scripts have not been added yet. Keep module metadata at the repository root. For the single MVP executable, put its entry point in `cmd/main.go`, private reusable packages in `internal/`, and tests beside the packages they cover. Add `cmd/<name>/` only if the project grows multiple executables.

## Build, Test, and Development Commands

Use the Go toolchain for routine development:

- `go test ./...` runs all package tests.
- `go build ./...` compiles all packages.
- `go vet ./...` checks for common correctness issues.
- `go run ./cmd` runs the application after `cmd/main.go` exists.
- `gofmt -w <files>` formats changed Go files.

There are no Go packages in the current checkout, so these commands become useful after source files are added.

## Coding Style & Naming

Follow standard Go conventions and format all Go code with `gofmt`. Use short, lowercase package names; use `MixedCaps` for exported identifiers and `mixedCaps` for unexported identifiers. Keep packages focused and avoid adding dependencies for functionality available in the standard library.

## Testing Guidelines

Use Go's standard `testing` package unless the project adopts another framework. Put tests in files named `*_test.go` alongside the code, and name test functions `Test<TypeOrBehavior>`. No coverage threshold is configured; add tests for new behavior and bug fixes, then run `go test ./...` and `go vet ./...`.

## Commit & Pull Request Guidelines

This checkout has no Git metadata or commit history, so an existing commit convention cannot be inferred. Use concise imperative summaries with a type prefix, such as `feat: add command parsing` or `fix: preserve input on resize`. A pull request should explain the change and its rationale, list validation performed, and link a related issue when available. Include a terminal capture when a user-visible output change is hard to describe in text.


## Rules
1. always creating unit test and create test case propose for me and evidence
2. never reading and writing .env, config.ini or .yaml file. you can reading with .example suffix
3. using ponytail for backend, logical and query and using anti slop for creating or working UI/UX
4. always reading docs/architecture.md and prd.md before creating feature or implement task
5. before creating feature test. make sure create test case in .md file inside docs/test-case/{feature}-test-case.md after creating .md file create test case and make sure same with test case
6. before creating feature or implement task from user prompt. you must propose planning and propse step by step feature will you build

## Anti-slop pointer

For UI/UX work, load the installed anti-slop core and `antislop-ui` skill and apply them during implementation. Use `docs/PRD.md` as the product and visual direction unless the user provides another brief.