# zombie.yaml reference

All declarative configuration is in `zombie.yaml`. A project has only one, in the root of its monorepo. The first line must be `version`, which gives the schema version. Lint checks the file against that version and fails if the line is missing or the version is unknown.

## Top-level structure

```yaml
version: 1          # required, always the first line

platform:
  # cluster-wide settings

functions:
  # list of function definitions
```

## Platform keys

### platform.zombie_version

The version of the Zombie services that the cluster runs. Change this to trigger an upgrade.

### platform.hosts

| Key | Required | Default | Description |
|---|---|---|---|
| `ip` | Yes | -- | IP address of the host; zombie-edge uses it as its virtual IP |
| `ssh_user` | Yes | -- | Non-root SSH user with sudo |
| `ssh_fingerprint` | No | -- | Expected SSH fingerprint for automated verification |
| `available` | No | `true` | Whether the host is available |
| `resources.memory` | No | -- | Memory limit for all functions on the host |
| `resources.cpu` | No | -- | CPU limit for all functions on the host |
| `resources.max_replicas` | No | -- | Maximum replicas across all functions on the host |

### platform.tombstone_ttl

Time before an offline available host is automatically tombstoned. Default: `48h`.

### platform.services

#### zombied

| Key | Description |
|---|---|
| `drain_timeout` | How long to wait for functions to finish during drain |
| `max_runtime` | Global maximum runtime in seconds; default and upper limit for all functions |
| `logs.parquet_file_size` | Parquet log file size |
| `logs.flush_interval` | Log flush interval |
| `logs.rate_limit` | Log rate limit (records/second) |
| `stats.flush_interval` | Stats flush interval |
| `stats.rate_limit` | Stats rate limit (records/second) |

#### zombie-edge

| Key | Description |
|---|---|
| `fast_map_ttl` | TTL of fast map table rows |
| `tls.method` | `manual`, `letsencrypt` or `cloudflare` |
| `tls.cert_file` | Certificate file path (manual only) |
| `tls.key_file` | Key file path (manual only) |
| `tls.ca_file` | CA certificate file path (manual only) |
| `tls.api_token` | Name of secret holding the Cloudflare API token (cloudflare only) |
| `logs.*`, `stats.*` | Same as zombied |

#### zombie-cron

| Key | Description |
|---|---|
| `claim_ttl` | A claim expires if not renewed within this time |
| `claim_delay` | Wait before the next host in rank order asks for a claim |
| `logs.*`, `stats.*` | Same as zombied |

#### zombie-cfg

| Key | Default | Description |
|---|---|---|
| `quorum_lock` | `5m` | No changes until a quorum has been online this long |
| `host_lock` | `10m` | A host cannot change until it has been online this long |
| `logs.*`, `stats.*` | -- | Same as zombied |

#### zombie-hub

| Key | Default | Description |
|---|---|---|
| `older_binary_versions` | `1` | Number of older binary versions to keep |
| `logs.*`, `stats.*` | -- | Same as zombied |

#### zombie-logs / zombie-stats

| Key | Description |
|---|---|
| `metrics_port` | Port for the metrics endpoint |
| `retention` | How long to keep Parquet files before automatic deletion |

## Function keys

Each function is an entry under `functions:`.

| Key | Required | Default | Description |
|---|---|---|---|
| `name` | Yes | -- | Logical name, single camelCase identifier |
| `description` | Yes | -- | Description of the function |
| `source` | Yes | -- | Path to the source directory |
| `entry_point` | Yes | -- | Name of the entry point function |
| `max_runtime` | No | Global value | Maximum runtime in seconds; must be less than `services.zombied.max_runtime` |
| `resources.memory` | Yes | -- | Memory limit per replica |
| `resources.cpu` | Yes | -- | CPU limit per replica (cores) |
| `resources.max_replicas` | Yes | -- | Maximum replicas per host |
| `ingress` | Yes | -- | Ingress rules or `disabled` |
| `egress` | Yes | -- | Egress rules or `disabled` |
| `schedule` | No | -- | Cron schedule; requires `ingress: disabled` |
| `secrets` | No | -- | List of secret names (never values) |
| `retries.count` | No | `1` | Number of retries for requests |
| `retries.delay` | Yes* | -- | Delay between retries (*required if function has ingress) |
| `retries.time_limit` | Yes* | -- | Total time limit for retries |
| `logs.parquet_file_size` | Yes | -- | Parquet log file size |
| `logs.flush_interval` | Yes | -- | Log flush interval |
| `logs.rate_limit` | Yes | -- | Log rate limit (records/second) |
| `stats.flush_interval` | Yes | -- | Stats flush interval |
| `stats.rate_limit` | Yes | -- | Stats rate limit |
| `cfg.replica_rate_limit` | Yes | -- | cfg calls/second per replica |
| `cfg.namespace_rate_limit` | Yes | -- | cfg calls/second per namespace |

