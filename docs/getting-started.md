# Getting started

This guide walks through building Zombie, running the local development environment, and deploying your first function.

## Prerequisites

| Requirement | Version | Notes |
|---|---|---|
| Go | 1.27+ | Required for all Zombie code |
| Clang/LLVM | C++23 support | Required for libcoffin, with the static libraries of libc++ and libc++abi |
| CMake | 3.25+ | Builds libcoffin |
| Ninja | Any recent | Build system for CMake |
| Linux | arm64 (production) or amd64 (development) | Only Linux is supported |

Optional for production:

- GPG for backup encryption
- SSH key-based authentication for host init and join

## Clone and build

```
git clone https://github.com/asymmetric-effort/zombie.git
cd zombie
```

Install the pre-commit hook:

```
go run ./tools hooks
```

Build everything:

```
go run ./tools build
```

This runs four steps in order:

1. Builds libcoffin as a static library with CMake, Ninja and Clang
2. Builds the static Go binaries of all seven services and packs each into its container
3. Builds the zombied binary with libcoffin linked in and service containers embedded
4. Builds the zombie CLI binary

The binaries are placed in `build/bin/`. The build fails if a tool from the table above is missing. It runs only on Linux, because libcoffin uses Linux system calls.

`zombied start` extracts the embedded containers to `/opt/zombie/bundles`, or to the directory in `--bundle-dir`. A zombied binary that was built with `go build` has no containers and does not start.

Run the linter and tests:

```
go run ./tools lint
go run ./tools test
go run ./tools cover   # fails if coverage is below 98%
```

## Run the local development environment

The local environment is a one-host cluster that runs the same seven services in the same containers as production.

Start it:

```
zombie dev local start
```

This starts the environment, builds your functions and deploys them. Follow the logs:

```
zombie dev local logs -f
```

Stop the environment (keeps state):

```
zombie dev local stop
```

Return to factory defaults (deletes functions, configuration, secrets, logs and stats):

```
zombie dev local reset
```

## Deploy your first function

### 1. Create zombie.yaml

In the root of your project, create `zombie.yaml`:

```yaml
version: 1

platform:
  zombie_version: 1.0.0
  hosts:
    - ip: 192.0.2.11
      ssh_user: zombie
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
    zombie-cron:
      claim_ttl: 30s
      claim_delay: 5s
      logs: { parquet_file_size: 64MiB, flush_interval: 5s, rate_limit: 1000 }
      stats: { flush_interval: 10s, rate_limit: 500 }
    zombie-cfg:
      quorum_lock: 5m
      host_lock: 10m
      logs: { parquet_file_size: 64MiB, flush_interval: 5s, rate_limit: 1000 }
      stats: { flush_interval: 10s, rate_limit: 500 }
    zombie-hub:
      older_binary_versions: 1
      logs: { parquet_file_size: 64MiB, flush_interval: 5s, rate_limit: 1000 }
      stats: { flush_interval: 10s, rate_limit: 500 }
    zombie-logs:
      metrics_port: 9101
      retention: 720h
    zombie-stats:
      metrics_port: 9102
      retention: 720h

functions:
  - name: hello
    description: Returns a greeting.
    source: ./functions/hello
    entry_point: Hello
    max_runtime: 10
    resources: { memory: 128MiB, cpu: 0.5, max_replicas: 50 }
    ingress:
      external:
        - protocol: https
          bind: hello.example.com
          rate_limit: 100
    egress: disabled
    retries: { count: 1, delay: 2s, time_limit: 30s }
    logs: { parquet_file_size: 64MiB, flush_interval: 5s, rate_limit: 500 }
    stats: { flush_interval: 10s, rate_limit: 100 }
    cfg: { replica_rate_limit: 50, namespace_rate_limit: 500 }
```

### 2. Write a function

Create `functions/hello/hello.go`:

```go
package hello

import (
    "github.com/asymmetric-effort/zombie/sdk/log"
    "github.com/asymmetric-effort/zombie/sdk/request"
    "github.com/asymmetric-effort/zombie/sdk/response"
)

// Hello is the entry point function that zombie.yaml names.
func Hello() error {
    body, err := request.Read()
    if err != nil {
        return err
    }

    log.Informational([]byte("hello called"), map[string][]byte{
        "bodySize": []byte(fmt.Sprintf("%d", len(body))),
    })

    return response.Write([]byte("Hello from Zombie"))
}
```

### 3. Lint and build

```
zombie dev lint
zombie dev build
```

`zombie dev build` generates the `main` package, decorates the entry point function, and produces a statically linked binary.

### 4. Test locally

```
zombie dev test
```

This runs your unit tests, sets up a local cluster, deploys the function, runs end-to-end tests, and tears down the cluster.

For interactive testing:

```
zombie dev local start
curl https://hello.example.com/
zombie dev local logs
zombie dev local stop
```

### 5. Deploy to production

Plan the changes:

```
zombie plan
```

This compares zombie.yaml with the cluster, shows what will change, and writes a plan file. Review the output, then apply:

```
zombie apply
```

## Next steps

- [CLI reference](cli-reference.md) for all commands and flags
- [SDK reference](sdk-reference.md) for the full function SDK API
- [zombie.yaml reference](zombie-yaml.md) for the complete schema
- [Operations](operations.md) for host management, upgrades and backups
- [Security](security.md) for the security model
