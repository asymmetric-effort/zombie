# CLI reference

The Zombie CLI is a Go application built with the Cobra framework. It builds, tests and runs functions, and controls all services over gRPC with mTLS authentication.

## Cluster commands

### zombie init

Start a new cluster on a host.

```
zombie init <ip> [--fingerprint <fingerprint>]
```

**What it does:**

1. Connects over SSH with key-based authentication (refuses root)
2. Verifies the host's SSH fingerprint (interactive prompt or `--fingerprint`)
3. Hardens the host to CIS Level 1
4. Installs and configures time synchronization (chronyd on RHEL/Rocky, ntpd on Debian/Ubuntu)
5. Creates the mTLS signing key (stays with the CLI, never stored on the cluster)
6. Sets up the host as a cluster of one
7. Creates the cluster key for encrypted secrets

**Flags:**

| Flag | Description |
|---|---|
| `--fingerprint <fp>` | Expected SSH fingerprint. If omitted, the CLI prompts interactively |

**Example:**

```
zombie init 192.0.2.11
zombie init 192.0.2.11 --fingerprint "SHA256:abc123..."
```

### zombie join

Add a host to the cluster.

```
zombie join <ip> [--fingerprint <fingerprint>]
```

**What it does:**

1. Hardens the host and configures time synchronization
2. Uploads files including the mTLS certificate
3. Configures the host and starts zombied under systemd as a non-root user
4. Gives the host the address of an existing host; the new host gets configuration by gossip
5. Runs automated tests: health checks, mTLS connectivity, configuration version

The CLI prints "Your host has been bitten by a zombie." on success.

**Requirements:**

- The host must support cgroup v2 and user namespaces
- The SSH user must be non-root with sudo

**Flags:** Same as `zombie init`.

### zombie plan

Show the changes that would be made and write a plan file.

```
zombie plan [--force]
```

Runs lint first and stops if lint fails. Compares zombie.yaml with the cluster, shows what will change, and writes a plan file containing the planned changes, the hash of zombie.yaml, and the hash of the cluster's current version.

**Flags:**

| Flag | Description |
|---|---|
| `--force` | Allow downgrades and removals in the plan |

### zombie apply

Make the cluster match zombie.yaml.

```
zombie apply [<plan file>] [--force] [--function-lock]
```

Can use a plan file (skips replanning). Without a plan file, plans and applies in one step.

**Pre-flight checks:**

- Verifies CIS Level 1 hardening on all available hosts, repairs drift
- Stops on conflict (cluster changed after plan, hash mismatch)
- Stops on dead host (host with tombstone in zombie.yaml)
- Stops on missing secret (unless `--function-lock` is used, which shows a warning)
- Requires `--force` to remove functions or hosts

**Order of changes:**

1. Joins new hosts first
2. Waits for cluster health before proceeding
3. Applies all other changes
4. Rolls back all changes if any step fails

**Flags:**

| Flag | Description |
|---|---|
| `--force` | Allow removals of functions and hosts |
| `--function-lock` | Leave the function lock in place after apply (for rebuild workflows) |

**Examples:**

```
zombie apply
zombie apply plan-2026-12-23.yaml
zombie apply --force
zombie apply --function-lock   # for cluster rebuild
```

### zombie apply logs

Show the apply history from zombie-cfg.

```
zombie apply logs
```

Returns a table with the hash of zombie.yaml, the date and time, and the outcome (applied, conflicted, or failed) for each apply.

### zombie lock / unlock

```
zombie lock      # refuse all configuration changes
zombie unlock    # allow configuration changes again
```

While locked:

- All hosts refuse configuration changes (apply, join, secret, restore)
- Exceptions: tombstones, restores that hold the lock, MAJOR upgrades under function lock, TLS certificate renewals
- Functions continue to run and can write to their namespaces
- The lock has no time limit

### zombie function lock / unlock