## Ingress rules

Every function must have an `ingress` section. Set to `disabled` for functions that only do egress or run on a schedule.

### External ingress

```yaml
ingress:
  external:
    - protocol: https     # https, grpc, tcp, or udp
      bind: orders.example.com
      rate_limit: 100
```

| Key | Required | Description |
|---|---|---|
| `protocol` | Yes | `https`, `grpc`, `tcp` or `udp`. HTTP without TLS is not supported |
| `bind` | Yes | FQDN or IP address. For `https`/`grpc`, port is always 443. For `tcp`/`udp`, use the `port` key |
| `port` | For tcp/udp | Network port |
| `rate_limit` | Yes | Requests per second enforced by zombie-edge |
| `idle_timeout` | For udp | Idle timeout for UDP sessions |

**Routing rules:**

- zombie-edge maps requests by FQDN in the Host header (or `:authority` for HTTP/2 and gRPC)
- If no FQDN rule matches, falls back to the IP address rule
- Two functions cannot share the same protocol and bind value
- For tcp/udp, two functions cannot share the same protocol, bind and port
- Rate limit exceeded: 429 for HTTP, RESOURCE_EXHAUSTED for gRPC
- Request larger than memory limit: 413 for HTTP, RESOURCE_EXHAUSTED for gRPC
- An `https` or `grpc` rule binds to an IP address only if TLS method is `manual`

### Endpoint ingress

For function-to-function calls:

```yaml
ingress:
  endpoints:
    - createOrder
```

Lists the functions that are allowed to call this function, by logical name.

### Disabled

```yaml
ingress: disabled
```

Required for scheduled functions.

## Egress rules

Every function must have an `egress` section. Set to `disabled` for functions that only receive requests.

### Endpoint egress

```yaml
egress:
  endpoints:
    - sendReceipt
```

For one function to call another, the caller's egress must name the target AND the target's ingress must name the caller.

### External egress

```yaml
egress:
  external:
    - destination: api.mail.example.com
      protocol: https
      port: 443
```

| Key | Required | Description |
|---|---|---|
| `destination` | Yes | Hostname or IP of the external service |
| `protocol` | Yes | `grpc`, `http`, `https`, `tcp` or `udp` |
| `port` | Yes | Network port |

zombied checks http, https and grpc as TCP. All other egress is blocked.

### Disabled

```yaml
egress: disabled
```

The function has no virtual network interface when egress is disabled.

## Schedule

```yaml
schedule:
  cron: "0 2 * * *"        # Linux cron syntax, UTC
  retries:
    enabled: true           # default false
    count: 2
    interval: 5m
```

| Key | Required | Default | Description |
|---|---|---|---|
| `schedule.cron` | Yes | -- | Linux cron syntax. All times are UTC |
| `schedule.retries.enabled` | No | `false` | Whether retries are enabled |
| `schedule.retries.count` | If enabled | -- | Number of retries |
| `schedule.retries.interval` | If enabled | -- | Interval between retries |

A function with a schedule must have `ingress: disabled`. The schedule retries replace the function's retry parameters.

## Full annotated example

