# Zombie

Zombie is an open-source serverless function execution environment. Each function runs as a statically linked Go binary in a locked-down scratch container on libcoffin, the container runtime. The full specification is in `ROADMAP.md`.

## Ticket Workflow

When working on epics and stories, follow these transitions:

1. When you start an epic, transition it from todo to in progress.
2. When you start a story, transition it from todo to in progress.
3. When you complete a story (100% feature complete with passing lint/test), transition it to done.
4. When you complete an audit story (all gaps are identified, all gaps are remediated and all tests pass, with evidence in the comments on the ticket), transition the ticket to done.
5. When you complete all stories in an epic, transition the epic from in progress to done.

## Invariants

These rules apply to every part of the project (ROADMAP.md § Invariants):

- **Avoid strings.** Use byte slices. Use a string only where a byte slice is not possible or helps performance. Byte slices permit secure deletion (overwrite before release). Required for secret plaintext; desirable elsewhere.
- **No leader.** The cluster is decentralized — no leader election, no single point of failure.

## Architecture

Seven services per host, all in containers managed by zombied (ROADMAP.md § Architecture, § Hosts):

| Service | Role |
|---|---|
| `zombied` | Orchestrates functions, starts/supervises all service containers via libcoffin |
| `zombie-edge` | Edge termination, load balancing, TLS, proxying, function endpoints |
| `zombie-cron` | Decentralized scheduler with quorum-based claims |
| `zombie-cfg` | Configuration store with Merkle trees, gossip replication, change locks |
| `zombie-hub` | Binary storage and replication via gossip with binary diffs |
| `zombie-logs` | Receives logs from all services/functions, writes Parquet files |
| `zombie-stats` | Receives stats from all services/functions, writes Parquet files |

- Intra-host: Unix sockets. Inter-host: gRPC with mTLS.
- Each service has its own socket to zombie-logs and zombie-stats.
- Target architecture: linux/arm64 only (MVP). Use linux/amd64 for local development.

## Repository Structure

One GitHub repo, one Go module `github.com/asymmetric-effort/zombie` (ROADMAP.md § Repository structure):

```
zombie/
├── .github/              GitHub workflows, Dependabot, CodeQL
├── go.mod / go.sum
├── LICENSE               MIT
├── README.md
├── ROADMAP.md            Full specification
├── docs/                 Project documentation
├── cmd/                  One small main package per binary
│   ├── zombie/           CLI
│   ├── zombied/          Launcher and runtime
│   ├── zombie-edge/
│   ├── zombie-cron/
│   ├── zombie-cfg/
│   ├── zombie-hub/
│   ├── zombie-logs/
│   └── zombie-stats/
├── internal/             Go code internal to this project
│   ├── cli/
│   ├── coffin/           Go→libcoffin via cgo
│   ├── launcher/
│   ├── zombied/
│   ├── edge/
│   ├── cron/
│   ├── cfg/
│   ├── hub/
│   ├── logs/
│   └── stats/
├── sdk/                  Zombie SDK (functions import this)
│   ├── cfg/
│   ├── internal/         Scope and sockets (not visible to functions)
│   ├── log/
│   ├── request/
│   ├── response/
│   ├── runtime/          Decorator
│   ├── secrets/
│   ├── stats/
│   └── zombie/           zombie.Go
├── proto/                .proto files between services
├── libcoffin/            C++23 library
│   ├── CMakeLists.txt
│   ├── cmake/
│   ├── include/          Headers (mirrors src/)
│   │   └── common/exceptions/
│   ├── src/
│   └── test/             Mirrors src/
├── tools/                Project tools: go run ./tools
└── test/
    ├── e2e/
    └── functions/        Functions and zombie.yaml for tests
```

## Restrictions

Never permitted in this project (ROADMAP.md § Restrictions):

1. **No shell scripts** of any type (bash, zsh, etc.). Lint detects and fails.
2. **No Python.** Lint detects and fails.
3. **No Perl.** Lint detects and fails.
4. **No Makefiles.** A Makefile requires a shell. Lint detects and fails.

Every tool or script is written in Go and runs with `go run`.

## Coding Standards

### Go (ROADMAP.md § Coding style — Go)

- Idiomatic Go per Effective Go and Go Code Review Comments.
- Formatted with `gofmt`, passes `go vet`.
- Every exported name has a doc comment in standard Go format.
- Errors returned as values — no panic for normal error handling.
- Byte slices over strings (invariant has priority over conventions).