```
zombie function lock     # lock cluster AND stop functions
zombie function unlock   # unlock cluster AND resume functions
```

Does everything `zombie lock` does, plus:

- Stops functions from starting (requests and schedules)
- Running replicas drain with the same timeout as host removal
- Draining replicas can still call other functions to finish their work

## Secret commands

### zombie secret set

```
zombie secret set <function | service> <name> [--encrypt]
```

Sets a secret. The value is read from standard input (never in shell history). The target can be a function name or a service name (e.g., `zombie-edge`).

**Flags:**

| Flag | Description |
|---|---|
| `--encrypt` | Enable encryption for the secret (symmetric GPG with the namespace key) |

**Example:**

```
echo -n "s3cr3t" | zombie secret set createOrder dbPassword --encrypt
zombie secret set zombie-edge cloudflareApiToken --encrypt < token.txt
```

Secret names must be a single identifier in camelCase, without spaces.

### zombie secret get

```
zombie secret get <function | service> <name>
```

Returns the value of a secret.

**Example:**

```
zombie secret get createOrder dbPassword
```

## Backup and restore

### zombie backup

```
zombie backup -f <file> --key <GPG key ID>
```

Writes an encrypted backup of all namespaces in zombie-cfg.

**What it does:**

1. Runs `zombie lock`
2. zombie-cfg decrypts encrypted secrets in memory
3. Compresses with gzip, encrypts with the operator's GPG public key
4. Downloads only the encrypted result (data never leaves the server as plain text)
5. Runs `zombie unlock` (even if backup fails)

The backup includes encrypted secrets but excludes plain-text secrets (a warning names them).

**Flags:**

| Flag | Description |
|---|---|
| `-f <file>` | Output file path (required) |
| `--key <id>` | GPG key ID (required) |

### zombie restore

```
zombie restore -f <file>
```

Restores a backup to the cluster.

**What it does:**

1. Runs `zombie function lock` and waits for replicas to drain
2. Uses GPG to recover only the session key (never decrypts the full backup locally)
3. Sends the session key with the encrypted backup to one host over gRPC with mTLS
4. The server decrypts and matches namespaces by logical name
5. zombie-cfg re-encrypts secrets with the new cluster's keys
6. Runs `zombie function unlock` (stays locked on failure)

**Rebuild workflow:**

```
zombie apply --function-lock
zombie restore -f backup.gpg
zombie function unlock
```

## Developer commands

### zombie dev lint

```
zombie dev lint
```

Checks zombie.yaml and function code without a cluster connection. Validates:

- zombie.yaml syntax and schema compliance
- At least one host, at least one available host
- Function max_runtime less than global max_runtime
- Function names are camelCase identifiers, not service names
- Entry point function signature: no parameters, returns only error
- No `go` statements (must use `zombie.Go`)
- `go vet` passes
- No FQDN conflicts for the same protocol
- No port conflicts between functions or with services
- TLS method and bind address compatibility

### zombie dev build

```
zombie dev build
```

Builds each function's binary. The file name is derived from the logical name: camelCase becomes lowercase-with-hyphens (e.g., `resizeImage` becomes `resize-image`).

Generates `main`, which decorates the entry point function:

```go
func main() {
    run := runtime.Decorate(createorder.CreateOrder)
    exitCode, _ := run()
    os.Exit(exitCode)
}
```

### zombie dev test

```
zombie dev test
```

1. Runs Go unit tests of each function
2. Sets up a local one-host cluster
3. Builds and deploys functions, runs end-to-end tests
4. Removes the local environment and reports results

Ignores the hosts subsection, so tests never affect production.

### zombie dev local

```
zombie dev local start    # start the environment and deploy functions
zombie dev local stop     # stop, keep state
zombie dev local reset    # return to factory defaults
zombie dev local logs     # show logs
zombie dev local logs -f  # follow logs
```

The local environment is a one-host cluster identical to what `zombie dev test` uses, but it stays running until you stop it.
