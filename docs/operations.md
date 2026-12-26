# Operations

This guide covers the operational workflows for managing a Zombie cluster.

## Host init and join

### Initialize a new cluster

```
zombie init <ip> [--fingerprint <fingerprint>]
```

This sets up the first host of the cluster. The CLI:

1. Connects over SSH with key-based authentication (refuses to connect as root)
2. Verifies the SSH fingerprint (interactive prompt or `--fingerprint` flag)
3. Hardens the host to CIS Level 1
4. Installs time synchronization (chronyd on RHEL/Rocky, ntpd on Debian/Ubuntu, auto-detected)
5. Creates the mTLS signing key (stays with the CLI, never on the cluster)
6. Sets up the host as a one-host cluster
7. Creates the cluster key for encrypted secrets
8. Skips quorum lock and host lock (nothing to conflict with)

### Add a host

```
zombie join <ip> [--fingerprint <fingerprint>]
```

The CLI:

1. Hardens the host and configures time synchronization
2. Uploads files including the mTLS certificate (valid for 3,650 days)
3. Configures and starts zombied under systemd as a non-root user with capabilities to listen on ports below 1024 and manage its cgroup subtree
4. The new host gets configuration from an existing host by gossip
5. Runs automated tests: health checks for all seven services, mTLS connectivity, configuration version agreement

**Requirements:** cgroup v2 and user namespaces must be supported on the host.

**Success message:** "Your host has been bitten by a zombie."

### SSH fingerprint verification

- **Interactive:** If no fingerprint is given, the CLI shows the fingerprint on first connect and waits for confirmation. It does not ask again unless the fingerprint changes.
- **Automated:** Provide the fingerprint via `--fingerprint` or in the `ssh_fingerprint` field of zombie.yaml. The CLI stops if it does not match.

## Plan and apply workflow

### Plan

```
zombie plan [--force]
```

1. Runs lint; stops if lint fails
2. Compares zombie.yaml with the cluster
3. Shows what will change
4. Writes a plan file (YAML) with planned changes, the hash of zombie.yaml, and the hash of the cluster's current version

### Apply

```
zombie apply [<plan file>] [--force] [--function-lock]
```

**Pre-flight checks:**

| Check | Behavior |
|---|---|
| CIS Level 1 drift | Verified on all available hosts; repaired before changes |
| Conflict | Cluster changed after the plan (hash mismatch); apply stops |
| Dead host | Host with tombstone in zombie.yaml; apply stops |
| Missing secret | Apply stops unless `--function-lock` is used (shows warning) |
| Removal | Requires `--force` to remove functions or hosts |

**Order of changes:**

1. Join new hosts first
2. Wait for cluster health (every service on every available host passes health check, quorum lock clear)
3. Apply all other changes
4. Roll back all changes if any step fails

**Apply history:**

```
zombie apply logs
```

Shows the apply history from zombie-cfg: hash, date/time, outcome (applied, conflicted, or failed).

## Host removal

Removing a host is destructive and requires `--force`. The drain order is:

1. **zombie-edge** enters draining state, marks endpoints as closed, accepts no new ingress
2. **zombie-cron** makes no new claims
3. **zombied** accepts no new requests, waits for running functions to finish (up to drain_timeout)
4. **zombied runtime** shuts down, then **zombie-cron** shuts down
5. **zombie-hub** shuts down
6. **zombie-edge** shuts down
7. **zombie-cfg** shuts down
8. **zombie-logs** and **zombie-stats** flush queues to Parquet files and shut down

After all services stop, the launcher stops. Apply deletes all state including secret keys and removes the host from the cluster configuration. A drained host cannot rejoin by itself.

## Host availability

To take a host offline without removing it, set `available: false` in zombie.yaml and apply.

**While unavailable:**

- Stays in the configuration
- Never gets a tombstone
- Does not count toward quorum
- Health checks and upgrades skip it

