# Architecture

This document describes the system architecture of Zombie. For the full specification, see [ROADMAP.md](../ROADMAP.md).

## Seven services

Every host in a Zombie cluster runs seven services. systemd starts only zombied, which then starts and supervises the containers of all seven services, including its own.

| Service | Role | Communication |
|---|---|---|
| **zombied** | Orchestrates functions, manages containers via libcoffin | Unix sockets to all services |
| **zombie-edge** | Edge termination, load balancing, TLS, proxying | Accepts external traffic on port 443; gRPC to other hosts |
| **zombie-cron** | Decentralized scheduler | gRPC to zombie-cron on other hosts for claims |
| **zombie-cfg** | Configuration store, Merkle trees, gossip replication | gRPC to zombie-cfg on other hosts for gossip |
| **zombie-hub** | Binary storage, gossip replication with binary diffs | gRPC to zombie-hub on other hosts |
| **zombie-logs** | Log collection, Parquet file writer | Receives logs from all services via Unix sockets |
| **zombie-stats** | Stats collection, Parquet file writer | Receives stats from all services via Unix sockets |

Each service runs in its own thin, hardened container with only one binary. The services are written in Go and reuse as much of the Zombie SDK as possible.

## Communication model

### Intra-host: Unix sockets

Services on the same host communicate exclusively over Unix sockets. Each of the five main services (zombied, zombie-edge, zombie-cron, zombie-cfg, zombie-hub) has its own dedicated socket to zombie-logs and another to zombie-stats. This separation means one service cannot flood the log or stats pipeline and block another.

### Inter-host: gRPC with mTLS

All communication between hosts uses gRPC with mutual TLS authentication. The signing key for mTLS certificates is created during `zombie init` and stays with the CLI -- it is never stored on the cluster. Certificates are valid for 3,650 days.

### Gossip protocol

For all gossip, each host exchanges changes with three random hosts once every second. This applies to:

- Configuration replication (zombie-cfg)
- Binary replication (zombie-hub)
- Fast map table updates (zombie-cfg)
- Schedule record propagation (zombie-cron)

### Service interfaces

Every interface between services is defined in `.proto` files in the `proto/` directory. These files are the contract between the services.

## Container model

### libcoffin

libcoffin is Zombie's container runtime. It is a C++23 library statically linked into zombied, not a separate binary. It provides:

- **OCI bundle support.** Reads config.json and the root file system per the OCI runtime specification.
- **Rootless containers.** Creates user namespaces and maps user/group identifiers.
- **Namespace isolation.** Creates mount, PID, IPC, UTS, cgroup and network namespaces.
- **Resource limits.** Sets memory and CPU limits via cgroup v2.
- **Security lockdown.** Drops all capabilities, sets `no_new_privs`, applies seccomp filters.
- **File descriptor passing.** Passes open sockets to containers, including stdin.

### Nested containers

The container architecture is two levels deep:

1. The **zombied launcher** runs on the host outside any container. It uses libcoffin to start the containers of all seven services.
2. The **zombied runtime** runs inside the zombied container. It uses its own copy of libcoffin to create function containers, which are nested inside the zombied container.

This makes zombied a self-contained unit. If zombied restarts, it can find and manage its function containers.

### Function containers

Each function container follows strict rules:

- Scratch container managed directly by libcoffin
- The binary is the only file, in the read-only directory `/opt/bin`
- Rootless with no Linux capabilities
- Seccomp filter allows only the system calls a Go program needs
- Five Unix sockets to zombied (inbound, outbound, logs, stats, cfg)
- One virtual network interface (TUN device) for egress only
- stdout and stderr point to `/dev/null`

### Five sockets per replica

| Socket | Direction | Content |
|---|---|---|
| Inbound (stdin) | zombied -> function | Incoming requests and responses to outgoing calls |
| Outbound | function -> zombied | Responses and outgoing calls to other functions |
| Logs | function -> zombied | Protobuf log records |
| Stats | function -> zombied | Protobuf stats messages, health and heartbeat |
| cfg | Bidirectional | Key/value reads and writes, secrets access |

## Decentralized design

### No leader

The cluster has no leader election and no single point of failure. This is a core invariant of the project.

### Quorum

Quorum is more than half of all available hosts in the configuration, regardless of which hosts a given host can see. This ensures no more than one side of a network partition can have a quorum.

### Gossip replication

Configuration is stored in Merkle trees and replicated by gossip. Two hosts compare root hashes; if they differ, the hosts compare lower levels and exchange only the keys that differ.

Changes follow a Git-like model:

1. A change starts as a branch of the main configuration
2. zombie-cfg locks the change as a version
3. Gossip replicates the branch to all hosts
4. When every reachable host has all branches, each host merges them

Concurrent changes carry random numbers for deterministic merge ordering. If two branches change the same key, the first in the random order stays and the other rolls back.

### Change locks

Two automatic locks prevent configuration changes while the cluster is unstable:

- **Quorum lock** (default 5 minutes): No host makes changes until a quorum has been online continuously for this period.
- **Host lock** (default 10 minutes): A host cannot make changes until it has been online continuously for this period.

The operator can also lock the cluster manually with `zombie lock` or `zombie function lock`.

### Tombstones

A tombstone removes a dead host from the configuration. It is written automatically if an available host is offline longer than the tombstone TTL (default 48 hours), or manually by the operator. When a tombstoned host returns, it merges its configuration with the cluster and, after its host lock ends, the tombstone is cleared.

## Target platform

Only Linux systems are supported, on the arm64 architecture. The MVP does not support amd64. Local development uses linux/amd64.
