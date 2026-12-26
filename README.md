# Zombie

Zombie is an open-source serverless function execution environment. Each function runs as a statically linked Go binary in a locked-down scratch container on libcoffin, the project's own container runtime.

## Architecture overview

Every host runs seven services, all in containers managed by zombied:

| Service | Role |
|---|---|
| **zombied** | Orchestrates functions; starts and supervises all service containers via libcoffin |
| **zombie-edge** | Edge termination, load balancing, TLS, proxying and function endpoints |
| **zombie-cron** | Decentralized scheduler with quorum-based claims |
| **zombie-cfg** | Configuration store with Merkle trees and gossip replication |
| **zombie-hub** | Binary storage and replication via gossip with binary diffs |
| **zombie-logs** | Receives logs from all services and functions; writes Parquet files |
| **zombie-stats** | Receives stats from all services and functions; writes Parquet files |

The cluster is **fully decentralized** with no leader election and no single point of failure. Services on one host communicate over Unix sockets. Hosts communicate over gRPC with mTLS.

## Key features

- **Serverless functions as Go binaries.** Each function is one statically linked Go binary, built with the Zombie SDK, running in a minimal scratch container.
- **libcoffin container runtime.** A C++23 library statically linked into zombied. It manages rootless, locked-down containers with cgroup v2, seccomp filters, capability dropping and namespace isolation.
- **Mutual TLS everywhere.** All inter-host communication uses gRPC with mTLS authentication.
- **Gossip replication.** Configuration, binaries and state replicate across the cluster without a central coordinator. Each host exchanges changes with three random hosts every second.
- **Decentralized scheduling.** zombie-cron uses quorum-based claims so that every scheduled invocation runs exactly once.
- **Declarative configuration.** A single `zombie.yaml` defines functions, hosts, ingress, egress, schedules and secrets.

## Quick start

### Prerequisites

- Go 1.27+
- Clang/LLVM (C++23 support), with libc++ and libc++abi
- CMake 3.25+ and Ninja
- Linux (arm64 for production, amd64 for local development)

### Build

```
go run ./tools build
```

This builds libcoffin (static), all service binaries, their containers, the zombied binary with everything embedded, and the zombie CLI.

### Test

```
go run ./tools test     # unit and integration tests
go run ./tools cover    # tests with coverage (fails below 98%)
go run ./tools e2e      # end-to-end tests
```

### Run locally

```
zombie dev local start   # start a one-host local cluster
zombie dev local logs -f # follow the logs
zombie dev local stop    # stop and keep state
zombie dev local reset   # return to factory defaults
```

## CLI commands

```
zombie help [<command>]                            Show help
zombie init <ip> [--fingerprint <fp>]              Start a new cluster
zombie join <ip> [--fingerprint <fp>]              Add a host to the cluster
zombie plan [--force]                              Show planned changes
zombie apply [<plan file>] [--force] [--function-lock]
                                                   Make the cluster match zombie.yaml
zombie apply logs                                  Show the apply history
zombie lock                                        Refuse all configuration changes
zombie unlock                                      Allow configuration changes
zombie function lock                               Lock cluster and stop functions
zombie function unlock                             Unlock cluster and resume functions
zombie backup -f <file> --key <GPG key ID>         Encrypted backup
zombie restore -f <file>                           Restore a backup
zombie secret set <target> <name> [--encrypt]      Set a secret (from stdin)
zombie secret get <target> <name>                  Read a secret
zombie dev lint                                    Lint zombie.yaml and function code
zombie dev build                                   Build function binaries
zombie dev test                                    Run function tests
zombie dev local start|stop|reset|logs [-f]        Local environment
```

See [docs/cli-reference.md](docs/cli-reference.md) for full details with flags and examples.

## zombie.yaml example