### C++ — libcoffin only (ROADMAP.md § Coding style — C++)

- C++23, Clang/LLVM, CMake + Ninja, glibc + libc++.
- Object-oriented with polymorphism; dependencies injected via constructors.
- Strict RAII, no manual memory management, no recursion (except tail calls).
- Async lambdas with coroutines where feasible.
- Custom exception classes (all derive from one project base → `std::runtime_error`). No exception crosses the C interface.
- One entity per `.h` file, one per `.cpp` file. Headers in `include/`, tests in `test/`, both mirror `src/`.
- Each test file defines exactly one test function: `unit_`, `integration_`, or `e2e_` prefix.
- Spaces only, soft wrap at 120 columns.
- Every file: Doxygen header with `@file`, `@copyright`. Every class/function/method/test: `@name`, `@brief`, plus `@param`/`@return`/`@throws` where applicable.

## Project Tools

All in `tools/` directory, run via `go run ./tools <command>` (ROADMAP.md § Project tools):

| Command | Purpose |
|---|---|
| `help [<command>]` | Show help |
| `lint` | All linters: Go, C++, CMake, protobuf, YAML, JSON, Markdown, workflows, restrictions, licenses |
| `build` | Build libcoffin (static), service binaries, containers, zombied, CLI |
| `test` | Unit and integration tests (Go + GoogleTest) |
| `e2e` | End-to-end tests against built binaries |
| `cover` | Coverage — fails if Go or C++ below 98% |
| `changes <commit>` | Select CI stages/files needed for a change |
| `hooks` | Install pre-commit hook (compiled Go binary, not a shell script) |

## Testing Requirements (ROADMAP.md § Testing)

- All testing automated — no manual tests.
- Unit + integration tests: **≥ 98% coverage** for both Go and C++. Goal is 100%.
- **100% of features** have end-to-end tests (happy + sad paths).
- Unreachable code (e.g. `main`): test via starting the real binary built with `go build -cover`.
- C++ tests: GoogleTest.

## CI Pipeline (ROADMAP.md § Continuous integration)

Stages run in order, each requires previous to pass:

1. **Lint:** `go run ./tools lint`
2. **Tests:** `go run ./tools cover`
3. **Build:** `go run ./tools build`
4. **E2E:** `go run ./tools e2e`

`go run ./tools changes` selects minimum stages needed per changed file types.

## Development Process (ROADMAP.md § Development process)

- All work tracked in GitHub issues: Roadmap → Epics → Stories → Gap analysis audit.
- Default branch: `main`. Features in feature branches, merged via PR.
- Semantic versioning: MAJOR (breaking), MINOR (compat not guaranteed), PATCH (always compat).
- Each epic has: problem statement, solution, invariants, acceptance criteria, test standards.
- Each story has: problem statement, solution, invariants, acceptance criteria, test plan (happy + sad paths per criterion).
- Last story in every epic is a gap analysis audit (completeness, correctness, security).

## Third-Party Packages (ROADMAP.md § Third-party packages)

- Standard library by default.
- Each third-party package approved and pinned to exact version.
- Allowed licenses: MIT, BSD, ISC, Apache 2.0.
- Forbidden: GPL, LGPL, AGPL, MPL.
- Automated check fails build on violation.

## Key ROADMAP.md Section Reference

For deeper detail, consult these sections in `ROADMAP.md`:

| Topic | Section |
|---|---|
| Function entry point, decorator, goroutines | § Functions |
| zombie.yaml schema and example | § zombie.yaml |
| CLI commands | § Zombie CLI |
| Plan/apply lifecycle | § Plan and apply |
| Host removal and drain order | § Host removal |
| Upgrades (blue-green rollout) | § Upgrades |
| Backup/restore security model | § Backup and restore |
| Init/join and mTLS setup | § Init and join |
| zombied launcher vs runtime | § zombied |
| Edge routing and TLS certificates | § zombie-edge |
| Cron claims and quorum | § zombie-cron |
| Config replication, Merkle trees, locks | § zombie-cfg |
| Binary diffs and replication | § zombie-hub |
| Function sockets and egress networking | § Function sockets |
| Request path and retry logic | § Request path, § Retries |
| SDK modules (log, stats, secrets, cfg) | § SDK runtime through § SDK secrets |
| libcoffin feature list and C interface | § libcoffin |
| Deliverables and versioning | § Deliverables, § Versioning |
