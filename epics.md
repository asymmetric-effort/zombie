# Epics

Each epic is a sub-issue of the [MVP Roadmap](https://github.com/asymmetric-effort/zombie/issues/1). The full specification is in [ROADMAP.md](./ROADMAP.md).

## Execution Order and Dependencies

| # | Epic | Dependencies |
|---|---|---|
| 1 | Project Bootstrap and Toolchain | — |
| 2 | libcoffin | 1, 3 |
| 3 | Proto Definitions | 1 |
| 4 | zombie-logs | 1, 3 |
| 5 | zombie-stats | 1, 3 |
| 6 | Zombie SDK | 1, 3, 4, 5 |
| 7 | zombie-cfg | 1, 3, 4, 5, 6 |
| 8 | zombie-hub | 1, 3, 4, 5, 6, 7 |
| 9 | zombied | 2, 3, 4, 5, 6, 7, 8 |
| 10 | zombie-edge | 3, 4, 5, 6, 7, 8, 9 |
| 11 | zombie-cron | 3, 4, 5, 6, 7, 8, 9 |
| 12 | Zombie CLI | 2, 3, 6, 7, 8, 9, 10, 11 |
| 13 | Host Lifecycle and Upgrades | 7, 8, 9, 10, 11, 12 |
| 14 | zombie.yaml Schema and Validation | 1, 12 |
| 15 | CI/CD and GitHub Workflows | 1 |

Epics 2 and 3 can begin in parallel after Epic 1. Epic 2 stories 2.1-2.6 do not need Epic 3; only Story 2.7 (Observability) requires Epic 3's proto definitions. Epics 4 and 5 can run in parallel. Epics 10 and 11 can run in parallel. Epic 15 can begin after Epic 1.

---

## Epic 1: Project Bootstrap and Toolchain

### Problem statement

The project has no repository structure, no build system and no development tools. Without these, no code can be written, built, tested or checked. Every other epic depends on a working toolchain.

### Solution

Create the repository structure defined in ROADMAP.md § Repository structure: `go.mod`, `cmd/`, `internal/`, `sdk/`, `proto/`, `libcoffin/`, `tools/`, `test/`, `docs/` and `.github/`. Implement the `tools/` program with subcommands `help`, `lint`, `build`, `test`, `e2e`, `cover`, `changes` and `hooks`. The tools program starts linters, compilers and test runners directly as subprocesses — no shell scripts, no Makefiles. Implement the pre-commit hook as a compiled Go binary that `go run ./tools hooks` installs.

### Invariants

1. The repository contains no shell scripts, Python, Perl or Makefiles. The lint tool detects and fails on any of these.
2. Every tool or script in the project is written in Go and runs with `go run`.
3. Every type of file in the repository has a linter. Lint fails if it finds a type with no linter.
4. Every third-party package is pinned to an exact version and has a permitted license (MIT, BSD, ISC, Apache 2.0). An automated check fails the build on a violation.
5. All tools return a non-zero exit code on failure and report each problem with its file and line.

### Acceptance criteria

1. `go run ./tools help` lists all commands with one line each; `go run ./tools help <command>` explains that command.
2. `go run ./tools lint` runs all linters (Go, C++, CMake, protobuf, YAML, JSON, Markdown, GitHub workflows, restrictions, licenses) and reports every failure.
3. `go run ./tools build` builds libcoffin as a static library, the seven service binaries, their containers, the zombied binary with libcoffin and embedded containers, and the CLI binary.
4. `go run ./tools test` runs the Go and C++ (GoogleTest) unit and integration tests.
5. `go run ./tools e2e` runs the end-to-end tests against the built binaries.
6. `go run ./tools cover` runs tests with coverage and fails if Go or C++ coverage is below 98%.
7. `go run ./tools changes <commit>` selects the CI stages and files needed for the changed files.
8. `go run ./tools hooks` installs a pre-commit hook that formats changed Go files with `gofmt`, runs linters for the changed file types, and stops the commit on failure.
9. The pre-commit hook is a compiled Go binary, not a shell script.

### Test standards

- Unit tests for each tool subcommand, covering argument parsing, file detection and exit codes.
- Integration tests that run each tool on sample files and verify correct output and exit codes.
- End-to-end tests that run the full lint, build and test pipeline on a minimal project fixture.
- 98% code coverage for Go.

---

## Epic 2: libcoffin

### Problem statement

Zombie needs a container runtime that can run rootless, locked-down scratch containers for the seven services and for functions. The runtime must support nested containers (function containers inside the zombied container), cgroup v2 resource limits, seccomp filters and a C interface for cgo.

### Solution

Implement libcoffin as a C++23 static library in `libcoffin/`, with a C interface. It provides the operations `create`, `start`, `run`, `state`, `list`, `kill` and `delete`. It supports OCI bundles (config.json and root filesystem), rootless containers with user namespaces, mount/PID/IPC/UTS/cgroup/network namespaces, nested containers, read-only root filesystem via `pivot_root`, bind mounts, tmpfs, proc, device files, cgroup v2 memory and CPU limits, capability dropping, `no_new_privs`, seccomp filters, file descriptor passing and exit code reporting. It has an observability interface that sends logs and stats to zombie-logs and zombie-stats over Unix sockets, consistent with the other services. Build with CMake, Ninja and Clang, linked with glibc and libc++.

### Invariants

1. No exception crosses the C interface. Every exception is converted to an error code and a message.
2. All exception classes derive from one project base exception, which inherits `std::runtime_error`. Code never throws a standard library exception directly.
3. Strict RAII — no manual memory management. Every resource (memory, file descriptors, mounts, namespaces) is managed by RAII.
4. No recursion except tail calls.
5. Each `.h` file declares one entity. Each `.cpp` file defines one entity.
6. Headers in `include/`, tests in `test/`, both mirror `src/`.
7. Each test file defines exactly one test function with prefix `unit_`, `integration_` or `e2e_`.
8. Every file has a Doxygen header (`@file`, `@copyright`). Every class, function, method and test has `@name`, `@brief`, and `@param`/`@return`/`@throws` where applicable.
9. clang-tidy and cppcheck pass with strictest settings — all checks enabled, every warning is an error, no suppressed warnings except in the config file with a written reason.

### Acceptance criteria

1. `create` creates a container from an OCI bundle without starting the binary.
2. `start` starts the binary in a created container.
3. `run` creates and starts a container in one step.
4. `state` reports the state of a container.
5. `list` lists all containers.
6. `kill` sends a signal to a container.
7. `delete` removes a container and its resources; `--force` stops a running container first.
8. Containers are rootless: user namespace with mapped UIDs/GIDs.
9. Containers have mount, PID, IPC, UTS, cgroup and network namespaces.
10. Root filesystem is read-only via `pivot_root`.
11. cgroup v2 memory and CPU limits are enforced per container.
12. Seccomp filter allows only the system calls a Go program needs; all others are blocked.
13. Capabilities are dropped and `no_new_privs` is set.
14. File descriptors (sockets, stdin) can be passed to the container.
15. Nested containers work: a container created inside another container can create its own containers.
16. The C interface returns error codes and messages for all failure cases.
17. The Go package `internal/coffin` calls libcoffin through cgo and exposes a Go API.
18. The observability interface sends logs and stats over Unix sockets to zombie-logs and zombie-stats.

### Test standards

- Unit tests (GoogleTest) for each operation and each namespace/cgroup/seccomp feature.
- Integration tests that create, start, interact with and destroy containers.
- End-to-end tests that run nested containers with resource limits, seccomp and capability restrictions.
- 98% C++ code coverage.

---

## Epic 3: Proto Definitions

### Problem statement

The seven services and the SDK communicate over Unix sockets and gRPC. Without a shared contract, these interfaces cannot be built or tested independently.

### Solution

Define all service interfaces as `.proto` files in `proto/`. This includes the frame protocol (frame type, message ID, raw bytes, chunking), the internal gRPC services between hosts, the log record wrapper, the stats message (health, heartbeat, key/value records with typed values), and the function-to-function call contract. Each function's `.proto` file (next to its source) defines the messages it accepts and returns. `zombie dev build` generates Go code from all proto files, including typed calls for function-to-function communication and typed read/write for the called function. Code generation is owned by Epic 12 (Zombie CLI); this epic defines the proto files themselves.

### Invariants

1. Every interface between services is defined in `.proto` files in the repository.
2. A change to an interface follows the semantic versioning compatibility rules.
3. Proto files pass the protobuf linter in `go run ./tools lint`.

### Acceptance criteria

1. The frame protocol is defined: frame type (request/response), message ID, raw bytes, chunking.
2. The log record protobuf is defined with separate fields for each part of the record, and a wrapper with the logger name as a `bytes` field.
3. The stats message is defined with a health boolean, a heartbeat uint64, and repeated key/value records where the value is a oneof with int32, int64, uint32, uint64, float, double and bool.
4. The inter-host gRPC services are defined for zombie-edge, zombie-cron, zombie-cfg and zombie-hub.
5. The function-to-function call contract is defined: a protobuf request message, a response message, and an error as a protobuf status (code, message, details).
6. Generated Go code compiles and is importable.

### Test standards

- Unit tests that verify generated code compiles and round-trips messages correctly.
- Compatibility tests that verify backward-compatible changes do not break deserialization.
- 98% code coverage for any hand-written code in `proto/`.

---

## Epic 4: zombie-logs

### Problem statement

The cluster needs a logging service on each host that receives structured logs from all functions and services over separate Unix sockets, writes them as Parquet files, enforces rate limits per socket and respects retention policies. The SDK and all services depend on zombie-logs to receive their log output, so it must exist before they can be tested end-to-end.

### Solution

Implement zombie-logs in `cmd/zombie-logs/` and `internal/logs/`. It receives protobuf log records from each service and function through dedicated Unix sockets, each with its own rate limit. Each logger has its own pipeline: a goroutine batches records and writes Parquet files. Logs are never merged across loggers. Files share one schema and load as a single table. Structured data is stored in one key/value map column. Parquet files survive a restart and are deleted when older than the retention time. zombie-logs has a health check endpoint and a metrics endpoint.

### Invariants

1. No log contains anything about encryption: no key, hash of a key, encryption operation or GPG output. The only exception is "certificate renewal failed" with the domain name.
2. Each service has its own socket to zombie-logs with a separate rate limit — one service cannot flood and block another.
3. Logs are never merged across loggers.

### Acceptance criteria

1. zombie-logs receives protobuf log records over Unix sockets from all services and functions.
2. Each socket has its own configurable rate limit.
3. Each logger has its own pipeline and writes its own set of Parquet files.
4. Parquet files survive a restart.
5. Files older than the retention time are automatically deleted.
6. The health check endpoint reports the status of zombie-logs.
7. The metrics endpoint exposes operational metrics.
8. Files share one schema and are loadable as a single database table.

### Test standards

- Unit tests for the batching pipeline, Parquet writing, rate limiting and retention logic.
- Integration tests that send log records and verify correct Parquet output, rate limit enforcement and file rotation.
- End-to-end tests that run zombie-logs with multiple producers and verify complete log capture.
- 98% Go code coverage.

---

## Epic 5: zombie-stats

### Problem statement

The cluster needs a stats service on each host that receives typed stats from all functions and services over separate Unix sockets, organizes them by namespace (one per function and per service) and writes them as Parquet files. The SDK and all services depend on zombie-stats to receive their stats output, so it must exist before they can be tested end-to-end.

### Solution

Implement zombie-stats in `cmd/zombie-stats/` and `internal/stats/`. It receives protobuf stats messages (health, heartbeat, repeated typed key/value records) through dedicated Unix sockets, each with its own rate limit. Stats are organized by namespace: each function has a namespace named with its logical name, and each service has one named with the service name. Namespaces never collide because lint rejects a function with a service name. It writes Parquet files, respects retention policies, and has health check and metrics endpoints.

### Invariants

1. Each service has its own socket to zombie-stats with a separate rate limit.
2. Function and service namespace names never collide.
3. Stats use one protobuf message type for both function and runtime stats.

### Acceptance criteria

1. zombie-stats receives protobuf stats messages over Unix sockets from all services and functions.
2. Each socket has its own configurable rate limit.
3. Stats are organized by namespace: one per function (logical name) and one per service (service name).
4. Parquet files survive a restart.
5. Files older than the retention time are automatically deleted.
6. The health check endpoint reports the status of zombie-stats.
7. The metrics endpoint exposes operational metrics.
8. The protobuf stats message supports all typed values: int32, int64, uint32, uint64, float, double, bool.

### Test standards

- Unit tests for namespace routing, Parquet writing, rate limiting and retention logic.
- Integration tests that send stats from multiple producers and verify correct namespace separation and Parquet output.
- End-to-end tests that run zombie-stats with realistic loads and verify completeness.
- 98% Go code coverage.

---

## Epic 6: Zombie SDK

### Problem statement

Function authors need a library that handles the runtime lifecycle (decorator, signals, cleanup), request/response I/O across protocols (HTTP, gRPC, raw TCP, raw UDP), structured logging, stats, configuration key/values, secrets with secure deletion, and goroutine management — all without exposing the internal socket and channel mechanics.

### Solution

Implement the SDK in `sdk/` with these packages: `sdk/runtime` (decorator), `sdk/request`, `sdk/response`, `sdk/log`, `sdk/stats`, `sdk/cfg`, `sdk/secrets`, `sdk/zombie` (`zombie.Go`), and `sdk/internal` (scope, sockets — not importable by functions). The decorator wraps the entry point function: creates context and channels, binds them to `sdk/internal`, starts socket goroutines, runs the entry point via `zombie.Go`, handles errors and panics, flushes logs and stats, destroys secrets, and returns the exit code. `zombie.Go` replaces bare `go` statements and recovers panics. `secrets.Value` wraps a byte slice with `Destroy` for secure zeroing and a GC finalizer as a backstop. The SDK supplies trusted root CA certificates so HTTPS works in containers that have no certificate files.

### Invariants

1. All data passed through the SDK uses byte slices, not strings, except where a string is required or helps performance.
2. `sdk/internal` is not importable by function code.
3. A panic in any goroutine started by `zombie.Go` becomes an error that ends the invocation — it does not crash the process.
4. `secrets.Value.Destroy` overwrites the bytes with zeros. A destroyed value returns an error on every later use. All copies share the same bytes and state.
5. The decorator destroys every secret value before any exit, including panics.
6. `log.Flush` and `stats.Flush` hold the mutex only to copy records to a channel; they never block on I/O. If the channel is full, records are dropped.

### Acceptance criteria

1. The decorator creates context, channels and socket goroutines, runs the entry point, and returns exit code 0 for nil, non-zero for error.
2. `request.Read` returns the request body as a byte slice for HTTP/gRPC; returns the next data/packet for TCP/UDP; returns `io.EOF` when the connection/session ends.
3. `response.Write` sends data as a byte slice. For HTTP/gRPC it can be called multiple times to stream. For UDP it sends one packet.
4. `request.Protocol`, `request.Method`, `request.Path`, `request.Host`, `request.Header`, `request.Headers`, `request.Trailers`, `request.Deadline`, `request.ClientAddress`, `request.TLS` return the correct values for HTTP and gRPC.
5. `response.Status`, `response.Header`, `response.Trailer` set response metadata. Status must be set before the first `response.Write`; headers must be set before the first `response.Write`. A later call returns an error.
6. `zombie.Go` starts a goroutine that recovers panics and converts them to errors.
7. `log.Emergency`, `log.Alert`, `log.Critical`, `log.Error`, `log.Warning`, `log.Notice`, `log.Informational`, `log.Debug` each accept a message and structured key/value data. Records are protobuf.
8. `stats.CreateKey` returns a typed emitter. `stats.CreateCounter` returns a counter with increment, decrement, add, subtract, multiply, divide, peek. Errors on wraparound and divide by zero.
9. `cfg.Get`, `cfg.Set`, `cfg.Delete`, `cfg.List` operate on the function's namespace via the cfg socket. `cfg.Set` returns an error on conflict.
10. `secrets.Get` returns a `secrets.Value`. `secrets.Set` takes a name, value and encryption option. `secrets.List` returns names. All go through the cfg socket.
11. `secrets.Value.Destroy` zeroes the bytes. A second `Destroy` is a no-op. Using a destroyed value returns an error.
12. The decorator flushes logs and stats and waits for zombied to have the data before any exit.
13. The SDK supplies trusted root CA certificates. HTTPS connections from function code work without certificate files in the container.

### Test standards

- Unit tests for every SDK function and method.
- Integration tests that exercise the decorator lifecycle, socket communication, flush and cleanup.
- End-to-end tests that run a function binary and verify request/response, logging, stats, cfg and secret behavior.
- 98% Go code coverage.

---

## Epic 7: zombie-cfg

### Problem statement

The cluster needs a distributed configuration store that replicates to all hosts without a leader, supports concurrent changes with conflict resolution, enforces change locks during instability, and provides function namespaces with encrypted secret storage.

### Solution

Implement zombie-cfg in `cmd/zombie-cfg/` and `internal/cfg/`. It stores three types of data separately: the fast map table (in-memory, gossip, no versions), key/value configuration (Merkle tree, versions, branches, merges, gossip), and schedule records (on disk, no versions). It supports function namespaces (each with its own Merkle tree), encrypted secrets (symmetric GPG with namespace keys encrypted by a cluster key), change locks (quorum lock, host lock, operator lock, function lock), tombstones (automatic and manual), and the apply history. Gossip exchanges changes with three random hosts every second. Quorum is more than half of all available hosts in the configuration. zombie-cfg has a health check endpoint.

### Invariants

1. Quorum is more than half of all available hosts in the configuration, not more than half of the hosts a host can see.
2. No more than one side of a new partition can have a quorum.
3. A branch is atomic: all of it merges or none of it does.
4. Neither the CLI nor any log ever contains a key, a hash of a key, an encryption operation or the output of GPG. The only exception is "certificate renewal failed" with the domain name.
5. The cluster key and namespace keys never leave the servers. The CLI never receives them.
6. A function cannot access the namespace of another function.
7. Tombstones, TLS certificate renewals and upgrades under function lock are exempt from the operator lock.

### Acceptance criteria

1. The fast map table stores rows in memory with TTL. Rows expire if not refreshed. A touch with a higher refresh counter restarts the TTL. The service that started the replica (zombie-edge or zombie-cron) touches each row every quarter of the TTL.
2. Key/value configuration uses a Merkle tree. Two hosts compare root hashes and exchange only differing keys.
3. Changes follow the branch model: branch from main, lock as a version, replicate, merge on all hosts. Concurrent branches merge in the order of their random numbers. Same-key conflicts roll back the later branch.
4. Gossip exchanges changes with three random hosts every second.
5. The quorum lock prevents changes until a quorum of hosts has been online for the quorum lock time (default 5 minutes).
6. The host lock prevents a host from making changes until it has been online for the host lock time (default 10 minutes). A host under the host lock redirects a change request to a host that is not locked.
7. The operator lock (`zombie lock` / `zombie unlock`) refuses all configuration changes except tombstones, restores, MAJOR upgrades under function lock, and TLS renewals.
8. The function lock stops functions from starting, drains running replicas, and locks configuration.
9. Automatic tombstones are written when an available host is offline longer than the tombstone TTL. Manual tombstones can be written by the CLI.
10. A host returning after failure merges its configuration: older versions move forward; conflicting changes roll back. When its host lock ends, the cluster clears the tombstone and the host counts toward the quorum again.
11. Network partition recovery: the side with fewer hosts backs off; equal sides use random tiebreaker. If the partition lasts longer than the tombstone TTL, each side tombstones the other and operates as its own cluster. When the partition ends, the two sides merge with the same conflict rules.
12. Each function namespace has its own Merkle tree and is autonomous from other namespaces.
13. Secrets with encryption enabled are stored encrypted with the namespace key, which is encrypted with the cluster key. `zombie init` has the first host create the cluster key.
14. The apply history records each apply with its hash, datetime and outcome (applied, conflicted or failed) in its own Merkle tree.
15. Schedule records (grants, starts, retries, results) survive a restart and are exempt from change locks.
16. The cluster stats include the tombstone count.
17. The health check endpoint reports the status of zombie-cfg.

### Test standards

- Unit tests for the Merkle tree, branch/merge logic, conflict resolution, lock timers, TTL expiry and gossip exchange.
- Integration tests that run multiple zombie-cfg instances and verify replication, quorum behavior, partition handling and lock enforcement.
- End-to-end tests that exercise the full configuration lifecycle including concurrent changes, namespace isolation and encrypted secrets.
- 98% Go code coverage.

---

## Epic 8: zombie-hub

### Problem statement

Function binaries must be available on every host so that an invocation never waits for a download. The system needs binary storage with efficient replication using diffs, version tracking and rollback support.

### Solution

Implement zombie-hub in `cmd/zombie-hub/` and `internal/hub/`. It stores binaries identified by file name, logical name and hash. It replicates all binaries to all hosts by gossip using compressed binary diffs. It keeps the current version as a full binary ready to run, and older versions as diffs. It reports which hosts have which binaries to zombie-edge and zombie-cron. A new function cannot be invoked until a quorum of hosts has its binary. A new version switches when a quorum has it. Rollback uses stored older versions rebuilt from diffs. zombie-hub has a health check endpoint.

### Invariants

1. An invocation never waits for a binary download — the binary is always local.
2. zombie-hub checks every received binary against its hash in zombie-cfg. A mismatch causes a discard and full binary fetch.
3. The current version is always stored as a full binary ready to run; only older versions are stored as diffs.

### Acceptance criteria

1. `zombie apply` uploads a binary with file name, logical name and hash.
2. zombie-hub replicates binaries to all hosts by gossip.
3. Replication uses compressed binary diffs when the receiving host has a prior version.
4. If the hash of a rebuilt binary does not match, the host discards it and fetches the full binary.
5. A new function is not invokable until a quorum of hosts has its binary.
6. A new version of a function switches when a quorum has the new binary; the old version serves until then.
7. zombie-hub keeps the configured number of older versions (default one) as diffs for rollback.
8. Rollback rebuilds the older version from its diff before the switch.
9. zombie-hub reports which hosts have which binaries.
10. The health check endpoint reports the status of zombie-hub.

### Test standards

- Unit tests for binary diff creation, application and hash verification.
- Integration tests that run multiple zombie-hub instances and verify gossip replication, diff transfer and quorum-based switching.
- End-to-end tests that deploy, update and roll back a function binary across a multi-host setup.
- 98% Go code coverage.

---

## Epic 9: zombied

### Problem statement

Each host needs a daemon that starts and supervises the containers of all seven services, orchestrates function containers with resource limits, manages the five Unix sockets per replica, handles egress networking through a user-space network stack, and retries failed requests.

### Solution

Implement zombied in `cmd/zombied/` and `internal/zombied/`, with the launcher in `internal/launcher/`. The launcher (runs on host) uses libcoffin to start the six service containers and the zombied container. The containers of all seven services are embedded in the zombied binary. The runtime (runs inside the zombied container) uses its own libcoffin to create function containers. Each replica gets five Unix sockets (inbound, outbound, logs, stats, cfg) and a virtual network interface (TUN device) for egress. zombied enforces memory limits (OOM kills the replica), CPU limits (throttle), replica limits, and runtime limits (SIGKILL, never retried). Egress goes through the TUN to zombied, which rebuilds connections with a user-space network stack, checks egress rules and passes allowed connections to zombie-edge. DNS lookups are filtered by egress rules. The container has no cert files — trusted root CAs are built into the function binary via the SDK. zombied has a health check endpoint. The launcher runs as a non-root user whose only privileges are to listen on ports below 1024 and to manage its delegated cgroup subtree.

### Invariants

1. A replica's stdout and stderr point to `/dev/null`.
2. Each replica has five Unix sockets and no network port. Egress uses only the virtual network interface.
3. A replica that exceeds its maximum runtime is killed with SIGKILL and never retried.
4. zombied passes function logs and stats to zombie-logs and zombie-stats with rate limits per function.
5. The container is rootless, has no Linux capabilities, and its seccomp filter allows only the system calls a Go program needs.
6. The binary in a function container is the only file, in the read-only directory `/opt/bin`.

### Acceptance criteria

1. The launcher starts the six service containers and the zombied container via libcoffin under systemd, as a non-root user with delegated cgroup subtree and port-binding privileges.
2. The runtime creates function containers nested inside the zombied container.
3. The containers of all seven services are embedded in the zombied binary.
4. Each replica has five Unix sockets: inbound, outbound, logs, stats, cfg.
5. Memory limits are enforced via cgroup v2; exceeding kills the replica.
6. CPU limits are enforced via cgroup v2; exceeding throttles the replica.
7. Replica limits are enforced per function per host; excess is refused and zombie-edge selects another host.
8. Runtime limits are enforced; exceeding triggers SIGKILL, zombie-edge is notified, and the failure is never retried. This applies to all protocols including raw TCP and raw UDP.
9. Egress networking works via TUN device and user-space network stack.
10. Egress rules are enforced: destination, port and protocol checked; disallowed connections refused.
11. DNS lookups are filtered by egress rules; zombie-edge resolves allowed names.
12. If egress is disabled, the replica has no virtual network interface.
13. zombied retries a crashed replica in a new container (unless runtime exceeded). An error returned by the function is not retried.
14. If zombied restarts, it re-runs interrupted HTTP and gRPC requests in new containers. zombie-edge sends these requests again.
15. zombied pulls function binaries from the local zombie-hub.
16. `zombied start`, `zombied stop`, `zombied restart` work under systemd via Cobra.
17. The health check endpoint reports the status of zombied.

### Test standards

- Unit tests for resource limit enforcement, socket setup, egress rule matching and frame routing.
- Integration tests that start containers, enforce limits, test egress filtering and verify retry behavior.
- End-to-end tests that run the full zombied lifecycle: start services, deploy a function, invoke it, verify egress, trigger failures and retries.
- 98% Go code coverage.

---

## Epic 10: zombie-edge

### Problem statement

The cluster needs an edge service that terminates client connections (HTTPS, gRPC, raw TCP, raw UDP), routes requests to the correct function on the correct host, load-balances across hosts, manages TLS certificates, proxies function-to-function calls, and handles retries when a host or container fails.

### Solution

Implement zombie-edge in `cmd/zombie-edge/` and `internal/edge/`. It listens on port 443 for HTTPS and gRPC (virtual hosts by FQDN) and on configured ports for raw TCP and raw UDP. It terminates TLS (three methods: manual, letsencrypt, cloudflare). It selects a host using the fast map table from zombie-cfg and binary availability from zombie-hub. It converts between external protocols and the internal frame format. For function-to-function calls, it uses a mapping from logical name to function identifier. It enforces rate limits (429/RESOURCE_EXHAUSTED), request size limits (413/RESOURCE_EXHAUSTED), and handles retries: container crash retries on the same host, zombied/host failure retries on another host after the retry delay, respecting the count and time limit. Raw TCP and UDP are never retried. Certificates are replicated to all hosts via zombie-cfg. zombie-edge has a health check endpoint. zombie-edge keeps a constant connection to zombie-cfg through two Unix sockets: one for reads and one for writes. zombie-edge writes the fast map table rows for replicas it starts and refreshes them every quarter of the TTL.

### Invariants

1. zombie-edge never drops or changes a header, for HTTP or for gRPC.
2. No more than one host runs a certificate request or renewal at a time (selected by claim).
3. Raw TCP and raw UDP traffic passes through without reading or converting.
4. A request that is partially responded to is never retried.

### Acceptance criteria

1. HTTPS and gRPC connections are terminated with TLS on port 443.
2. Virtual host routing by FQDN (Host/`:authority` header); fallback to IP-based rule; no match refuses the request.
3. Raw TCP connections: one connection starts one replica, served until close.
4. Raw UDP sessions: packets from same client address/port form a session, one session starts one replica, session ends on idle timeout.
5. TLS certificates are obtained via manual, letsencrypt (HTTP-01) or cloudflare (DNS-01) methods.
6. Certificates are replicated to all hosts via zombie-cfg as encrypted secrets in the namespace of zombie-edge. Automatic renewal 30 days before expiry, selected by claim. Only one host requests or renews at a time.
7. Rate limits are enforced: 429 for HTTP, RESOURCE_EXHAUSTED for gRPC.
8. Request size limits are enforced against the memory limit of the function: 413 for HTTP, RESOURCE_EXHAUSTED for gRPC.
9. Host selection uses the fast map table and binary availability.
10. Container crash: retry on the same host in a new container.
11. zombied/host failure: keep client connection, wait for retry delay, retry on same host if back, otherwise another host.
12. Retries respect the count and time limit from zombie.yaml. If the zombie-edge holding the client connection stops, the client must retry.
13. Raw TCP failure: RST to client (FIN only on normal close). Raw UDP failure: drop silently.
14. Function-to-function calls route by logical name via the function identifier mapping. zombie-edge records the caller in a mapping to return the response.
15. zombie-edge returns 502/UNAVAILABLE only when all retries are exhausted, with a message that the error came from Zombie.
16. zombie-edge writes and refreshes fast map table rows for the replicas it starts.
17. The health check endpoint reports the status of zombie-edge.

### Test standards

- Unit tests for routing logic, rate limiting, TLS certificate handling, retry state machine and protocol conversion.
- Integration tests that run zombie-edge with mock backends and verify routing, retries, TLS and rate limits.
- End-to-end tests that exercise the full request path: client → zombie-edge → zombied → function → response, including failure and retry scenarios, across protocols.
- 98% Go code coverage.

---

## Epic 11: zombie-cron

### Problem statement

The cluster needs a decentralized scheduler that runs scheduled functions exactly once (unless retries are enabled), with no leader, using quorum-based claims that survive host failures and network partitions.

### Solution

Implement zombie-cron in `cmd/zombie-cron/` and `internal/cron/`. It reads schedules from zombie-cfg, determines host ranking by hashing (function ID, scheduled time, host ID), and acquires claims through quorum grants. It records invocations (started, complete, failed) on a quorum before and after execution. It renews claims during function runs and stops the function before grants expire. It handles failures: host failure before recording → next host claims; function failure → marked failed (or retried if enabled); host failure during run → grants expire, next host retries if enabled. The quorum for claims counts tombstoned hosts, so a partition side without a quorum of original hosts cannot run schedules. All schedules are in UTC. `zombie init` and `zombie join` fail if the host clock is not synchronized with NTP. zombie-cron has a health check endpoint. zombie-cron writes and refreshes fast map table rows for replicas it starts, and reads from zombie-hub to know which hosts have each function's binary.

### Invariants

1. Every scheduled invocation must run, and must run exactly once unless its schedule enables retries.
2. Scheduling has no leader. No host is elected or assigns invocations to others.
3. Two hosts cannot both hold a quorum for the same claim, so only one host starts an invocation.
4. The quorum for a claim counts tombstoned hosts.
5. A host that cannot renew its claim stops the function before the grants expire.

### Acceptance criteria

1. Schedules are read from zombie-cfg and evaluated in UTC.
2. Host ranking is deterministic: hash of (function ID, scheduled time, host ID), same on every host.
3. The first host in the order asks for the claim; after the claim delay, the next host asks.
4. A host gets the claim only when a quorum of hosts grants it.
5. The invocation is recorded as started on a quorum before the function starts.
6. zombie-cron tells zombied to start the function and waits for confirmation. Repeated requests do not start a second replica.
7. Claims are renewed while the function runs. A grant expires if not renewed within the claim TTL.
8. The result (complete or failed) is recorded on a quorum after the function exits.
9. No host grants a claim for an invocation that is already recorded as started, complete or failed (except for retries).
10. Retries: disabled by default. When enabled, each retry is recorded with its number on a quorum before it starts. When no retries remain, marked as failed.
11. If a quorum is not online at the scheduled time, the invocation starts when a quorum returns (late but not lost).
12. If the function lock is in place, the invocation starts after the unlock.
13. Grants and records survive a restart and are exempt from change locks.
14. zombie-cron writes and refreshes fast map table rows for replicas it starts.
15. The health check endpoint reports the status of zombie-cron.

### Test standards

- Unit tests for the ranking hash, claim state machine, TTL expiry and retry counting.
- Integration tests that run multiple zombie-cron instances and verify claim acquisition, quorum enforcement, renewal and failure handling.
- End-to-end tests that schedule functions across multiple hosts, inject failures at every stage and verify exactly-once execution.
- 98% Go code coverage.

---

## Epic 12: Zombie CLI

### Problem statement

Operators and developers need a command-line tool that builds, tests and runs functions, manages the cluster (init, join, plan, apply, lock, backup, restore), and manages secrets — all over gRPC with mTLS authentication.

### Solution

Implement the CLI in `cmd/zombie/` and `internal/cli/` using the Cobra framework. Commands: `help`, `init`, `join`, `plan`, `apply`, `apply logs`, `lock`, `unlock`, `function lock`, `function unlock`, `backup`, `restore`, `secret set`, `secret get`, `dev lint`, `dev build`, `dev test`, `dev local start`, `dev local stop`, `dev local reset`, `dev local logs`.

`zombie dev build` generates `main` for each function (decorating the entry point named in zombie.yaml), generates typed calls from each function's `.proto` file for function-to-function communication, and builds the static Go binaries. The file name is derived from the logical name: lowercase with hyphens.

`init` hardens the host to CIS Level 1, installs and configures a time synchronization service (chronyd on RHEL/Rocky, ntpd on Debian/Ubuntu, chosen automatically for the detected OS), creates the signing key and cluster key, connects over SSH (non-root with sudo, key-based auth, fingerprint verification). `join` hardens the host to CIS Level 1, installs and configures time synchronization the same way, uploads files including the mTLS certificate (signed by the CLI's signing key, valid for 3,650 days), configures the host, starts zombied under systemd as a non-root user, runs automated health checks (all seven services pass, mTLS connectivity to existing hosts, cluster configuration version matches). It fails if the host does not support cgroup v2 or user namespaces, or if the host clock is not synchronized with NTP.

`plan` runs lint first (stops on failure), compares zombie.yaml with the cluster, writes a plan file (YAML with planned changes, hash of zombie.yaml, hash of cluster version), changes nothing.

`apply` executes the plan with pre-checks (conflict, dead host, missing secret, removal requires `--force`), host join first, health wait, then other changes, with rollback on failure. `apply` can use a plan file and then does not plan again.

`backup` locks the cluster, has zombie-cfg decrypt encrypted secrets in memory, compress with gzip, encrypt with the operator's GPG public key (sent to the server), and downloads only the encrypted result. Plain text secrets are excluded and the CLI warns. `restore` function-locks, waits for drain, extracts only the session key via GPG (using a dummy message so the full backup is never decrypted on the operator's machine), sends session key + encrypted backup to the server, which decrypts and re-encrypts secrets with the new cluster's keys. The user must have GPG installed.

### Invariants

1. The CLI refuses to connect as root over SSH.
2. The plain text of a backup never exists on the operator's machine, on disk or in memory.
3. The operator's private key never leaves the operator's machine. The session key opens only that one backup.
4. The session key is passed through a file descriptor or in memory, never as a command-line argument, and never written to disk. The CLI and the server overwrite it with zeros after use, and the server does the same with the plain text.
5. The value of a secret is never in zombie.yaml.
6. The signing key for mTLS certificates is stored on the CLI machine, never on the cluster. Certificates are valid for 3,650 days with no renewal in the MVP.
7. The name of a secret is a single identifier in camel case, without spaces.
8. Every host in the cluster is hardened to CIS Level 1. `init` and `join` apply it; `apply` verifies and repairs it.

### Acceptance criteria

1. `zombie help` and `zombie help <command>` display correct help.
2. `zombie init <ip>` hardens the host to CIS Level 1, installs and configures time synchronization (chronyd on RHEL/Rocky, ntpd on Debian/Ubuntu, auto-detected), starts a new cluster: creates signing key, sets up the host, creates cluster key. Skips quorum and host locks (nothing to conflict with).
3. `zombie join <ip>` hardens the host to CIS Level 1, installs and configures time synchronization the same way, adds a host: uploads files including mTLS certificate, configures, starts zombied under systemd, runs health checks (all seven services, mTLS connectivity, configuration version). Fails if cgroup v2, user namespaces or NTP clock sync are missing. Prints "Your host has been bitten by a zombie." on success.
4. SSH fingerprint verification works in interactive mode (prompt on first connect, stop on change) and automated mode (`--fingerprint` flag or `ssh_fingerprint` in zombie.yaml).
5. `zombie plan` runs lint (stops on failure), compares with cluster, writes a YAML plan file with planned changes and hashes, changes nothing.
6. `zombie apply` executes: conflict check (hash mismatch → stop), dead host check (tombstone → stop), missing secret check (stop, or warn and continue under `--function-lock`), removal with `--force` only. Order: join new hosts first, wait for health and quorum lock clear, then other changes. Rollback all changes on any failure. Apply also verifies and repairs CIS Level 1 hardening on all hosts before making changes.
7. `zombie apply --function-lock` applies and leaves function lock in place.
8. `zombie apply logs` returns the apply history from zombie-cfg.
9. `zombie lock` / `zombie unlock` control the operator lock.
10. `zombie function lock` / `zombie function unlock` control the function lock with drain.
11. `zombie secret set` reads from stdin; `zombie secret get` returns the value. Both accept function or service names. `--encrypt` enables encryption. Secret names are validated as camelCase identifiers.
12. `zombie backup -f <file> --key <GPG key ID>` produces an encrypted backup. The CLI sends only the public key to the server. Plain text secrets are excluded with a warning. The CLI runs `zombie unlock` after, also on failure.
13. `zombie restore -f <file>` restores a backup: function lock, wait for drain, session key extraction via GPG with dummy message, send to server, server decrypts and re-encrypts with new cluster keys, function unlock on success (lock stays on failure).
14. `zombie dev build` generates `main` for each function, generates typed calls from function `.proto` files, and builds static Go binaries. File names are lowercase with hyphens from the logical name.
15. `zombie dev lint` and `zombie dev test` run the developer tools.
16. `zombie dev local start/stop/reset/logs` manage the local environment. `start` builds and deploys functions. `reset` deletes functions, configuration, secrets, logs and stats. `logs -f` follows and streams.
17. `zombie init` and `zombie join` detect the host OS (RHEL/Rocky vs Debian/Ubuntu) and install the appropriate time synchronization service (chronyd or ntpd). The host clock must be synchronized before proceeding.
18. `zombie init` and `zombie join` harden the host to CIS Level 1 before proceeding with cluster setup.
19. `zombie apply` verifies CIS Level 1 hardening on all hosts and repairs any drift before making changes.

### Test standards

- Unit tests for argument parsing, plan diffing, conflict detection, secret name validation and code generation.
- Integration tests that exercise each command against a test cluster.
- End-to-end tests that run the full lifecycle: init, join, deploy, plan, apply, backup, restore, secrets, lock/unlock.
- 98% Go code coverage.

---

## Epic 13: Host Lifecycle and Upgrades

### Problem statement

The cluster must support host removal with an ordered drain, host availability toggling, and upgrades of the Zombie platform itself with a progressive blue-green rollout — all without data loss, missed schedules or downtime for functions that are not on the affected host.

### Solution

Implement the host removal drain sequence, host availability lifecycle, and upgrade rollout as defined in ROADMAP.md § Host removal, § Host availability and § Upgrades. These features span the CLI (`zombie apply`), zombied (drain timeout), zombie-edge (draining state), zombie-cron (stop claims), zombie-cfg (state deletion, copy to green), and zombie-hub (binary transfer to green).

**Host removal** (requires `--force`): drain in order — zombie-edge stops ingress, zombie-cron stops claims, zombied waits for functions then drain timeout, zombied runtime shuts down, zombie-cron shuts down, zombie-hub shuts down, zombie-edge shuts down, zombie-cfg shuts down, zombie-logs and zombie-stats flush and shut down. Then the launcher stops, zombie-cfg state is deleted including secret keys, and the host is removed from the cluster. The cluster refuses all connections from a removed host.

**Host availability**: `available: false` drains and deletes state. While unavailable: stays in config, no tombstone, no quorum count, skipped by health checks and upgrades. On return: install current version if changed, start services, take state from cluster (no merge, no conflict).

**Upgrades**: blue-green rollout. Start green services on all hosts. Green zombie-cfg forms its own cluster. Blue zombie-cfg copies state to green. Green replicates to all hosts. Blue zombie-cfg sends ongoing changes to green. Only blue zombie-cron runs schedules until cutover. Green services run only test functions until their host moves to green. Cutover one host at a time by handing the virtual IP from blue to green zombie-edge. Continue only when the current host is healthy under load. After all hosts are green, blue shuts down. Failure before first cutover: stop green, blue unchanged. Failure after a cutover: stop and report, operator corrects. MAJOR version upgrade requires function lock. Downgrades require `--force`.

### Invariants

1. Host removal deletes all zombie-cfg state including secret keys on the removed host.
2. A drained host cannot rejoin by itself. The cluster refuses connections from hosts not in its configuration.
3. An unavailable host never gets a tombstone and does not count toward any quorum.
4. During an upgrade, only the blue zombie-cron runs schedules until all hosts use green, so a scheduled invocation never runs twice.
5. After a host moves to green, there is no fallback to blue.
6. Green never sends changes back to blue.

### Acceptance criteria

1. Host removal drains in the documented 8-step order.
2. The drain timeout from zombie.yaml is respected; functions still running after it are stopped.
3. After removal, all zombie-cfg state including secret keys is deleted on the host.
4. The cluster refuses connections from a removed host even if its certificate is still valid.
5. `available: false` drains the host and deletes its state. The host stays in config and never gets a tombstone.
6. Returning an unavailable host to `available: true` installs the current version if it changed, starts services, and takes all state from the cluster with no merge.
7. Upgrades start green services on all hosts in parallel with blue.
8. Green zombie-cfg forms its own cluster; blue copies its state to green on the CLI-connected host.
9. Green replicates state to all its hosts. Blue sends ongoing changes to green until all hosts use green.
10. Only blue zombie-cron runs schedules during the upgrade. An invocation due between schedule handoff runs late but is not lost.
11. Cutover moves one host at a time by handing the virtual IP from blue to green zombie-edge.
12. Apply continues to the next host only when the green services on the current host are healthy under load.
13. Failure before first cutover: green stops, blue unchanged. Failure after a cutover: apply stops and reports.
14. MAJOR version upgrade requires function lock in place; plan and apply refuse without it.
15. Downgrade requires `--force`; uses the same rollout.

### Test standards

- Unit tests for drain ordering, availability state transitions and upgrade state machine.
- Integration tests that exercise host removal with drain, availability toggling, and upgrade rollout on a multi-host cluster.
- End-to-end tests that run the full upgrade lifecycle: deploy, upgrade, verify zero missed schedules, verify no downtime, rollback scenarios.
- 98% Go code coverage.

---

## Epic 14: zombie.yaml Schema and Validation

### Problem statement

The project needs a well-defined schema for zombie.yaml that covers all function keys, platform keys, ingress rules, egress rules and schedules, with validation that catches every misconfiguration before it reaches the cluster.

### Solution

Define the schema for zombie.yaml as described in ROADMAP.md § zombie.yaml. Implement validation in the lint tool and in `zombie plan` / `zombie apply`. Validation checks include: valid YAML format, schema version on the first line, required keys present, logical names are single identifiers in camel case, no function has a service name, entry points have correct signatures, no `go` statements in function code, `go vet` passes, no duplicate FQDN/protocol combinations, no port conflicts, TLS method and bind constraints (IP only with manual), schedule requires `ingress: disabled`, max_runtime less than global max_runtime.

### Invariants

1. A project has only one zombie.yaml, in the root of its monorepo.
2. The first line is `version`, which gives the schema version. Lint fails if the line is missing or the version is unknown.
3. Every function must have both an ingress section and an egress section.

### Acceptance criteria

1. zombie.yaml parses as valid YAML and matches the schema for its version.
2. All required keys are present; optional keys use documented defaults.
3. Logical names are validated as single camelCase identifiers. No function has a service name.
4. Source paths exist and entry point functions have no parameters and return only an error.
5. Function code has no `go` statement and passes `go vet`.
6. No two functions have the same FQDN for the same protocol.
7. No port conflicts between functions or services; `0.0.0.0` conflicts with every address on the same port.
8. An https or grpc rule binds to an IP address only if the TLS method is manual.
9. A function with a schedule has `ingress: disabled`.
10. `max_runtime` per function is less than `services.zombied.max_runtime`.
11. The hosts subsection has at least one host, and at least one is available.
12. Secret names in the `secrets` list are validated as single camelCase identifiers.

### Test standards

- Unit tests for every validation rule with valid and invalid inputs.
- Integration tests that run lint on complete zombie.yaml files and verify all checks.
- End-to-end tests that attempt `zombie plan` and `zombie apply` with invalid configurations and verify rejection.
- 98% Go code coverage.

---

## Epic 15: CI/CD and GitHub Workflows

### Problem statement

The project needs continuous integration that runs the right checks for each change, security analysis, dependency updates and release automation.

### Solution

Implement GitHub workflows in `.github/`: a CI pipeline that runs `go run ./tools changes` to select stages, then lint, cover, build and e2e in order. Enable Dependabot for dependency updates and CodeQL for security analysis of Go and C++ code. Create a release workflow that runs on version tag push, builds arm64 binaries, computes SHA-256 hashes, and publishes a GitHub release with the binaries and their hashes.

### Invariants

1. The pipeline does only the work that a change needs, on the minimum number of files.
2. A stage that is not needed is skipped and counts as passed.
3. Each stage starts only if the previous stage passed.

### Acceptance criteria

1. The CI workflow runs on pull requests and pushes to main.
2. `go run ./tools changes` selects the correct stages per changed file type (Markdown → Markdown lint only; Go → Go lint + Go tests + build + e2e; C++ → C++ lint + all tests + build + e2e; other → all). Mixed changes run everything each type needs.
3. When only some tests run, coverage applies to the changed packages.
4. Dependabot is configured for Go and C++ dependencies.
5. CodeQL runs for Go and C++ code.
6. The release workflow triggers on version tags, builds arm64 binaries, computes SHA-256 hashes and publishes a GitHub release.
7. The CLI downloads zombied from GitHub releases and checks the hash; mismatches stop installation.

### Test standards

- Tests for the `changes` tool that verify correct stage selection for every file type combination.
- Workflow syntax validation via lint.
- End-to-end tests that simulate CI runs on representative changesets.
- 98% Go code coverage for the `changes` tool.
