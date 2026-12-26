# Development

This guide covers repository structure, coding standards, tools, testing and CI for contributors to the Zombie project.

## Repository structure

```
zombie/
├── .github/              GitHub workflows, Dependabot, CodeQL
├── cmd/                  One small main package per binary
│   ├── zombie/           CLI (Cobra framework)
│   ├── zombied/          Launcher and runtime
│   ├── zombie-edge/
│   ├── zombie-cron/
│   ├── zombie-cfg/
│   ├── zombie-hub/
│   ├── zombie-logs/
│   └── zombie-stats/
├── internal/             Go code internal to this project
│   ├── cli/              CLI command implementations
│   ├── coffin/           Go-to-libcoffin bridge via cgo
│   ├── launcher/         zombied launcher (runs on host)
│   ├── zombied/          zombied runtime (runs in container)
│   ├── edge/             zombie-edge implementation
│   ├── cron/             zombie-cron implementation
│   ├── cfg/              zombie-cfg implementation
│   ├── hub/              zombie-hub implementation
│   ├── logs/             zombie-logs implementation
│   ├── stats/            zombie-stats implementation
│   ├── lifecycle/        Host lifecycle management
│   └── yamlschema/       zombie.yaml schema validation
├── sdk/                  Zombie SDK (functions import this)
│   ├── request/          request.Read and request metadata
│   ├── response/         response.Write and response metadata
│   ├── log/              Structured logging (RFC 5424)
│   ├── stats/            Stats keys and counters
│   ├── cfg/              Key/value configuration
│   ├── secrets/          Secret management with secure deletion
│   ├── zombie/           zombie.Go goroutine wrapper
│   ├── runtime/          Decorator (wraps entry point)
│   ├── tls/              Embedded root CA certificates
│   └── internal/         Scope and sockets (not visible to functions)
├── proto/                .proto files for all service interfaces
│   ├── frame/            Inbound/outbound socket frames
│   ├── log/              Log record protobuf
│   ├── stats/            Stats message protobuf
│   ├── cfg/              zombie-cfg service definitions
│   ├── cron/             zombie-cron service definitions
│   ├── edge/             zombie-edge service definitions
│   ├── hub/              zombie-hub service definitions
│   └── function/         Function-to-function contract
├── libcoffin/            C++23 container runtime library
│   ├── CMakeLists.txt
│   ├── cmake/            Small CMake modules
│   ├── include/          Headers (mirrors src/)
│   ├── src/              Implementation
│   └── test/             Tests (mirrors src/)
├── tools/                Project tools
│   ├── main.go           Entry point for go run ./tools
│   ├── cmd/              Subcommands (lint, build, test, etc.)
│   └── hooks/            Pre-commit hook
├── test/
│   ├── e2e/              End-to-end tests
│   └── functions/        Functions and zombie.yaml for tests
├── build/                Build artifacts
├── go.mod / go.sum       One module: github.com/asymmetric-effort/zombie
├── ROADMAP.md            Full design specification
└── LICENSE               MIT
```

Unit and integration tests are next to the code they test, in `_test.go` files.

## Coding standards

### Go

All Go code follows:

- [Effective Go](https://go.dev/doc/effective_go) and [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- Formatted with `gofmt`, passes `go vet`
- Every exported name has a doc comment in standard Go format
- Errors returned as values; no panic for normal error handling
- **Byte slices over strings** (project invariant). Use strings only where byte slices are not possible or where strings help performance

### C++ (libcoffin only)

- **C++23** with Clang/LLVM, CMake + Ninja, glibc + libc++
- Object-oriented with polymorphism; dependencies injected through constructors
- Strict RAII; no manual memory management; no recursion (except tail calls)
- Async lambdas with coroutines where feasible
- Custom exception classes (all derive from one project base that inherits `std::runtime_error`); no exception crosses the C interface
- One entity per `.h` file, one per `.cpp` file
- Headers in `include/`, tests in `test/`, both mirror `src/`
- Each test file: exactly one test function with prefix `unit_`, `integration_` or `e2e_`
- Spaces only, soft wrap at 120 columns
- Every file: Doxygen header with `@file`, `@copyright`
- Every class/function/method/test: `@name`, `@brief`, plus `@param`/`@return`/`@throws` where applicable

## Project tools

All tools are in `tools/` and run via `go run ./tools <command>`. They start programs like Clang, CMake and the Go tools directly, without a shell.

| Command | Purpose |
|---|---|
| `go run ./tools help [<command>]` | Show help for tools or one command |
| `go run ./tools lint` | Run all linters (see below) |
| `go run ./tools build` | Build libcoffin, services, containers, zombied, CLI |
| `go run ./tools test` | Run unit and integration tests (Go + GoogleTest) |
| `go run ./tools e2e` | Run end-to-end tests against built binaries |
| `go run ./tools cover` | Run tests with coverage; fail if Go or C++ below 98% |
| `go run ./tools changes <commit>` | Select CI stages and files for a change |
| `go run ./tools hooks` | Install pre-commit hook (compiled Go binary) |

Every command returns a non-zero exit code on failure and reports each problem with its file and line.

### Lint checks

| Check | What it covers |
|---|---|
| Go | `gofmt` and `go vet` |
| C++ | clang-tidy and cppcheck (strictest settings, all checks, warnings are errors), clang-format, the Doxygen comments, and no definitions in headers |
| CMake | Correctness and format of CMakeLists.txt and modules |
| Protobuf | Correctness and format of .proto files |
| YAML | Correctness and format |
| JSON | Correctness and format |
| Markdown | Correctness and format |
| GitHub workflows | Correctness, in addition to YAML check |
| Restrictions | No shell scripts, Python, Perl or Makefiles |
| Third-party packages | Exact version and permitted license for each package |

Every type of file in the repository has a linter. Plain text files (LICENSE, .gitignore) are checked for encoding, line endings and trailing spaces. Lint fails if it finds a file type with no linter.

A missing tool fails lint, because the files were not checked. Lint needs `clang-format`, `clang-tidy` and `clang-query` of LLVM 21, `cppcheck` 2.19, `cmake`, `ninja` and `protoc`. The Ubuntu 26.04 packages have these versions, and CI uses that release.

Lint checks C++ only on Linux, because most of libcoffin compiles only there. On another system, run lint in a Linux container.

The configuration of the C++ tools is in `.clang-format`, `.clang-tidy` and `.cppcheck`. Each check that is off has a written reason there. Code never suppresses a warning.

### Build steps

1. Build libcoffin as a static library (CMake, Ninja, Clang)
2. Build static Go binaries of the seven services; pack each into its container
3. Build the zombied binary with libcoffin linked in and containers embedded
4. Build the zombie CLI binary

The zombied container needs its own zombied binary, which cannot have the containers embedded. Step 2 therefore builds one without them, in `build/runtime/`. Step 3 embeds the containers from `build/containers/` with `go build -overlay` and the `embed_bundles` build tag.

A missing tool, library, binary or container fails the build. The integration tests of the build run the real compilers, so on Linux `go run ./tools test` needs the same tools.

## Testing

All testing is automated. No manual tests.

### Coverage requirements

- Unit and integration tests: at least **98% coverage** for both Go and C++
- Goal is 100%
- 100% of features have end-to-end tests (happy and sad paths)

### Test types

| Type | Location | Framework |
|---|---|---|
| Go unit/integration | `_test.go` files next to source | Go testing package |
| C++ unit/integration | `libcoffin/test/` (mirrors `src/`) | GoogleTest |
| End-to-end | `test/e2e/` | Custom; runs against built binaries |

### Testing unreachable code

Code like `main` that cannot be reached from a unit test is tested by starting the real binary and interacting with it through stdin, stdout, stderr, files and sockets. The binary is built with `go build -cover`, so these tests count toward coverage.

### Running tests

```
go run ./tools test     # unit and integration tests
go run ./tools cover    # same, with coverage check (fails below 98%)
go run ./tools e2e      # end-to-end tests against built binaries
```

## CI/CD pipeline

The CI pipeline runs in GitHub Actions. Stages run in order; each requires the previous to pass:

1. **Lint:** `go run ./tools lint`
2. **Tests:** `go run ./tools cover` (runs tests and checks coverage)
3. **Build:** `go run ./tools build`
4. **E2E:** `go run ./tools e2e`

### Selective execution

`go run ./tools changes` selects the minimum stages needed based on changed files:

| Changed files | Lint scope | Tests scope | Build + E2E |
|---|---|---|---|
| Markdown | Markdown only | None | No |
| GitHub workflows | Workflows only | None | No |
| Go | Go only | Changed code + dependents | Yes |
| C++ (libcoffin) | C++ only | C++ tests + all Go tests | Yes |
| Any other type | All linters, all files | All | Yes |

When only some tests run, the coverage check applies to the packages that changed.

### Releases

Each version is published as a GitHub release when a version tag is pushed. The release includes arm64 binaries and SHA-256 hashes. The CLI downloads the zombied binary from GitHub releases during host setup and verifies the hash.

## Pre-commit hooks

Install with:

```
go run ./tools hooks
```

The hook is a **compiled Go binary** (not a shell script). Before each commit it:

1. Runs `gofmt` on changed Go files and adds the formatted files to the commit
2. Runs the linters for the types of changed files (includes `go vet` for Go)
3. Stops the commit if a linter fails

## Restrictions

These are enforced by lint and cannot be overridden:

1. **No shell scripts** (bash, zsh, etc.)
2. **No Python**
3. **No Perl**
4. **No Makefiles**

Every tool is written in Go and runs with `go run`.

## Third-party package policy

- Standard library by default
- Each third-party package must be approved and pinned to an exact version
- **Allowed licenses:** MIT, BSD, ISC, Apache 2.0
- **Forbidden licenses:** GPL, LGPL, AGPL, MPL
- Go and its standard library are always accepted regardless of license
- An automated check fails the build on any violation

## Branch and versioning

- Default branch: `main`
- Features in feature branches, merged via pull request
- Semantic versioning: MAJOR.MINOR.PATCH
  - **MAJOR:** Not backward compatible; upgrade requires function lock
  - **MINOR:** Backward compatible if possible, not guaranteed
  - **PATCH:** Always backward compatible

## Work tracking

All work is tracked in GitHub issues at three levels:

```
Roadmap ticket
└── Epic
    ├── Story
    ├── Story
    └── Gap analysis audit (last story of every epic)
```

Each epic has: problem statement, solution, invariants, acceptance criteria, test standards.

Each story has: problem statement, solution, invariants, acceptance criteria, test plan (happy + sad path for every criterion).

The last story of every epic is a gap analysis audit covering completeness, correctness and security.