**When set back to `available: true`:**

1. If the Zombie version changed, apply installs the current version first
2. Starts the services
3. Takes all state from the cluster (no merge, no conflict)

## Upgrades

If `zombie_version` in zombie.yaml is newer than what the cluster runs, apply performs a progressive blue-green rollout:

1. Start green services on every host alongside blue (no load)
2. Green zombie-cfg forms its own cluster; apply runs tests
3. Blue zombie-cfg copies state to green; blue zombie-hub sends binaries to green
4. Green replicates to all hosts; apply verifies
5. Both clusters run in parallel; blue sends new changes to green until cutover
6. Only blue zombie-cron runs schedules until blue disables them on all hosts
7. Apply verifies green health and runs test functions
8. Cutover one host at a time (IP address handover from blue to green zombie-edge)
9. After all hosts use green, blue services shut down

**Failure behavior:**

- Before first host moves to green: green stops, blue continues unchanged
- After a host moves to green: no fallback to blue. Fix with a new version
- MAJOR version upgrade requires the function lock

**Downgrade:** Refused unless `--force` is used. A forced downgrade uses the same rollout.

## Backup and restore

### Backup

```
zombie backup -f <file> --key <GPG key ID>
```

1. `zombie lock` (functions continue running)
2. zombie-cfg decrypts encrypted secrets in memory
3. Compress with gzip, encrypt with operator's GPG public key
4. Download only the encrypted result (plain text never leaves the server)
5. `zombie unlock` (even if backup fails)

The backup includes encrypted secrets. Plain-text secrets are excluded (the CLI names them in a warning). After a rebuild, set them again.

### Restore

```
zombie restore -f <file>
```

1. `zombie function lock`, wait for replicas to drain
2. CLI recovers only the GPG session key (never decrypts the full backup locally)
3. Sends session key with encrypted backup to one host over gRPC with mTLS
4. Server decrypts, matches namespaces by logical name
5. zombie-cfg re-encrypts secrets with new cluster keys
6. `zombie function unlock` (stays locked on failure)

**Security rules for backup/restore:**

- Plain text never exists on the operator's machine (disk or memory)
- The private key never leaves the operator's machine
- Session keys are passed via file descriptor or memory, never command-line arguments
- The CLI and server overwrite session keys with zeros after use

### Rebuild a cluster

```
zombie apply --function-lock
zombie restore -f backup.gpg
zombie function unlock
```

## Secrets management

### Set a secret

```
echo -n "value" | zombie secret set <function|service> <name> [--encrypt]
```

The value is read from stdin (never in shell history). Secret names are camelCase identifiers.

### Get a secret

```
zombie secret get <function|service> <name>
```

### Pre-deployment secrets

An operator can set a secret before the function is deployed. The function identifier is generated at that point, and deployment uses it.

### Encryption model

- **Disabled (default):** Stored as plain text on disk on every host
- **Enabled (`--encrypt`):** Encrypted with symmetric GPG using the namespace key

## Monitoring

### Health checks

Every service has a health check endpoint. The cluster uses these to:

- Verify host readiness during join
- Confirm health before apply proceeds
- Detect failures for tombstone decisions
- Validate green services during upgrades

### Metrics

Only zombie-logs and zombie-stats expose metrics endpoints, on the ports configured in zombie.yaml:

```yaml
zombie-logs:
  metrics_port: 9101
zombie-stats:
  metrics_port: 9102
```

### Logs

Logs are written as Parquet files by zombie-logs. They follow RFC 5424 severity levels and include structured data. Files share one schema and load into a database as a single table. Each function has its own set of files, separated by logger name.

Retention is automatic: zombie-logs deletes files older than the configured retention time.

### Stats

Stats are written as Parquet files by zombie-stats. Each function and each service has its own namespace. Retention works the same as for logs.

### Cluster stats

The cluster stats include the tombstone count. A drop in cluster size needs attention.
