# Security

This document describes the security model of Zombie. For the full specification, see [ROADMAP.md](../ROADMAP.md).

## mTLS between hosts

All inter-host communication uses gRPC with mutual TLS authentication.

- `zombie init` creates the signing key, which stays with the CLI and is never stored on the cluster.
- `zombie init` and `zombie join` sign a certificate for each host, valid for 3,650 days.
- The cluster refuses every connection from a host that is not in its configuration, even if the certificate is still valid.
- The MVP has no certificate renewal.

## CIS Level 1 hardening

`zombie init` and `zombie join` harden each host to CIS Level 1. Before making changes, `zombie apply` verifies CIS Level 1 on all available hosts and repairs any drift.

## Container lockdown

### Seccomp filters

Each function container has a seccomp filter that allows only the system calls a Go program needs. All other system calls are blocked. This minimizes the kernel attack surface for each function.

### Capability dropping

Function containers drop all Linux capabilities. The `no_new_privs` flag is set, so a function cannot gain privileges through execve or other means.

### Rootless containers

All containers are rootless. libcoffin creates user namespaces and maps user and group identifiers. zombied runs under systemd as a non-root user whose only privileges are:

- Listening on ports below 1024
- Managing its delegated cgroup subtree

### Read-only root file system

The root file system of every function container is read-only. The binary is the only file, in `/opt/bin`. The container is a scratch container with no shell, no utilities and no writable directories except tmpfs mounts.

### Namespace isolation

Each function container has its own mount, PID, IPC, UTS, cgroup and network namespaces. A function cannot see processes, files or network traffic of other functions or of the host.

### Network isolation

Each function container has one virtual network interface (TUN device) for egress only. The interface accepts no incoming connections -- all ingress goes through zombie-edge and reaches the function on its inbound Unix socket.

zombied holds the other end of the TUN device and enforces egress rules:

1. The function opens a connection to an outside destination
2. Packets go through the virtual interface to zombied
3. zombied rebuilds the connection with a user-space network stack
4. zombied checks destination, port and protocol against the egress rules
5. Allowed connections pass through zombie-edge to the destination

DNS lookups follow the same path. zombied answers only for destinations the egress rules allow. If egress is disabled, the container has no virtual interface.

## Encrypted secrets

### Key hierarchy

Two types of symmetric GPG keys protect secrets:

| Key | Scope | Created by | Stored on |
|---|---|---|---|
| **Cluster key** | Encrypts namespace keys only | `zombie init` on the first host | Every host (replicated via mTLS) |
| **Namespace key** | Encrypts secrets in one namespace | zombie-cfg, when a namespace is created | Every host (replicated as ciphertext via gossip) |

A breach of one namespace key exposes only the secrets of that one function or service. The CLI never receives either key.

### Encryption flow

When encryption is enabled for a secret (`--encrypt`):

1. The CLI reads the value from stdin and sends it to one host over gRPC with mTLS
2. zombie-cfg encrypts the value with the namespace key (symmetric GPG)
3. The encrypted value replicates to all hosts by gossip as ciphertext
4. When a function reads the secret, zombie-cfg decrypts it in memory and returns the plain text

When encryption is disabled (default), the secret is stored as plain text on disk on every host.

### Secure deletion

The project invariant "avoid strings, use byte slices" enables secure deletion. Byte slices can be overwritten with zeros before release:

- `secrets.Value.Destroy()` overwrites the bytes with zeros
- The decorator calls `DestroyAll()` before every exit, including panics
- The SDK and zombied overwrite their own buffers that held plain text
- An attacker reading memory later can learn the size of a secret but not its content

## Backup security model

### Backup

The operator provides their GPG key. Only the public key is sent to the server:

1. The CLI locks the cluster
2. zombie-cfg decrypts encrypted secrets in memory (keys of the old cluster are not available after a rebuild)
3. The server compresses with gzip, encrypts with the operator's public key
4. The CLI downloads only the encrypted result -- data never leaves the server as plain text
5. The CLI unlocks the cluster

### Restore

GPG encrypts each backup with a random session key, then encrypts that session key with the operator's public key.

1. The CLI recovers only the session key from the encrypted backup
2. The CLI sends the session key with the encrypted backup to one host over gRPC with mTLS
3. The server decrypts the backup in memory only
4. zombie-cfg matches namespaces by logical name and re-encrypts secrets with the new cluster's keys

### Rules for session keys

- **The plain text of a backup must never exist on the operator's machine, on disk or in memory.**
- The CLI gives GPG only the encrypted session key with a dummy message in place of the backup data, because the normal GPG option that shows a session key also decrypts the full message.
- The operator's private key never leaves the operator's machine. The session key opens only that one backup.
- The CLI and server pass the session key through a file descriptor or in memory, never as a command-line argument, and never write it to disk.
- The CLI discards GPG output after use because it can contain the session key.
- The server decrypts the backup only in memory.
- The CLI and server overwrite the session key with zeros after use, and the server does the same with the plain text.

## No encryption data in logs

The services, the CLI and the SDK never log:

- A key
- A hash of a key
- An encryption operation
- The output of GPG

The only exception: a failed certificate renewal logs "certificate renewal failed" and the domain name, with no cryptographic data.

## TLS certificates for clients

zombie-edge terminates TLS for HTTP and gRPC connections from clients. Three methods:

| Method | Certificate source | Renewal |
|---|---|---|
| `manual` | Operator's own PKI | Operator replaces files and runs apply |
| `letsencrypt` | Let's Encrypt, HTTP-01 challenge | Automatic, 30 days before expiry |
| `cloudflare` | Let's Encrypt via Cloudflare DNS-01 | Automatic, 30 days before expiry |

For letsencrypt and cloudflare, zombie-edge determines domains from the `bind` keys of functions. Only one host requests or renews the certificate, selected by a claim. zombie-cfg replicates the certificate and key to all hosts by gossip as encrypted secrets.

## Resource limits

zombied enforces resource limits to prevent a function from affecting others:

- **Memory:** The kernel stops a replica that exceeds its limit (OOM kill). This is a failure with normal retry rules.
- **CPU:** The kernel slows a replica at its limit without stopping it.
- **Replicas:** zombied refuses a new replica at the per-function or per-host maximum. zombie-edge selects another host.
- **Runtime:** zombied kills a replica (SIGKILL) that exceeds max_runtime. This is never retried.
- **Rate limits:** Logs and stats have per-function rate limits. cfg has per-replica and per-namespace rate limits.