```yaml
version: 1

platform:
  zombie_version: 1.0.0
  hosts:
    - ip: 192.0.2.11
      ssh_user: zombie
      resources:
        memory: 64GiB
        cpu: 16
        max_replicas: 500
    - ip: 192.0.2.12
      ssh_user: zombie
      available: false
  services:
    zombied:
      drain_timeout: 10m
      max_runtime: 3600
      logs: { parquet_file_size: 64MiB, flush_interval: 5s, rate_limit: 5000 }
      stats: { flush_interval: 10s, rate_limit: 2000 }
    zombie-edge:
      fast_map_ttl: 20s
      tls: { method: letsencrypt }
      logs: { parquet_file_size: 64MiB, flush_interval: 5s, rate_limit: 5000 }
      stats: { flush_interval: 10s, rate_limit: 2000 }
    zombie-cfg:
      quorum_lock: 5m
      host_lock: 10m
      logs: { parquet_file_size: 64MiB, flush_interval: 5s, rate_limit: 1000 }
      stats: { flush_interval: 10s, rate_limit: 500 }

functions:
  - name: createOrder
    description: Accepts an order and requests a receipt.
    source: ./functions/create-order
    entry_point: CreateOrder
    max_runtime: 10
    resources: { memory: 128MiB, cpu: 0.5, max_replicas: 50 }
    ingress:
      external:
        - protocol: https
          bind: orders.example.com
          rate_limit: 100
    egress:
      endpoints: [sendReceipt]
    retries: { count: 1, delay: 2s, time_limit: 30s }
    logs: { parquet_file_size: 64MiB, flush_interval: 5s, rate_limit: 500 }
    stats: { flush_interval: 10s, rate_limit: 100 }
    cfg: { replica_rate_limit: 50, namespace_rate_limit: 500 }
```

See [docs/zombie-yaml.md](docs/zombie-yaml.md) for the complete schema reference.

## Development

All project tools are written in Go and run with `go run ./tools`:

```
go run ./tools help [<command>]    Show help
go run ./tools lint                Run all linters
go run ./tools build               Build everything
go run ./tools test                Unit and integration tests
go run ./tools cover               Coverage check (98% minimum)
go run ./tools e2e                 End-to-end tests
go run ./tools changes <commit>    Select CI stages for a change
go run ./tools hooks               Install pre-commit hook
```

The pre-commit hook is a compiled Go binary (not a shell script). It formats changed Go files with `gofmt`, runs the appropriate linters, and blocks the commit on failure.

**Restrictions:** No shell scripts, no Python, no Perl, no Makefiles. All tooling is Go.

## Project structure

```
zombie/
├── .github/              GitHub workflows, Dependabot, CodeQL
├── cmd/                  One main package per binary
│   ├── zombie/           CLI
│   ├── zombied/          Launcher and runtime
│   ├── zombie-edge/      zombie-cron/  zombie-cfg/
│   ├── zombie-hub/       zombie-logs/  zombie-stats/
├── internal/             Internal Go packages
│   ├── cli/              CLI implementation
│   ├── coffin/           Go-to-libcoffin via cgo
│   ├── launcher/         zombied launcher
│   ├── zombied/          zombied runtime
│   ├── edge/ cron/ cfg/ hub/ logs/ stats/
│   ├── lifecycle/        Host lifecycle
│   └── yamlschema/       zombie.yaml schema validation
├── sdk/                  Zombie SDK (functions import this)
│   ├── request/ response/ log/ stats/ cfg/ secrets/
│   ├── zombie/           zombie.Go
│   ├── runtime/          Decorator
│   ├── tls/              Embedded root CA certificates
│   └── internal/         Scope and sockets (not visible to functions)
├── proto/                .proto files for all service interfaces
├── libcoffin/            C++23 container runtime library
│   ├── CMakeLists.txt    cmake/  include/  src/  test/
├── tools/                Project tools: go run ./tools
├── test/                 e2e/ and functions/ for tests
├── docs/                 Detailed documentation
├── go.mod  go.sum        One module: github.com/asymmetric-effort/zombie
├── ROADMAP.md            Full design specification
└── LICENSE               MIT
```

## Contributing

1. Fork the repository and create a feature branch from `main`.
2. Install the pre-commit hook: `go run ./tools hooks`
3. Make your changes. Follow the coding standards in [docs/development.md](docs/development.md).
4. Run `go run ./tools lint` and `go run ./tools cover` locally.
5. Open a pull request against `main`.

All work is tracked in GitHub issues organized as Roadmap -> Epics -> Stories. Each story includes a test plan with happy and sad path tests for every acceptance criterion.

## Documentation

- [Architecture](docs/architecture.md)
- [Getting started](docs/getting-started.md)
- [CLI reference](docs/cli-reference.md)
- [SDK reference](docs/sdk-reference.md)
- [zombie.yaml reference](docs/zombie-yaml.md)
- [Operations](docs/operations.md)
- [Security](docs/security.md)
- [Development](docs/development.md)

## License

MIT -- see [LICENSE](LICENSE).