```yaml
version: 1                          # schema version, always first line

platform:
  zombie_version: 1.0.0             # the Zombie version the cluster runs
  hosts:
    - ip: 192.0.2.11
      ssh_user: zombie              # non-root, with sudo
      ssh_fingerprint: "SHA256:abc" # optional, for automated fingerprint verification
      resources:                    # optional host-level limits
        memory: 64GiB
        cpu: 16
        max_replicas: 500
    - ip: 192.0.2.12
      ssh_user: zombie
      resources:
        memory: 16GiB
        cpu: 4
        max_replicas: 100
    - ip: 192.0.2.13
      ssh_user: zombie
      available: false              # taken offline, default is true
  tombstone_ttl: 48h                # default
  services:
    zombied:
      drain_timeout: 10m
      max_runtime: 3600             # seconds, global default and upper limit
      logs:
        parquet_file_size: 64MiB
        flush_interval: 5s
        rate_limit: 5000
      stats:
        flush_interval: 10s
        rate_limit: 2000
    zombie-edge:
      fast_map_ttl: 20s
      tls:
        method: cloudflare
        api_token: cloudflareApiToken  # name of the secret, never its value
      logs:
        parquet_file_size: 64MiB
        flush_interval: 5s
        rate_limit: 5000
      stats:
        flush_interval: 10s
        rate_limit: 2000
    zombie-cron:
      claim_ttl: 30s
      claim_delay: 5s
      logs:
        parquet_file_size: 64MiB
        flush_interval: 5s
        rate_limit: 1000
      stats:
        flush_interval: 10s
        rate_limit: 500
    zombie-cfg:
      quorum_lock: 5m              # default
      host_lock: 10m               # default
      logs:
        parquet_file_size: 64MiB
        flush_interval: 5s
        rate_limit: 1000
      stats:
        flush_interval: 10s
        rate_limit: 500
    zombie-hub:
      older_binary_versions: 1     # default
      logs:
        parquet_file_size: 64MiB
        flush_interval: 5s
        rate_limit: 1000
      stats:
        flush_interval: 10s
        rate_limit: 500
    zombie-logs:
      metrics_port: 9101
      retention: 720h              # 30 days
    zombie-stats:
      metrics_port: 9102
      retention: 720h

functions:
  # An HTTPS/gRPC function called by external clients
  - name: createOrder
    description: Accepts an order and requests a receipt.
    source: ./functions/create-order
    entry_point: CreateOrder
    max_runtime: 10
    resources:
      memory: 128MiB
      cpu: 0.5
      max_replicas: 50
    ingress:
      external:
        - protocol: https
          bind: orders.example.com
          rate_limit: 100
        - protocol: grpc
          bind: orders.example.com
          rate_limit: 100
    egress:
      endpoints:
        - sendReceipt
    retries:
      count: 1
      delay: 2s
      time_limit: 30s
    logs:
      parquet_file_size: 64MiB
      flush_interval: 5s
      rate_limit: 500
    stats:
      flush_interval: 10s
      rate_limit: 100
    cfg:
      replica_rate_limit: 50
      namespace_rate_limit: 500

  # An internal function called only by createOrder
  - name: sendReceipt
    description: Sends a receipt by email.
    source: ./functions/send-receipt
    entry_point: SendReceipt
    max_runtime: 15
    resources:
      memory: 64MiB
      cpu: 0.25
      max_replicas: 50
    ingress:
      endpoints:
        - createOrder
    egress:
      external:
        - destination: api.mail.example.com
          protocol: https
          port: 443
    secrets:
      - mailApiKey
    retries:
      count: 3
      delay: 5s
      time_limit: 60s
    logs:
      parquet_file_size: 64MiB
      flush_interval: 5s
      rate_limit: 200
    stats:
      flush_interval: 10s
      rate_limit: 50
    cfg:
      replica_rate_limit: 10
      namespace_rate_limit: 100

  # A scheduled function with no ingress
  - name: nightlyReport
    description: Builds the daily sales report.
    source: ./functions/nightly-report
    entry_point: NightlyReport
    max_runtime: 1800
    resources:
      memory: 512MiB
      cpu: 1
      max_replicas: 1
    ingress: disabled
    egress:
      external:
        - destination: db.example.com
          protocol: tcp
          port: 5432
    secrets:
      - dbPassword
    schedule:
      cron: "0 2 * * *"           # every day at 02:00 UTC
      retries:
        enabled: true
        count: 2
        interval: 5m
    logs:
      parquet_file_size: 64MiB
      flush_interval: 5s
      rate_limit: 200
    stats:
      flush_interval: 10s
      rate_limit: 50
    cfg:
      replica_rate_limit: 10
      namespace_rate_limit: 100
```
