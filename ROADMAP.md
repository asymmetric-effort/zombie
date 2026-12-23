# Zombie Design Specification

Dec 21, 2026 · @Sam Caldwell

Zombie is an open source execution environment for serverless functions. It runs each function as one statically linked Go binary in a locked-down scratch container on libcoffin, the container runtime of Zombie.

License: MIT

## Architecture

*Diagram: UML deployment diagram of the cluster (Zombie architecture · two hosts shown)*

+ «device» · Host 1
  + «component» · zombied · Orchestrates functions · 5 Unix sockets per replica
    + «executionEnvironment» · : function \[0..\*\]
      + «artifact» · Function binary · Go with Zombie SDK
  + «component» · zombie-edge \[1\]
  + «component» · zombie-cfg \[1\]
  + «component» · zombie-cron \[1\]
  + «component» · zombie-hub \[1\]
  + «component» · zombie-logs
  + «component» · zombie-stats
  + «artifact» · Parquet files
+ «device» · Host 2
  + «component» · zombie-edge \[2\]
  + «component» · zombie-cfg \[2\]
  + «component» · zombie-cron \[2\]
  + «component» · zombie-hub \[2\]
  + zombied
  + zombie-logs
  + zombie-stats
+ «component» · Zombie CLI
+ HTTPS, gRPC, TCP or UDP
+ Services on one host communicate over Unix sockets. Hosts communicate over gRPC with mTLS. · Every other service has its own socket to zombie-logs and to zombie-stats (not drawn).
+ «component» · Zombie CLI → «device»: gRPC, SSH for init and join
+ «component» · zombie-edge \[1\] → «component» · zombied: invokes
+ «component» · zombied → «component» · zombie-cfg \[1\]: uses
+ «component» · zombie-cron \[1\] → «component» · zombied: invokes
+ «component» · zombied → «component» · zombie-hub \[1\]: pulls
+ «component» · zombie-edge \[1\] → «component» · zombie-cfg \[1\]: reads, writes
+ «component» · zombie-cron \[1\] → «component» · zombie-cfg \[1\]: reads, writes
+ «component» · zombie-cron \[1\] → «component» · zombie-hub \[1\]: reads
+ «component» · zombie-edge \[1\] → «component» · zombie-hub \[1\]
+ «component» · zombie-stats → «artifact»
+ «component» · zombie-logs → «artifact»: write
+ «component» · zombie-edge \[1\] — «component» · zombie-edge \[2\]: requests (Client)
+ «component» · zombie-cfg \[1\] — «component» · zombie-cfg \[2\]: gossip (Client)
+ «component» · zombie-cron \[1\] — «component» · zombie-cron \[2\]: claims (Client)
+ «component» · zombie-hub \[1\] — «component» · zombie-hub \[2\]: binaries (Client)

## Invariants

Every part of the project must obey these rules:

- **Avoid strings.** Use byte slices. Use a string only where a byte slice is not possible or the string helps performance.
- **No leader.** The cluster is decentralized, with no leader election and no single point of failure.

Byte slices also permit secure deletion: the program overwrites the bytes before it releases them. This is required for the plain text of secrets. For other data, it is desirable but not required.

## Hosts

Every host runs seven services at a minimum: zombied, zombie-edge, zombie-cron, zombie-cfg, zombie-hub, zombie-logs and zombie-stats. systemd starts only zombied, and zombied starts and supervises the containers of all seven services, which include its own.

Each service runs in its own thin, hardened container, which has only one binary. The services are written in Go and reuse as much of the Zombie SDK as possible, so they are consistent with the functions.

*Diagram: UML deployment diagram of one host (UML deployment diagram of one host)*

+ «device» · Linux host
+ «artifact» · systemd
+ «artifact» · zombied launcher, with libcoffin linked in
+ «executionEnvironment» · : container \[1\]
  + «artifact» · zombied runtime
  + «library» · libcoffin
  + «executionEnvironment» · : function container \[0..\*\]
    + «artifact» · Function binary · Static Go binary in /opt/bin, read-only
+ «supervise»
+ «executionEnvironment» · : container · «artifact» zombie-edge \[2\]
+ «executionEnvironment» · : container · «artifact» zombie-cron \[3\]
+ «executionEnvironment» · : container · «artifact» zombie-cfg \[4\]
+ «executionEnvironment» · : container · «artifact» zombie-hub \[5\]
+ «executionEnvironment» · : container · «artifact» zombie-logs \[6\]
+ «executionEnvironment» · : container · «artifact» zombie-stats \[7\]
+ «artifact» · systemd → «artifact» · zombied launcher, with libcoffin linked in: «start»
+ «artifact» · zombied launcher, with libcoffin linked in → «executionEnvironment» · : container \[1\]: «supervise»
+ «artifact» · zombied launcher, with libcoffin linked in → «executionEnvironment» · : container \[2\]
+ «artifact» · zombied launcher, with libcoffin linked in → «executionEnvironment» · : container \[3\]
+ «artifact» · zombied launcher, with libcoffin linked in → «executionEnvironment» · : container \[4\]
+ «artifact» · zombied launcher, with libcoffin linked in → «executionEnvironment» · : container \[5\]
+ «artifact» · zombied launcher, with libcoffin linked in → «executionEnvironment» · : container \[6\]
+ «artifact» · zombied launcher, with libcoffin linked in → «executionEnvironment» · : container \[7\]
+ «artifact» · zombied runtime → «library»: «use»
+ «library» → «executionEnvironment» · : function container \[0..\*\]: «create»

Every service has a health check endpoint. Only zombie-logs and zombie-stats have metrics endpoints. Files that must survive a restart are in directories that are mounted from the host.

zombied, zombie-edge, zombie-cron, zombie-cfg and zombie-hub each have their own Unix socket to zombie-logs and another to zombie-stats, each with a separate rate limit. This keeps the data separated by context, and one service cannot flood zombie-logs or zombie-stats and block another.

Communication within a host is over Unix sockets. Communication between hosts is over gRPC with mTLS authentication.

- Every interface between services is defined in `.proto` files in the repository of the project. These files are the contract between the services.
- A change to an interface follows the compatibility rules in the Versioning section.
- For all gossip, each host exchanges changes with three random hosts once every second.

Only Linux systems are supported, on the arm64 architecture. The MVP does not support amd64.

## Functions

Each function is one statically linked Go binary, built with the Zombie SDK. Its container obeys these rules:

- It is a scratch container that zombied manages directly on libcoffin.
- The binary is the only file in the container, in the read-only directory `/opt/bin`.
- The container is rootless and is locked down as strictly as possible: it has no Linux capabilities, and its seccomp filter allows only the system calls that a Go program needs and blocks all others.

A function is stateless, follows twelve-factor app principles, and can be retried. The exceptions are a run that exceeds its maximum runtime, a raw TCP connection and a raw UDP session. A scheduled invocation is retried only if its schedule enables retries. It can be short-lived or long-running.

A request or a schedule triggers a function. There is no separate event system.

### Entry point

The author writes one entry point function and the code that it calls. The entry point function has no parameters and returns only an error. This is a complete function:

```go
package createorder

import (
	"errors"

	"github.com/asymmetric-effort/zombie/sdk/log"
	"github.com/asymmetric-effort/zombie/sdk/request"
	"github.com/asymmetric-effort/zombie/sdk/response"
)

// CreateOrder is the entry point function that zombie.yaml names.
func CreateOrder() error {
	order, err := request.Read()
	if err != nil {
		return err
	}
	if len(order) == 0 {
		return errors.New("the order is empty")
	}

	log.Informational([]byte("order received"))

	return response.Write([]byte("order accepted"))
}
```

- `request.Read` returns the data of the request as a byte slice.
- `response.Write` sends the reply as a byte slice.
- Both return an error if the replica is shutting down.
- A replica runs only one invocation, so these calls always belong to that invocation.

How the calls behave depends on the protocol:

| Protocol | `request.Read` | `response.Write` |
| --- | --- | --- |
| HTTP and gRPC | Returns the complete body of the request | Sends data. The function can call it many times to stream the response |
| Raw TCP | Returns the next data from the connection, and `io.EOF` when the client closes it | Sends data on the connection |
| Raw UDP | Returns the next packet, and `io.EOF` when the session ends | Sends one packet |

### Request details

zombie-edge is the termination point of every HTTP and gRPC connection. It captures everything about the request and forwards all of it to the function. It never drops or changes a header, for HTTP or for gRPC:

| SDK call | HTTP | gRPC |
| --- | --- | --- |
| `request.Protocol` | Protocol and version, such as HTTP/2 | gRPC |
| `request.Method` | Method, such as GET | Full method name, such as /orders.Orders/Create |
| `request.Path` | Path, which includes the query string | Same as the method name |
| `request.Host` | Host that the client asked for | Authority that the client asked for |
| `request.Header` | All values of one header | All values of one metadata key |
| `request.Headers` | All headers with all of their values | All metadata with all of its values |
| `request.Trailers` | All trailers | Not used, because gRPC clients send no trailers |
| `request.Deadline` | Not used | Deadline that the client set |
| `request.ClientAddress` | IP address and port of the client | IP address and port of the client |
| `request.TLS` | TLS version, cipher suite, server name and client certificate | Same as for HTTP |

The function sets the details of the response, and zombie-edge sends all of them to the client:

| SDK call | HTTP | gRPC |
| --- | --- | --- |
| `response.Status` | Status code. The default is 200 | Status code and message. The default is OK |
| `response.Header` | A header | A metadata key |
| `response.Trailer` | A trailer | A trailing metadata key |

For HTTP, a function must set the status before its first call to `response.Write`. For both protocols, it must set the headers before that call. A later call returns an error.

### Decorator

The SDK never calls the entry point function directly. It wraps the function in a decorator, which handles everything around it:

```go
package runtime

// Decorate wraps an entry point function and returns a function
// that runs it and gives the exit code and the error.
func Decorate(entryPoint func() error) func() (int, error) {
	return func() (int, error) {
		// The outer scope: the author never sees these four.
		ctx, stop := signal.NotifyContext(context.Background(),
			syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		defer stop()
		in := make(chan []byte)
		out := make(chan []byte)
		done := make(chan error, 1)

		// Give the modules of the SDK access to the scope.
		scope.Bind(ctx, in, out, done)

		// Goroutines move data between the sockets and the channels.
		conn := socket.Start(ctx, in, out)

		// Run the entry point function. The first result ends the
		// invocation: its return value, or a panic in any goroutine
		// that zombie.Go started, which includes this one.
		zombie.Go(func() { scope.Finish(entryPoint()) })
		err := <-done

		// Clean up before every exit.
		if err != nil {
			log.Error([]byte(err.Error()))
		}
		conn.SendAndClose(err) // sends the response or the error, but not a panic
		secrets.DestroyAll()
		log.FlushAndWait()
		stats.FlushAndWait()

		if err != nil {
			return 1, err
		}
		return 0, nil
	}
}
```

The decorator does these steps:

1. It creates the context and the channels for the request, the response and the result in its own scope. It does not expose them to the author.
2. It binds them to an internal package of the SDK, so that `request.Read`, `response.Write` and `zombie.Go` can use them. Code outside the SDK cannot import this package.
3. It starts the goroutines that move data between the Unix sockets and the channels.
4. It runs the entry point function in a goroutine and waits for the first result: a return value or a panic. A panic becomes an error.
5. It logs the error and sends the rest of the response or the error that the function returned. It does not send a panic, so zombied handles the panic as a crash and retries the request. It then destroys the secret values, and flushes the logs and stats.
6. It returns the exit code and the error. The exit code is zero for nil, and non-zero for an error.

### Goroutines

Go stops the whole process if a goroutine panics and nothing in that goroutine recovers it. The cleanup of the decorator then does not run. For this reason, a function starts goroutines only with `zombie.Go`, and lint rejects a `go` statement:

```go
package zombie

// Go runs a function in a new goroutine. A panic in it becomes
// an error that ends the invocation.
func Go(f func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				scope.Finish(fmt.Errorf("panic: %v", r))
			}
		}()
		f()
	}()
}
```

- The invocation ends when the entry point function returns, and goroutines that still run stop with it. The function must wait for the goroutines that it needs.
- The SDK cannot recover a panic in a goroutine that a third-party library starts. The process then stops without the cleanup, and zombied handles this as a failure.

`zombie dev build` generates `main`, which decorates the entry point function that zombie.yaml names:

```go
package main

func main() {
	run := runtime.Decorate(createorder.CreateOrder)
	exitCode, _ := run() // the decorator already logged the error
	os.Exit(exitCode)
}
```

## Zombie CLI

The CLI is a Go application that uses the Cobra framework. It builds, tests and runs functions. “Run” means deploy the function so that it responds to its stimulus. The CLI controls all of the services over gRPC with mTLS authentication.

The commands under `zombie dev` are the tools for developers: lint, build, test and the local environment. The other commands operate the cluster.

```text
zombie help [<command>]                            Show help for the CLI or one command

# Cluster
zombie init <ip> [--fingerprint <fingerprint>]     Start a new cluster on a host
zombie join <ip> [--fingerprint <fingerprint>]     Add a host to the cluster
zombie plan [--force]                              Show the changes and write a plan file
zombie apply [<plan file>] [--force] [--function-lock]
                                                   Make the cluster match zombie.yaml
zombie apply logs                                  Show the apply history
zombie lock                                        Refuse all configuration changes
zombie unlock                                      Allow configuration changes again
zombie function lock                               Lock the cluster and stop functions from starting
zombie function unlock                             Unlock the cluster and let functions start again
zombie backup -f <file> --key <GPG key ID>         Write an encrypted backup of the namespaces
zombie restore -f <file>                           Restore a backup to the cluster

# Secrets
zombie secret set <function | service> <name> [--encrypt]
                                                   Set a secret, read from standard input
zombie secret get <function | service> <name>      Show the value of a secret

# Developer tools
zombie dev lint                                    Check zombie.yaml and the function code
zombie dev build                                   Build the binary of each function
zombie dev test                                    Run the unit and end-to-end tests
zombie dev local start                             Start the local environment
zombie dev local stop                              Stop the local environment, keep its state
zombie dev local reset                             Return it to factory defaults
zombie dev local logs [-f]                         Show the logs, -f to follow them
```

### Lint and build

`zombie dev lint` checks zombie.yaml and the Go code of the functions, without a connection to the cluster. For the Go code, it runs the standard Go checks and its own checks for the rules of Zombie:

- zombie.yaml is valid YAML, formatted to the YAML specification
- The syntax and semantics of zombie.yaml agree with its schema
- The hosts subsection has at least one host, and at least one host is available
- The maximum runtime of each function, if set, is less than the global maximum runtime
- The logical name of each function is a single identifier in camel case, without spaces, such as sendReceipt
- No function has the name of a service, such as zombied, as its logical name
- The source of each function exists, and its entry point function has no parameters and returns only an error
- The source of each function has no go statement. It starts goroutines only with zombie.Go
- The source of each function passes `go vet`
- No two functions have the same FQDN for the same protocol
- No raw TCP or raw UDP port conflicts with the port of another function or of a service, such as port 443 of zombie-edge. The address 0.0.0.0 conflicts with every address on the same port
- An https or grpc rule binds to an IP address only if the TLS method is manual, because the other methods get certificates only for an FQDN

`zombie dev build` builds the binary of each function. It makes the file name from the logical name, in lowercase with hyphens. For example, resizeImage becomes `resize-image`.

### Test

`zombie dev test` runs the tests of the functions on the developer’s machine:

1. It runs the Go unit tests of each function.
2. It sets up a local environment that emulates the production cluster. The environment is a cluster of one host that runs the same seven services in the same containers.
3. It builds the functions, deploys them to the local environment from zombie.yaml, and runs the end-to-end tests against them. It ignores the hosts subsection, so a test never affects the production cluster.
4. It removes the local environment and reports the results. If a test fails, the command returns a non-zero exit code.

### Local environment

`zombie dev local` controls a local environment of the same type that `zombie dev test` uses, but this one keeps running until the developer stops it:

- `zombie dev local start` starts the environment, then builds the functions and deploys them to it.
- `zombie dev local stop` stops the environment and keeps its state.
- `zombie dev local reset` returns the environment to its factory defaults, which deletes its functions, configuration, secrets, logs and stats.
- `zombie dev local logs` shows the logs of the functions and services. The `-f` option follows the logs and streams new records as they arrive.

### Plan and apply

`zombie plan` runs lint first and stops if lint fails. It then compares zombie.yaml with the cluster, shows what will change, and writes a plan file. It does not change the cluster. The plan file is YAML and contains the planned changes, the hash of zombie.yaml and the hash of the cluster’s current version.

`zombie apply` makes the cluster match zombie.yaml. It can use a plan file, and then does not plan again. `zombie apply logs` returns the apply history from zombie-cfg.

#### Checks before any change

Apply verifies CIS Level 1 hardening on all available hosts and repairs any drift before making changes.

Apply stops before it makes any change in these cases:

- **Conflict.** If the cluster changed after the plan, the hashes do not match. Apply changes nothing and reports the conflict.
- **Dead host.** If zombie.yaml lists a host that has a tombstone, apply reports the dead host. The operator must repair the host and return it to the cluster, or remove it from zombie.yaml, before an apply can continue.
- **Missing secret.** If a function in zombie.yaml lists a secret that is not set, apply reports the name of the secret. The exception is an apply that leaves the function lock in place: no function can start, and a restore can supply the secrets later. That apply shows a warning that names the secrets and continues.
- **Removal.** Apply removes a function or a host that is in the cluster but not in zombie.yaml only if the operator uses `--force`. The removal of a function also deletes its namespace, its secrets and its binaries.

An operator can set a secret before the function is deployed. The function identifier is then generated when the secret is set, and the deployment uses it.

#### Order of changes

1. If zombie.yaml lists a new host, which is not in the cluster and has no tombstone, apply joins the host first. It does the same steps and tests as `zombie join`.
2. After a join, apply makes no other change until the cluster is healthy: every service on every available host passes its health check, and the quorum lock is clear. Apply waits for the lock and then continues. If a health check fails during the wait, the apply fails.
3. Apply makes all other changes.

If any step of an apply fails, which includes a join, apply rolls back all of its changes, stops and reports the failure. The Upgrades section defines the exception for an upgrade.

### Secret commands

- `zombie secret set <function> <name>` sets a secret of a function. The CLI reads the value from standard input, so the value does not appear in the shell history. The `--encrypt` option enables encryption for the secret.
- `zombie secret get <function> <name>` returns the value of a secret. Both commands also accept the name of a service, such as zombie-edge, in place of a function.

The name of a secret is a single identifier in camel case, without spaces, such as dbPassword. The code of the function uses this name with the SDK’s secrets module. The value of a secret is never in zombie.yaml.

### Host removal

Removing a host is destructive, so apply requires `--force` as confirmation. Apply drains the host and then shuts down its services in this order:

1. **zombie-edge** goes into a draining state. It marks all of its endpoints as closed and accepts no new ingress, so new work shifts to the zombie-edge on other hosts. It continues to handle egress and the requests that are already in progress.
2. **zombie-cron** makes no new claims, so the host takes no more scheduled invocations. It continues to renew the claims of its running invocations and records their results.
3. **zombied** accepts no new requests and lets the running functions finish. It still retries a function that crashes. When the drain timeout in zombie.yaml expires, zombied stops the functions that are still running, and the normal rules for failures and retries apply to them.
4. When no functions are running, **the zombied runtime** shuts down, and then **zombie-cron** shuts down.
5. **zombie-hub** shuts down. It stays up until this point because a retry can need a binary.
6. **zombie-edge** shuts down.
7. **zombie-cfg** shuts down.
8. **zombie-logs** and **zombie-stats** flush their queues to Parquet files and shut down.

When all of the services are down, the zombied launcher stops. Apply then deletes all of the state of zombie-cfg on the host, which includes the keys for secrets, and removes the host from the configuration of the cluster. A drained host does not start its services again, so it cannot rejoin by itself. The cluster refuses every connection from a host that is not in its configuration, also if the certificate of that host is still valid.

### Host availability

To take a host offline without removing it, the operator sets `available` to `false` for the host in zombie.yaml. Apply then does these steps:

1. It drains the host and shuts down its services in the same order as in a host removal.
2. Before zombie-cfg shuts down, it makes sure that the other hosts have all of its changes.
3. zombie-cfg then deletes all of its state on the host, which includes the keys for secrets.

While the host is unavailable:

- It stays in the configuration.
- It never gets a tombstone, no matter how long it is offline.
- It does not count toward any quorum.
- Health checks and upgrades skip it.

When `available` is `true` again:

1. If the Zombie version changed in the meantime, apply installs the current version first.
2. Apply starts the services.
3. The host takes all of its state from the cluster. The cluster is the source of truth and the host has no state of its own, so there is nothing to merge and no conflict.

### Upgrades

If the Zombie version in zombie.yaml is newer than the version that the cluster runs, apply upgrades Zombie itself with a progressive blue-green rollout. Blue is the set of services that is in use, and green is the set with the new version. Both run on the same hosts during the rollout.

1. Apply starts the green services on every host, in parallel with the blue services and with no load. The green zombied has its own systemd unit, so each version starts and stops by itself.
2. The green zombie-cfg services form their own cluster, separate from the blue one, with their own directory on each host. Apply runs tests to make sure that this cluster works.
3. The CLI tells the blue zombie-cfg to copy its state to the green zombie-cfg. The green zombie-hub gets the binaries of the functions from the blue one in the same way. This copy occurs only on the host that the CLI is connected to, and it is the only connection between the two clusters.
4. The green cluster replicates the state to all of its hosts. Apply runs tests to make sure that every host has it.
5. The two clusters then run in parallel. The blue zombie-cfg continues to send its new changes to the green one over the same connection until all hosts use green, so green does not miss a change.
6. Only the blue zombie-cron runs schedules during this time. The green zombie-cron does not run schedules until the blue one has disabled its schedules on all hosts, so a scheduled invocation never runs twice. An invocation that was due in between runs late, but it is not lost.
7. Apply makes sure that all of the green services are healthy, and runs test functions through them. Until a host moves to green, its green services run only these test functions. They do not run the functions of the main cluster.
8. Apply moves the load from blue to green gradually, one host at a time. Each host has its own IP address, which operates as a virtual IP address between the blue and the green zombie-edge on that host. The cutover hands this address over from the blue zombie-edge to the green one. The blue services on that host drain, but they stay up until all hosts use green.
9. Apply continues to the next host only when the green services on the current host are healthy under load. When all hosts use green, the blue services shut down in the same order as in a host removal.

If a step fails before the first host moves to green, apply stops the green services, and blue continues without a change. After a host moves to green, there is no fallback to blue: green passed its tests before the move, and it never sends changes back, so it cannot put bad data into blue. If a host is then not healthy under load, apply stops and reports the failure, and the operator corrects it with a new version. An upgrade to a new MAJOR version requires the function lock, so no function runs during the upgrade. Plan and apply refuse it if the lock is not in place.

If the Zombie version in zombie.yaml is older, plan and apply refuse the downgrade unless the operator uses `--force`. A forced downgrade uses the same rollout.

### Backup and restore

The operator must have GPG installed and must provide their GPG key. The CLI sends only the public key to the server, which encrypts the backup with it. The private key stays with the operator, and only it can decrypt the backup. zombie-cfg does the GPG encryption and decryption with a Go library, because its container has only one binary.

#### Backup

`zombie backup -f <file> --key <GPG key ID>` writes a backup of the namespaces in zombie-cfg to a file:

1. The CLI runs `zombie lock`. This does not stop functions. Functions can still write to their namespaces during a backup, so the backup uses one locked version of each namespace, and later writes are not in it.
2. zombie-cfg decrypts the secrets that have encryption enabled, in memory, because the keys of the old cluster are not available after a rebuild.
3. The server compresses the data with gzip and then encrypts it with the operator’s public key.
4. The CLI downloads only the encrypted result and stores it in the file, so the data never leaves the server as plain text.
5. The CLI runs `zombie unlock`, also if the backup fails.

The backup includes the secrets that have encryption enabled. It leaves out the plain text secrets, and the CLI shows a warning that names them. After a rebuild, the operator must set them again.

#### Restore

`zombie restore -f <file>` restores a backup to a cluster. GPG encrypts each backup with a random session key, and encrypts that session key with the operator’s public key.

1. The CLI runs `zombie function lock` and waits until the running replicas drain.
2. The CLI uses GPG and the private key to recover only the session key.
3. The CLI sends the session key with the encrypted backup to one host over gRPC with mTLS.
4. The server decrypts the backup.
5. zombie-cfg matches each namespace by the logical name of its function or the name of its service, and encrypts the secrets again with the keys of the new cluster.
6. The CLI runs `zombie function unlock`. If the restore fails, the function lock stays in place, so functions do not run on partly restored data.

**The plain text of a backup must never exist on the operator’s machine, on disk or in memory.** These rules apply:

- The CLI gives GPG only the encrypted session key from the start of the file, with a dummy message in place of the backup data. The normal GPG option that shows a session key also decrypts the full message, so the CLI must not run it on the backup file.
- The operator’s private key never leaves the operator’s machine. The session key opens only that one backup.
- The CLI and the server pass the session key through a file descriptor or in memory, never as a command-line argument, and never write it to disk.
- The CLI discards the output of GPG after use, because it can contain the session key.
- The server decrypts the backup only in memory.
- The CLI and the server overwrite the session key with zeros after use, and the server does the same with the plain text.

If the operator had already locked the cluster, that lock stays in place after a backup or a restore.

#### Rebuild a cluster

1. `zombie apply --function-lock`
2. `zombie restore -f <file>`
3. `zombie function unlock`

### Init and join

`zombie init <IP address>` starts a new cluster. It hardens the host to CIS Level 1, installs and configures a time synchronization service (chronyd on RHEL/Rocky, ntpd on Debian/Ubuntu, chosen automatically for the detected OS), creates the signing key, sets up the host as a cluster of one, and has the host create the cluster key for encrypted secrets. It skips the quorum lock and the host lock, because there is nothing to conflict with.

`zombie join <IP address>` adds a host to the cluster. The CLI:

1. Hardens the host to CIS Level 1 and installs and configures time synchronization the same way as `zombie init`.
2. Uploads the files that the host needs, which include its mTLS certificate.
3. Configures the host and starts zombied under systemd, as a non-root user whose only privileges are to listen on ports below 1024 and to manage its delegated cgroup subtree. If the host does not support cgroup v2 or user namespaces, the CLI stops. zombied then starts the containers of the services.
4. Gives the host the address of an existing host. The new host gets the configuration by gossip and starts its host lock.
5. Runs automated, non-destructive tests: all seven services pass their health checks, the new host and the existing hosts can connect to each other with mTLS, and the new host has the cluster’s configuration version.

If all tests pass, the CLI prints: `Your host has been bitten by a zombie.` If a test fails, the CLI reports which one.

Both commands connect over SSH with key-based authentication, as a non-root user with sudo. The CLI refuses to connect as root. Before it configures a host, the CLI verifies the host’s SSH fingerprint in one of two ways:

- **Interactive.** If no expected fingerprint is given, the CLI shows the fingerprint the first time that it connects to the host, and stops until the operator confirms it. It does not ask again unless the fingerprint changes.
- **Automated.** The operator gives the expected fingerprint in the hosts subsection of zombie.yaml or on the command line. If it does not match, the CLI stops.

In the MVP, the CLI holds the signing key for the mTLS certificates. The key is never stored on the cluster. The certificates are valid for 3,650 days, so the MVP has no renewal.

## zombie.yaml

All declarative configuration is in zombie.yaml. A project has only one, in the root of its monorepo. The CLI publishes from it:

- Runtime configuration, including schedules, endpoints, ingress rules and egress rules, to zombie-cfg, from which the other services read it
- Functions to zombie-hub, from which zombied pulls them

The first line of zombie.yaml is `version`, which gives the version of the schema that the file uses. Lint checks the file against that version of the schema, and fails if the line is missing or the version is unknown. A key is required unless this section gives a default for it or marks it as optional. A function that has a schedule does not use the retry keys for requests, and the count and interval of the schedule retries are required only if those retries are enabled.

### Function keys

Each function has its own section under `functions`, which defines:

| Key | Content | Rules |
| --- | --- | --- |
| `name` | Logical name | Single identifier in camel case, without spaces |
| `description` | Description |  |
| `source` | Source path |  |
| `entry_point` | Entry point function name |  |
| `max_runtime` | Maximum runtime in seconds | Optional. Must be less than the global maximum runtime, `services.zombied.max_runtime` |
| `resources.memory`, `resources.cpu` | Memory and CPU limits for each replica |  |
| `resources.max_replicas` | Maximum number of replicas on each host |  |
| `ingress` | Ingress rules | Required. Rules or `disabled` |
| `egress` | Egress rules | Required. Rules or `disabled` |
| `schedule` | Schedule | Optional. Requires `ingress: disabled` |
| `secrets` | Names of the secrets that the function needs | Optional. Never their values |
| `retries.count` | Number of retries for requests | Default one |
| `retries.delay` | Delay between retries |  |
| `retries.time_limit` | Total time limit |  |
| `logs.parquet_file_size` | Parquet log file size |  |
| `logs.flush_interval`, `stats.flush_interval` | Log flush interval and stats flush interval |  |
| `logs.rate_limit`, `stats.rate_limit` | Log rate limit and stats rate limit |  |
| `cfg.replica_rate_limit` | cfg rate limit for each replica |  |
| `cfg.namespace_rate_limit` | cfg rate limit for the namespace |  |

### Platform keys

The `platform` section defines:

| Key | Content | Rules |
| --- | --- | --- |
| `zombie_version` | The version of the Zombie services that the cluster runs |  |
| `hosts[].ip` | IP address of the zombie host, which zombie-edge uses as its virtual IP address |  |
| `hosts[].ssh_user` | SSH user | A non-root user with sudo |
| `hosts[].ssh_fingerprint` | Expected SSH fingerprint | Optional |
| `hosts[].available` | Whether the host is available | Optional, default `true` |
| `hosts[].resources` | Limits for the host: `memory`, `cpu` and `max_replicas` | Optional |
| `tombstone_ttl` | Tombstone TTL | Default 48 hours |
| `services` | A subsection for each service | See the next table |

The `platform.services` subsections define:

| Service | Key | Content | Default |
| --- | --- | --- | --- |
| `zombied`, `zombie-edge`, `zombie-cron`, `zombie-cfg`, `zombie-hub` | `logs.rate_limit`, `stats.rate_limit` | Log rate limit and stats rate limit |  |
| `zombied`, `zombie-edge`, `zombie-cron`, `zombie-cfg`, `zombie-hub` | `logs.flush_interval`, `stats.flush_interval` | Log flush interval and stats flush interval |  |
| `zombied`, `zombie-edge`, `zombie-cron`, `zombie-cfg`, `zombie-hub` | `logs.parquet_file_size` | Parquet log file size |  |
| `zombied` | `drain_timeout` | Drain timeout |  |
| `zombied` | `max_runtime` | Global maximum runtime in seconds: the default and the upper limit for all functions |  |
| `zombie-edge` | `fast_map_ttl` | TTL of the fast map table rows |  |
| `zombie-edge` | `tls` | TLS certificate method and its settings |  |
| `zombie-cron` | `claim_ttl` | Claim TTL |  |
| `zombie-cron` | `claim_delay` | Claim delay |  |
| `zombie-cfg` | `quorum_lock` | Quorum lock time | 5 minutes |
| `zombie-cfg` | `host_lock` | Host lock time | 10 minutes |
| `zombie-hub` | `older_binary_versions` | Number of older binary versions to keep | One |
| `zombie-logs`, `zombie-stats` | `metrics_port` | Metrics port |  |
| `zombie-logs`, `zombie-stats` | `retention` | Retention time of the Parquet files |  |

### Ingress rules

Every function must have an ingress section and an egress section. A function without both violates the schema, and lint fails. An ingress rule for external clients defines:

| Key in `ingress.external[]` | Content |
| --- | --- |
| `protocol` | Protocol that is accepted: `https`, `grpc`, `tcp` (raw TCP) or `udp` (raw UDP). Each protocol has its own rule. HTTP without TLS is not supported |
| `bind` | For `https` and `grpc`: the fully qualified domain name (FQDN) or the IP address that the function answers on, such as orders.example.com. For `tcp` and `udp`: the IP address |
| `port` | Network port, for `tcp` and `udp` only. The port for `https` and `grpc` is always 443 |
| `rate_limit` | Rate limit that zombie-edge enforces |
| `idle_timeout` | Idle timeout, for raw UDP only |

On each host, only zombie-edge listens on port 443. Many functions share this port as virtual hosts: zombie-edge maps each request to a function by the FQDN in its Host header, or in the `:authority` header for HTTP/2 and gRPC. If no rule has that FQDN, zombie-edge uses the rule for the IP address that received the request. If there is no such rule, zombie-edge refuses the request. Two functions cannot have the same protocol and the same `bind` value, or, for raw TCP and raw UDP, the same protocol, `bind` value and port. Lint fails if they do. A client that exceeds the rate limit gets status 429 for HTTP or RESOURCE\_EXHAUSTED for gRPC. A request that is larger than the memory limit of the function is refused with status 413 or RESOURCE\_EXHAUSTED.

The protocol sets how zombie-edge handles the traffic:

- **HTTPS and gRPC.** zombie-edge terminates TLS. It must read each request to route it, convert it and apply the rate limits.
- **Raw TCP and raw UDP.** zombie-edge accepts the traffic on the port and passes the bytes through to the inbound socket of the replica, without reading or converting them. It does not terminate TLS, so a function that needs end-to-end TLS uses raw TCP and has its own certificate.
- **Raw TCP connections.** One TCP connection is handled like one HTTP or gRPC request: it starts one replica, which serves that connection until it closes.
- **Raw UDP sessions.** UDP has no connections, so zombie-edge treats all packets from the same client address and port as one session. One UDP session starts one replica, and the session ends when no packet arrives for the idle timeout.

An ingress rule for another function names the function that can call, by its logical name, in `ingress.endpoints`.

Ingress can also be set to `disabled`, which blocks all ingress to the function. This is for a function that only does egress, such as a scheduled function.

### Egress rules

Egress rules define everything that a function can call. An egress rule for another function names that function by its logical name, in `egress.endpoints`. For example, foo can call bar only if the egress rules of foo name bar and the ingress rules of bar name foo. zombie-edge refuses all other calls between functions.

An egress rule for the outside world defines:

| Key in `egress.external[]` | Content |
| --- | --- |
| `destination` | Destination that the function can reach, such as a database or a third-party API |
| `port` | Network port that is allowed |
| `protocol` | Protocol that is allowed: `grpc`, `http`, `https`, `tcp` (raw TCP) or `udp` (raw UDP) |

With raw TCP or raw UDP, zombie-edge passes the traffic through without converting it. A function can thus call out with any Go library, such as the Go HTTP library or a database driver, without changes to the library and without another proxy.

zombied checks http, https and grpc as TCP. All other egress is blocked. Egress can also be set to `disabled`, which blocks all egress from the function. This is for a function that only does ingress.

### Schedule

A function can have a schedule, which defines when the cluster invokes the function without a request. The schedule uses the same syntax as Linux cron. The zombie-cron section defines how it works. A function that has a schedule must have ingress set to disabled. If it does not, it violates the schema, and lint fails.

All schedules are in UTC, so daylight saving time never skips or repeats an invocation. The clocks of all hosts are synchronized with NTP. `zombie init` and `zombie join` fail if the clock of the host is not synchronized.

The schedule also defines the retries for its invocations. These settings replace the retry parameters of the function. The keys are:

| Key | Content | Default |
| --- | --- | --- |
| `schedule.cron` | The schedule, in Linux cron syntax |  |
| `schedule.retries.enabled` | Whether retries are enabled | `false` |
| `schedule.retries.count` | Number of retries |  |
| `schedule.retries.interval` | Interval between retries |  |

### Example

This example defines three functions: one that external clients call, one that only another function calls, and one that runs on a schedule. The values are examples, except where a comment marks a default.

```yaml
version: 1                          # schema version of zombie.yaml, always the first line

platform:
  zombie_version: 1.0.0             # change this to upgrade Zombie
  hosts:
    - ip: 192.0.2.11
      ssh_user: zombie              # non-root, with sudo
      ssh_fingerprint: "SHA256:<fingerprint of host 1>"  # optional
      resources:                    # optional, for all functions on the host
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
      available: false              # default is true
  services:
    zombied:
      drain_timeout: 10m            # then stop the functions still running
      max_runtime: 3600             # seconds, global default and upper limit
      logs:
        parquet_file_size: 64MiB
        flush_interval: 5s
        rate_limit: 5000            # records per second
      stats:
        flush_interval: 10s
        rate_limit: 2000
    zombie-edge:
      fast_map_ttl: 20s
      tls:
        method: cloudflare          # manual, letsencrypt or cloudflare
        api_token: cloudflareApiToken    # name of the secret, never its value
        # For method: manual, use these instead:
        # cert_file: ./tls/server.crt
        # key_file: ./tls/server.key
        # ca_file: ./tls/ca.crt
      logs:
        parquet_file_size: 64MiB
        flush_interval: 5s
        rate_limit: 5000
      stats:
        flush_interval: 10s
        rate_limit: 2000
    zombie-cron:
      claim_ttl: 30s                # a claim expires if it is not renewed
      claim_delay: 5s               # wait before the next host asks
      logs:
        parquet_file_size: 64MiB
        flush_interval: 5s
        rate_limit: 1000
      stats:
        flush_interval: 10s
        rate_limit: 500
    zombie-cfg:
      quorum_lock: 5m               # default
      host_lock: 10m                # default
      logs:
        parquet_file_size: 64MiB
        flush_interval: 5s
        rate_limit: 1000
      stats:
        flush_interval: 10s
        rate_limit: 500
    zombie-hub:
      older_binary_versions: 1      # default
      logs:
        parquet_file_size: 64MiB
        flush_interval: 5s
        rate_limit: 1000
      stats:
        flush_interval: 10s
        rate_limit: 500
    zombie-logs:
      metrics_port: 9101
      retention: 720h               # 30 days
    zombie-stats:
      metrics_port: 9102
      retention: 720h
  tombstone_ttl: 48h                # default

functions:
  # Called by external clients. Calls sendReceipt.
  - name: createOrder
    description: Accepts an order and requests a receipt.
    source: ./functions/create-order
    entry_point: CreateOrder
    max_runtime: 10                 # seconds, less than the global value
    resources:
      memory: 128MiB                # for each replica
      cpu: 0.5                      # cores, for each replica
      max_replicas: 50              # on each host
    ingress:
      external:
        - protocol: https           # https, grpc, tcp or udp
          bind: orders.example.com  # FQDN or IP address, port is always 443
          rate_limit: 100           # requests per second
        - protocol: grpc
          bind: orders.example.com
          rate_limit: 100
    egress:
      endpoints:                    # other functions, by logical name
        - sendReceipt
    retries:
      count: 1                      # default
      delay: 2s
      time_limit: 30s
    logs:
      parquet_file_size: 64MiB
      flush_interval: 5s
      rate_limit: 500               # records per second
    stats:
      flush_interval: 10s
      rate_limit: 100
    cfg:
      replica_rate_limit: 50        # calls per second
      namespace_rate_limit: 500

  # Called only by createOrder. Calls a third-party API.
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
    secrets:                        # names only, never values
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

  # Started by zombie-cron. Reads a database.
  - name: nightlyReport
    description: Builds the daily sales report.
    source: ./functions/nightly-report
    entry_point: NightlyReport
    max_runtime: 1800
    resources:
      memory: 512MiB
      cpu: 1
      max_replicas: 1
    ingress: disabled               # required for a scheduled function
    egress:
      external:
        - destination: db.example.com
          protocol: tcp
          port: 5432
    secrets:
      - dbPassword
    schedule:
      cron: "0 2 * * *"             # every day at 02:00
      retries:                      # replaces the retry parameters
        enabled: true               # default is false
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

## zombied

zombied is one binary, written in Go. It calls the libcoffin library, which is statically linked into it, through cgo. The containers of all seven services are embedded in this binary. It has two parts:

- **Launcher.** The part that runs on the host, outside a container. It uses libcoffin to start and supervise the containers of the seven services. It does nothing else, because it is the only part that is not in a container.
- **Runtime.** The part that runs inside the zombied container. It does all of the other work of zombied.

The launcher has the commands `zombied start`, `zombied stop` and `zombied restart`, which systemd uses. They use the Cobra framework.

`zombied start` does these steps:

1. The launcher starts the embedded containers of the other six services through libcoffin.
2. The launcher starts the zombied container through libcoffin. This container has everything that is necessary to run functions, which includes libcoffin.
3. When a function is invoked, the runtime in the zombied container creates the function container with its own libcoffin. It does not ask the launcher.

*Diagram: One zombied binary starts the whole host, and functions nest inside zombied (UML deployment diagram: what zombied start creates)*

+ systemd
+ «artifact» · zombied binary
  + Launcher · calls libcoffin
  + Embedded containers · zombied, zombie-edge, zombie-cron, zombie-cfg, · zombie-hub, zombie-logs, zombie-stats
+ zombie-edge container
+ zombie-cron container
+ zombie-cfg container
+ zombie-hub container
+ zombie-logs container
+ zombie-stats container
+ zombied container · 3. For each invocation, the · runtime creates a nested · function container
  + Runtime · calls its own libcoffin
  + function container \[1\]
  + function container \[2\]
  + function container \[3\]
+ 1\. libcoffin runs six services
+ systemd → Launcher: zombied start
+ Launcher → zombie-edge container
+ Launcher → zombie-cron container
+ Launcher → zombie-cfg container
+ Launcher → zombie-hub container
+ Launcher → zombie-logs container
+ Launcher → zombied container: 2. libcoffin runs the zombied container
+ Runtime → function container \[1\], function container \[2\], function container \[3\]

zombied orchestrates the function containers, which are nested inside its own container, so zombied is a self-contained unit. If zombied restarts, it runs the interrupted HTTP and gRPC requests again on the same host, in new function containers. zombie-edge sends it these requests again, because zombied does not store them. zombie-cron handles interrupted scheduled invocations as failures.

To run a function, zombied pulls the binary from its local zombie-hub. zombied already has everything else that libcoffin needs: the OCI bundle, which is the config.json file and the root file system.

### Resource limits

zombied runs each replica in its own cgroup (cgroup v2), and libcoffin sets the memory limit and CPU limit of the function on it. systemd delegates a cgroup subtree to zombied, so zombied can manage these cgroups without root.

- **Memory.** The kernel stops a replica that exceeds its limit. This is a failure, and the normal rules for failures and retries apply.
- **CPU.** The kernel slows a replica down at its limit and does not stop it.
- **Replicas.** zombied refuses a new replica if the host already runs the maximum number for the function. zombie-edge then selects another host. For a scheduled invocation, zombie-cron asks its local zombied again until it accepts.
- **Runtime.** zombied kills a replica (SIGKILL) that runs for longer than the maximum runtime, which is given in seconds. The rules are below.

When a replica exceeds the maximum runtime:

- This is a failure that is never retried, for requests and for scheduled invocations.
- zombied tells zombie-edge, which terminates all ingress and egress connections of the replica. This is the same for every protocol, and zombie-edge sends no error response.
- If a client connection carries other requests too, as with gRPC, zombie-edge terminates only the stream of this request.
- The limit also covers raw TCP connections and raw UDP sessions.

Hosts can have different sizes, so each host can also have its own limits for memory, CPU and replicas. These limits cover all functions on the host together. zombied sets the memory and CPU limits on the parent cgroup of the replicas. It refuses a new replica if the limits of all replicas together would exceed a limit of the host, and zombie-edge then selects another host.

zombied passes function logs to zombie-logs and function stats to zombie-stats. It applies a rate limit to the logs and stats of each function.

*Diagram: zombied runs each invocation in a new replica (UML sequence diagram of zombied)*

+ zombie-edge · or zombie-cron
+ zombied
+ zombie-hub
+ Replica
+ zombie-logs · zombie-stats
+ opt · \[the container stops during a request\] · start a new replica, send the request again
+ zombie-edge → zombied: request or schedule
+ zombied → zombie-hub: pull the binary
+ zombie-hub → zombied: binary
+ zombied → Replica: start a new container with libcoffin
+ zombied → Replica: request frames, inbound socket
+ Replica → zombied: logs and stats, their own sockets
+ zombied → zombie-logs: logs and stats, with a rate limit
+ Replica → zombied: response frames, outbound socket
+ Replica → zombied: exit code
+ zombied → Replica
+ zombied → zombie-edge: response or error

## zombie-edge

zombie-edge provides:

- Edge network termination: client connections from outside the platform end here
- Load balancing
- Proxying: it converts inbound and outbound requests between the external protocols and the internal format of the cluster
- An endpoint for each function, addressed by its function identifier

### Host selection

For each request, zombie-edge uses its own internal logic to select the zombied that invokes the function as a new replica:

- The fast map table in zombie-cfg gives it the replicas that run on each host.
- It selects only from hosts that zombie-hub reports have the function’s binary.
- A function can run on any host, with one or more replicas on each.
- If the host is already unavailable when zombie-edge sends the request, zombie-edge sends it to another host.

The Retries section defines what happens if a failure occurs during a request.

*Diagram: zombie-edge keeps the client connected and routes the request (UML sequence diagram of zombie-edge)*

+ Client
+ zombie-edge · host 1
+ cfg and hub · host 1
+ zombie-edge · host 2
+ zombied · host 2
+ opt · \[zombied stops during the request\] · keeps the client connected, waits for the retry delay · zombied restarted: same host again · zombied still down: request to another host
+ Client → zombie-edge · host 1: request
+ zombie-edge · host 1 → cfg and hub: which hosts can run it?
+ cfg and hub → zombie-edge · host 1: hosts with the binary
+ zombie-edge · host 1 → zombie-edge · host 1: selects a host
+ zombie-edge · host 1 → zombie-edge · host 2: request in the internal format, gRPC
+ zombie-edge · host 2 → zombied: request
+ zombied → zombie-edge · host 2: response
+ zombie-edge · host 2 → zombie-edge · host 1: response
+ zombie-edge · host 1 → Client: response
+ zombie-edge · host 1 → zombie-edge · host 1
+ zombie-edge · host 1 → zombie-edge · host 2
+ zombie-edge · host 1 → opt
+ zombie-edge · host 1 → Client: response or error

### TLS certificates

The zombie-edge subsection of zombie.yaml selects how zombie-edge gets the certificate that it uses to terminate TLS:

- **manual.** The operator uses their own PKI and gives the path and file name of the certificate, the key and the CA certificate. The files are on the machine that runs the CLI, and apply sends them to only one host. To renew the certificate, the operator replaces the files and runs apply again.
- **letsencrypt.** zombie-edge gets the certificate from Let’s Encrypt with the HTTP-01 challenge. The zombie-edge on every host answers this challenge on port 80, which serves nothing else.
- **cloudflare.** zombie-edge gets the certificate from Let’s Encrypt with the DNS-01 challenge, through the Cloudflare API. The operator gives the name of the secret that holds the Cloudflare API token, which zombie-edge needs to write the DNS record of the challenge.

| Key in `services.zombie-edge.tls` | Used by | Content |
| --- | --- | --- |
| `method` | All | `manual`, `letsencrypt` or `cloudflare` |
| `cert_file`, `key_file`, `ca_file` | `manual` | Path and file name of the certificate, the key and the CA certificate |
| `api_token` | `cloudflare` | The name of the secret that holds the Cloudflare API token |

With LetsEncrypt and Cloudflare, zombie-edge gets the domains of the certificates from the `bind` keys of the functions, and renews the certificate automatically, 30 days before it expires. Only one host requests or renews it, selected by a claim as in zombie-cron. With all three methods, zombie-cfg replicates the certificate and its key to all hosts by gossip, as encrypted secrets in the namespace of zombie-edge, which also holds the API token.

*Diagram: How each certificate is created, stored, used and renewed (UML activity diagram: the life of every certificate)*

+ zombie-edge certificate, for clients · Host certificate
+ manual · letsencrypt · cloudflare · mTLS between hosts
+ Create
+ Store
  + zombie-cfg stores the certificate and key as encrypted secrets · and replicates them to all hosts by gossip
  + The CLI uploads it to · that host over SSH
+ Use
  + zombie-edge on every host uses it to terminate TLS for HTTP and gRPC
  + gRPC with mTLS · to other hosts
+ The operator creates · the certificate with · their own PKI
+ apply sends the files · from the CLI machine · to one host
+ A claim selects · one host to request · the certificate \[1\]
+ Let’s Encrypt checks · the domain, HTTP-01, · and issues it
+ A claim selects · one host to request · the certificate \[2\]
+ Let’s Encrypt checks · Cloudflare DNS, DNS-01, · and issues it
+ zombie init creates the · signing key, which · stays with the CLI
+ At init and join, the CLI · signs a certificate · valid for 3,650 days
+ The operator replaces · the files and runs · apply again
+ Automatic: the same steps run again 30 days · before it expires. If they fail, the log has · “certificate renewal failed” and the domain
+ No renewal · in the MVP
+ The operator creates → apply sends the files
+ A claim selects · one host to request \[1\] → Let’s Encrypt checks · the domain, HTTP-01,
+ A claim selects · one host to request \[2\] → Let’s Encrypt checks · Cloudflare DNS, DNS-01,
+ zombie init creates the → At init and join, the CLI
+ apply sends the files → zombie-cfg stores the certificate and key as encrypted secrets
+ Let’s Encrypt checks · the domain, HTTP-01, → zombie-cfg stores the certificate and key as encrypted secrets
+ Let’s Encrypt checks · Cloudflare DNS, DNS-01, → zombie-cfg stores the certificate and key as encrypted secrets
+ At init and join, the CLI → The CLI uploads it to
+ zombie-cfg stores the certificate and key as encrypted secrets → zombie-edge on every host uses it to terminate TLS for HTTP and gRPC
+ The CLI uploads it to → gRPC with mTLS
+ zombie-edge on every host uses it to terminate TLS for HTTP and gRPC → The operator replaces
+ zombie-edge on every host uses it to terminate TLS for HTTP and gRPC → Automatic: the same steps run again 30 days
+ gRPC with mTLS → No renewal
+ The operator replaces → apply sends the files: Renew
+ Automatic: the same steps run again 30 days → A claim selects · one host to request \[1\], A claim selects · one host to request \[2\]

### Function families

When a function is deployed to the cluster, it gets a function identifier, which is a UUID. If a secret is set for the function before that, it gets the identifier then. The identifier creates an endpoint for the function in zombie-edge. Each function has only one identifier, which all of its replicas share. For example, foo has one identifier and bar has another, no matter how many replicas of each are running.

When one function calls another, the caller passes a single structured object, which is a protobuf message, to the function that it calls. The caller always gets back a protobuf message and an error.

The two functions have a clearly defined contract. A function does not call just any function. It calls only a function that it was designed to call.

The contract is a `.proto` file next to the source of the called function. It defines the message that the function accepts and the message that it returns. `zombie dev build` generates a typed call from this file, which the caller uses, and a typed read and a typed write, which the called function uses. A wrong message on either side thus does not compile.

An error between functions travels as a protobuf status message with a code, a message and details, as in gRPC. The SDK gives the caller a normal Go error that wraps this status, so `errors.Is` and `errors.As` work.

A replica that is serving a request can call another function in its family:

1. The code of the replica uses the logical name of the target function from zombie.yaml. The replica sends the request to zombied, which passes it to the local zombie-edge.
2. zombie-edge records the caller in a mapping and sends the request to the target function, with no DNS lookup.
3. zombie-edge uses the mapping to return the response of the target function to the caller.
4. The caller can then respond to its own caller.

zombie-edge, zombied and zombie-hub know the logical name of each function from its deployment, and map it to the function identifier.

## zombie-cron

zombie-cron is a decentralized scheduler. It runs on every host, and the zombie-cron services communicate with each other across the hosts. On its host, zombie-cron connects through Unix sockets to:

- **zombie-cfg**, for its configuration, which includes the schedule of each function
- **zombie-hub**, to know which hosts have the binary of a function
- **zombied**, to invoke a function directly, without going through zombie-edge
- **zombie-logs** and **zombie-stats**, for its logs and stats

**Every scheduled invocation must run, and must run exactly once unless its schedule enables retries.** If a quorum of hosts is not online at the scheduled time, the invocation starts when a quorum returns. If the function lock is in place at the scheduled time, the invocation starts after the unlock. In both cases it is late, but it is not lost.

*Diagram: zombie-cron needs a claim from a quorum before a function starts (UML sequence diagram of zombie-cron)*

+ zombie-cron · first host in the order
+ zombie-cron · all other hosts
+ zombied · first host
+ Replica
+ At the scheduled time, every host ranks the hosts the same way
+ loop · \[while the function runs\] · renews the claim
+ opt · \[the first host fails during the run\]
  + The grants expire. The others mark it as failed, · or the next host retries it if retries are enabled.
+ At the scheduled time, every host ranks the hosts the same way → At the scheduled time, every host ranks the hosts the same way: asks for the claim
+ At the scheduled time, every host ranks the hosts the same way → At the scheduled time, every host ranks the hosts the same way: grants from a quorum
+ At the scheduled time, every host ranks the hosts the same way → At the scheduled time, every host ranks the hosts the same way: record on a quorum: started
+ At the scheduled time, every host ranks the hosts the same way → zombied: start the function
+ zombied → Replica: start
+ zombied → At the scheduled time, every host ranks the hosts the same way: confirms that the replica started
+ At the scheduled time, every host ranks the hosts the same way → At the scheduled time, every host ranks the hosts the same way
+ Replica → zombied: exit code
+ zombied → At the scheduled time, every host ranks the hosts the same way: result
+ At the scheduled time, every host ranks the hosts the same way → At the scheduled time, every host ranks the hosts the same way: record: complete or failed

### Claims

**Scheduling has no leader.** No host is elected, and no host assigns scheduled invocations to other hosts. A host can start a scheduled invocation only when a quorum of hosts grants it a claim, which is the exclusive right to run one function at one scheduled time.

1. The zombie-cron on every host calculates a score for each host that has the function’s binary: the hash of the function identifier, the scheduled time and the host ID. The scores give a ranked order of hosts, which is the same on every host and changes for each scheduled time.
2. The zombie-cron on the first host in the order asks all hosts for the claim. If the invocation does not have a claim after the claim delay, the next host in the order asks, and so on. The claim delay is set in zombie.yaml.
3. Each host grants the claim to only one host at a time. Two hosts cannot both hold a quorum, so only one host can start the invocation. A host that does not get a quorum releases its grants and tries again after a random delay.
4. The zombie-cron that holds the claim records the invocation as started on a quorum of hosts. A host accepts this record only from the host that holds its grant.
5. zombie-cron tells its local zombied to start the function, and zombied confirms that the replica started. If the confirmation does not arrive, zombie-cron sends the request again. zombied starts only one replica for each claim, so a repeated request does not start a second copy.
6. zombie-cron renews the claim while the function runs. A grant expires if it is not renewed within the claim TTL, which is set in zombie.yaml. A host that cannot renew its claim stops the function before the grants expire, so two copies never run at the same time.
7. When the function exits, zombied confirms the result to zombie-cron with the exit code. zombie-cron records the result, complete or failed, on a quorum of hosts. The invocation is finished only after this record exists.

No host grants a claim for an invocation that is recorded as started, complete or failed, except for a retry. zombie-cfg stores the grants and records on disk, so they survive a restart. They are not configuration changes, so the change locks do not apply to them.

### Failures and retries

Retries are disabled by default. The function itself can be retried, but its target, such as a database or a third-party API, may not be idempotent. The cluster cannot know this, so it fails safe and marks the invocation as failed. To enable retries in the schedule is an intentional design choice by the author of the function, who is responsible for making sure that the target is safe to call again.

| Failure | Retries disabled | Retries enabled |
| --- | --- | --- |
| The host fails before the invocation is recorded as started | The next host in the order claims the invocation | The next host in the order claims the invocation |
| The function fails, except when it exceeds its maximum runtime, or zombied restarts during the run | Marked as failed | zombied retries the function after the retry interval |
| The host fails during the run | Marked as failed when the grants expire | The next host in the order claims the invocation after the retry interval and runs it as the next retry |

Each retry is recorded with its number on a quorum of hosts before it starts. All hosts thus use the same retry count. When no retries remain, the invocation is marked as failed.

### Quorum for claims

The quorum for a claim counts tombstoned hosts, so two sides of a network partition can never both have one. Only a side that has a quorum of the hosts from before the partition runs schedules. If the cluster splits into equal halves, neither side runs them until the partition heals.

A tombstoned host stops counting only when a quorum of the counted hosts agrees, or when the host is removed. An operator must remove a host without draining it only if that host is permanently down.

## zombie-cfg

### General

zombie-cfg holds the only copy of the configuration on its host. zombied, zombie-edge, zombie-cron and zombie-hub read from it. zombie-edge keeps a constant connection to it through two Unix sockets: one for reads and one for writes.

zombie-cfg keeps three types of data separate:

- **Fast map table.** Live compute state: which replicas run on which hosts. It stays in memory and uses gossip only, with no versions, branches or merges.
- **Key/value configuration.** Stored data: hosts, zombied instances, schedules, function identifiers, binary hashes and function namespaces. It survives a restart and uses Merkle trees, versions, branches and merges.
- **Schedule records.** The grants, starts, retries and results of scheduled invocations, which zombie-cron writes. They survive a restart and use no versions, branches or merges.

*Diagram: zombie-cfg keeps each type of data separate (UML component diagram of zombie-cfg)*

+ «component» · zombie-cfg \[1\]
  + Change locks · Automatic locks and operator locks
  + Key/value configuration · One Merkle tree, with versions, · branches and merges
  + Function namespaces · One Merkle tree for each namespace
  + Apply history · Its own Merkle tree
  + Schedule records · Grants, starts, retries and results
  + Fast map table · In memory only, rows expire by TTL
+ Zombie CLI · Sends changes to any one host
+ zombie-edge · Reads and changes config, · refreshes fast map rows
+ zombied · Reads config, passes on the · key/value calls of functions
+ zombie-cron · Reads schedules, · writes schedule records, · refreshes fast map rows
+ «component» · zombie-cfg · On every · other host \[2\]
+ «artifact» · Host-mounted directory
+ Zombie CLI → Change locks
+ zombie-edge → «component» · zombie-cfg \[1\]
+ zombied → «component» · zombie-cfg \[1\]
+ zombie-cron → «component» · zombie-cfg \[1\]
+ Change locks → Key/value configuration
+ «component» · zombie-cfg \[1\] → «artifact»: stores all except the fast map table
+ Key/value configuration — «component» · zombie-cfg \[2\]: gossip
+ Function namespaces — «component» · zombie-cfg \[2\]: gossip
+ Apply history — «component» · zombie-cfg \[2\]: gossip
+ Fast map table — «component» · zombie-cfg \[2\]: gossip

### Schema

The schema has one group of classes for each type of data. Classes in different groups refer to each other by `functionId` and `hostId`.

*Diagram: UML class diagram of the zombie-cfg schema (UML class diagram of the zombie-cfg schema)*

+ Key/value configuration · One Merkle tree, with versions, branches and merges
  + Version · rootHash: bytes · parentHash: bytes · branchNumber: uint64
  + Host · hostId: UUID · ipAddress: bytes · available: bool
  + Tombstone · hostId: UUID
  + ZombiedInstance · hostId: UUID
  + Binary · hash: bytes · functionId: UUID
  + Function · functionId: UUID · logicalName: bytes
  + Schedule · cron: bytes · retriesEnabled: bool · retryCount: uint32 · retryInterval: duration
  + Setting · key: bytes · value: bytes
+ Fast map table · In memory
  + FastMapRow · rowId: UUID · functionId: UUID · hostId: UUID · refreshCounter: uint64
+ Function namespaces · One Merkle tree each
  + Namespace · owner: functionId or service · encryptedKey: bytes
  + KeyValue · key: bytes · value: bytes · encrypted: bool
+ Schedule records · On disk, no versions
  + Grant · functionId: UUID · scheduledTime: timestamp · hostId: UUID · expiry: timestamp
  + Invocation
    + functionId: UUID
    + scheduledTime: timestamp
    + state: started, complete
    + or failed
    + exitCode: int32
    + retryNumber: uint32
+ Apply history · Its own Merkle tree
  + ApplyRecord · hash: bytes · dateTime: timestamp · outcome: applied, · conflicted or failed
+ Version → Version: parent 0..1
+ Version — Host: \*
+ Version — Function: \*
+ Version — Setting: \*
+ Host — Tombstone: 1 · 0..1
+ Host — ZombiedInstance: 1 · 1
+ Binary — Function: 1..\* · 1
+ Function — Schedule: 1 · 0..1
+ Function — Namespace: 0..1 · 0..1
+ Namespace — KeyValue: \*

### Fast map table

The table is eventually consistent. Each host writes only the rows for its own replicas, never rows about another host.

Each row has a time to live (TTL), which is the same on every host. If its host does not refresh the row before the TTL ends, the row expires on every host.

The service that started the replica, zombie-edge or zombie-cron, refreshes its row with a touch:

- A touch sends only the row identifier and a refresh counter. The counter increases by one at each touch.
- A host restarts its own TTL countdown for the row only when it receives a higher counter.
- The service touches each row every quarter of the TTL, so a row survives two lost touches.

### Key/value configuration

The configuration is stored in a Merkle tree and replicated by gossip. Two hosts compare root hashes. If the hashes differ, the hosts compare lower levels and exchange only the keys that differ.

The CLI can send a change to any one host. Any zombie-edge can also make a change.

#### Versions and merges

Changes operate like Git:

1. A change starts as a branch of the main branch, which is the configuration in use.
2. zombie-cfg locks the change as a version, which cannot then change.
3. Gossip replicates the branch to all hosts.
4. When every reachable host has all of the branches, each host merges them into the main branch. The merge is the switch to the new version.

Each version stores the hash of its parent, and this chain gives the order of the versions. No clock or timestamp is involved.

Concurrent changes are branches of the same parent:

- Each branch carries a random number that its host generates once, and every host merges the branches in the order of these numbers.
- If two branches change the same key, the first in the order stays merged and the other rolls back.
- A branch is atomic: all of it merges or none of it does.

zombie-cfg reports a failed merge to the source of the change, such as the CLI.

#### Change locks

Two automatic locks prevent configuration changes, except tombstones, while the cluster is unstable:

- **Quorum lock.** No host can make a change until a quorum of hosts has been online without interruption for the quorum lock time (default 5 minutes).
- **Host lock.** A host cannot make a change until it has been online in the cluster without interruption for the host lock time (default 10 minutes). If the host drops out, the time starts again when it returns.

Both periods are set in zombie.yaml. Each host measures these periods with its own timer. During these two locks, hosts continue to serve requests with their current version. The locks also apply to the namespaces of functions: `cfg.Set`, `cfg.Delete` and `secrets.Set` return an error immediately, which states that the cluster is locked. The function decides whether to try again or fail. This prevents lost writes while the cluster is unstable, and replicas do not pile up.

A host under the host lock redirects a change request to a host that is not locked. If no host can accept the change, the request fails and the source receives an error.

#### Operator lock

The operator can also lock the cluster with `zombie lock`:

- All hosts then refuse every configuration change, such as an apply, a join, a secret or a restore, and the source receives an error that the cluster is locked.
- The exceptions are tombstones, the restore that holds the lock, an upgrade to a new MAJOR version under the function lock, and a TLS certificate that zombie-edge renews, so the certificate cannot expire during a long lock.
- The lock has no time limit and stays until the operator runs `zombie unlock`.
- Functions continue to run and can still write to their own namespaces.

#### Function lock

`zombie function lock` does the same as `zombie lock` and also stops functions from starting, for requests and for schedules:

- Replicas that are already running drain, with the same drain timeout as in a host removal.
- Until then, a draining replica can still call other functions, and those functions start so that it can finish.
- `zombie function unlock` reverses both effects, so configuration changes are allowed and functions can start again.
- `zombie apply --function-lock` applies the configuration and leaves the cluster with the function lock in place, so no function starts after the apply.
- To rebuild a cluster, the operator runs `zombie apply --function-lock`, then `zombie restore`, and then `zombie function unlock`.

#### Tombstone

A tombstone removes a dead host from the configuration, and the host no longer counts toward the quorum. The quorum for claims in zombie-cron is the exception. Neither method requires a quorum:

- **Automatic.** If a host that is set to available is offline for longer than the tombstone TTL, the cluster assumes that it is dead and writes the tombstone. The cluster thus recovers automatically when half or more of the hosts are lost.
- **Manual.** An operator removes the host with the CLI, without waiting for the TTL.

The cluster stats include the tombstone count, because a drop in the cluster size needs attention.

A host that comes back after a failure always tries to merge its configuration with the cluster:

- If its version is only older, it moves forward to the newest version.
- If its changes conflict, it backs off: its changes roll back, and it takes the configuration of the cluster.
- When its host lock ends, the cluster clears the tombstone and the host counts toward the quorum again.

#### Network partitions

**Quorum is more than half of all available hosts in the configuration, not more than half of the hosts that a host can see.** For this reason, no more than one side of a new partition can have a quorum. If the sides are equal, neither has a quorum and both stay locked.

If the partition lasts longer than the tombstone TTL, each side tombstones the other. Each side can then reach a quorum and operate as its own cluster, except that no more than one side runs schedules. For example, a 10-host cluster that splits 5 and 5 becomes two 5-host clusters, each with a quorum of 3.

When the partition ends, the two sides merge. If they conflict:

1. The side with fewer hosts backs off.
2. If the sides are equal, the host with the lowest host ID on each side generates a random number at that time, and the two hosts exchange the numbers. The side with the lower number backs off.
3. If the numbers are equal, the two hosts generate new numbers.

### Function namespaces

A function uses the SDK’s cfg module to read and write its own key/values. A function has at most one namespace, which all of its replicas share. zombie-cfg creates the namespace when a secret is first defined for the function or when the function first uses the cfg module.

The cfg module sends each call to zombied on the cfg socket. zombied identifies the function and passes the call to the local zombie-cfg with that function’s namespace. A function cannot select a namespace.

The cfg module has these calls. Keys and values are byte slices:

| SDK call | Content |
| --- | --- |
| `cfg.Get` | Takes a key and returns its value. It returns an error if the key does not exist |
| `cfg.Set` | Takes a key and a value. It returns an error if the change conflicts and rolls back |
| `cfg.Delete` | Takes a key and deletes it |
| `cfg.List` | Returns the names of the keys, without their values. It does not include secrets |

Each namespace has its own Merkle tree and versions, and is autonomous from other namespaces and from the platform configuration. The same rules for branches, merges and conflicts apply.

The cfg module applies a rate limit in each replica, and zombie-cfg applies one to each namespace.

### Secret storage

The secrets of a function, such as the credentials for a database or a third-party API, are key/values in its namespace. The function reads and writes them with the SDK’s secrets module.

Each secret has an option for encryption, which is disabled by default. With encryption enabled, zombie-cfg stores the secret encrypted with symmetric GPG, with the key of its namespace. With encryption disabled, the secret is stored as plain text on the disk of every host.

Two types of symmetric GPG key are used. Only the servers know them, and the CLI never receives them:

- **Namespace key.** zombie-cfg creates a new key each time it creates a namespace, and encrypts the secrets of that namespace with it. A breach of one namespace key thus exposes the secrets of only one function or service.
- **Cluster key.** `zombie init` has the first host create this key. It encrypts only the namespace keys. zombie-cfg replicates it to the zombie-cfg on every other host over gRPC with mTLS, which includes each host that joins later.

Both the encrypted secrets and the namespace keys thus replicate by gossip as ciphertext.

### Apply history

zombie-cfg keeps a table with one row for each `zombie apply`:

| Column | Content |
| --- | --- |
| Hash | The hash of zombie.yaml |
| Date and time | When the apply ran. This is a record only and does not affect the order of versions. |
| Outcome | Applied, conflicted (the cluster changed after the plan) or failed (a step failed and apply rolled back) |

The table has its own Merkle tree, so a new row does not change the version of the configuration.

## zombie-hub

zombie-hub stores the binary of every function and replicates all binaries to all hosts by gossip, so an invocation never waits for a download. The binaries survive a restart.

Each binary is identified by:

- **File name.** The name that `zombie dev build` makes from the logical name.
- **Logical name.** The function’s logical name from zombie.yaml.
- **Hash.** The hash of the binary’s content, which identifies its version.

`zombie apply` uploads each new binary with these three items. zombie-cfg holds the hash of each binary, and zombie-hub checks each binary that it receives against the hash.

zombie-hub knows which hosts have which binaries, and zombie-edge and zombie-cron read this from it.

- **New function.** It cannot be invoked until a quorum of hosts has its binary.
- **New version.** The old version continues to serve requests until a quorum of hosts has the new binary. zombie-edge and zombie-cron then use the new version.
- **Rollback.** zombie-hub keeps the current version and a number of older versions, so a rollback does not need to replicate a binary. Each host rebuilds the older version from its diff before the switch.

### Binary diffs

zombie-hub uses binary diffs to keep both the replicated data and the stored data small. A binary diff contains only the differences between two binaries. A small change to a function thus does not cause the full binary to be replicated again.

1. A host that has the new binary sends another host a compressed diff against a binary that the other host already has, such as the previous version of the function. If there is no such binary, it sends the full binary, compressed.
2. The receiving host immediately rebuilds the full binary and checks it against the hash in zombie-cfg. If the hash does not match, the host discards the result and gets the full binary.
3. The host can then send the new binary to other hosts, so no single host sends it to the whole cluster.

Each host stores the version in use as a full binary that is ready to run, so an invocation never waits for a rebuild. It stores the older versions as diffs. While a new version replicates, the host keeps both versions as full binaries, and it converts the old version to a diff only after the switch to the new version.

*Diagram: zombie-hub replicates a new version as a binary diff (UML sequence diagram of zombie-hub)*

+ Zombie CLI
+ zombie-hub · host 1
+ zombie-hub · host 2
+ zombie-cfg · host 2
+ zombied · host 2
+ rebuilds the full binary
+ opt · \[hash does not match\] · asks for the full binary · full binary, compressed
+ When a quorum has it, the cluster switches to the new version
+ keeps the old version as a diff
+ Zombie CLI → zombie-hub · host 1: uploads the binary
+ zombie-hub · host 1 → zombie-hub · host 2: gossip: new version
+ zombie-hub · host 2 → zombie-hub · host 1: binaries that it has
+ zombie-hub · host 1 → zombie-hub · host 2: diff, or the full binary
+ rebuilds the full binary → zombie-cfg: reads the hash
+ zombie-cfg → rebuilds the full binary: hash
+ rebuilds the full binary → zombie-hub · host 1
+ zombie-hub · host 1 → rebuilds the full binary
+ zombied → When a quorum has it, the cluster switches to the new version: pulls the binary
+ When a quorum has it, the cluster switches to the new version → zombied: full binary, ready to run

## zombie-logs

zombie-logs receives the logs of the functions and of all services on its host, through the same logging mechanism. It writes them as Parquet files, which survive a restart. It deletes each file automatically when the file is older than the retention time in zombie.yaml.

*Diagram: Every service sends its logs to zombie-logs over its own socket (UML component diagram of zombie-logs)*

+ «component» · Function \[0..\*\]
+ zombied applies a rate · limit to each function
+ «component» · zombied
+ «component» · zombie-edge
+ «component» · zombie-cron
+ «component» · zombie-cfg
+ «component» · zombie-hub
+ «component» · zombie-logs · Separate rate limit · for each socket
  + Pipeline \[1..\*\] · One for each logger · A goroutine batches · the log records
+ «artifact» · Parquet · files \[1..\*\]
+ Health check · Metrics
+ «component» · Function \[0..\*\] → «component» · zombied: logs socket
+ «component» · zombied → «component» · zombie-logs: Unix socket
+ «component» · zombie-edge → «component» · zombie-logs: Unix socket
+ «component» · zombie-cron → «component» · zombie-logs: Unix socket
+ «component» · zombie-cfg → «component» · zombie-logs: Unix socket
+ «component» · zombie-hub → «component» · zombie-logs: Unix socket
+ Pipeline \[1..\*\] → «artifact»

**No log contains anything about encryption.** The services, the CLI and the SDK never log a key, a hash of a key, an encryption operation or the output of GPG. The only exception is a failed certificate renewal: the log then contains the message “certificate renewal failed” and the domain name, and no cryptographic data.

## zombie-stats

zombie-stats receives the stats of the functions and of all services on its host, through the same stats mechanism. It writes them as Parquet files, which survive a restart. It deletes each file automatically when the file is older than the retention time in zombie.yaml.

*Diagram: Every service sends its stats to zombie-stats over its own socket (UML component diagram of zombie-stats)*

+ «component» · Function \[0..\*\]
+ zombied applies a rate · limit to each function
+ «component» · zombied
+ «component» · zombie-edge
+ «component» · zombie-cron
+ «component» · zombie-cfg
+ «component» · zombie-hub
+ «component»
  + zombie-stats
  + Separate rate limit
  + for each socket
  + One protobuf stats
  + message type
  + Namespace \[5..\*\] · One per function · and per service, · with its name
+ «artifact» · Parquet · files \[1..\*\]
+ Health check · Metrics
+ «component» · Function \[0..\*\] → «component» · zombied: stats socket
+ «component» · zombied → «component» · zombie-stats: Unix socket
+ «component» · zombie-edge → «component» · zombie-stats: Unix socket
+ «component» · zombie-cron → «component» · zombie-stats: Unix socket
+ «component» · zombie-cfg → «component» · zombie-stats: Unix socket
+ «component» · zombie-hub → «component» · zombie-stats: Unix socket
+ Namespace \[5..\*\] → «artifact»

zombie-stats keeps the stats of each function and each service in a separate namespace:

- Each function has one namespace, which is named with the logical name of the function. All stats that a function records go to the namespace of that function.
- zombied, zombie-edge, zombie-cron, zombie-cfg and zombie-hub each have their own namespace, which is named with the name of the service.
- A function cannot use the name of a service as its logical name, so the namespaces never collide. Lint fails if one does.

## Function sockets

Each replica has five Unix sockets to zombied and opens no network port. It also has a virtual network interface, which is for egress only.

| Socket | Direction | Content |
| --- | --- | --- |
| Inbound (stdin) | zombied to function | Incoming requests, and responses to requests that the function sends to other functions |
| Outbound | Function to zombied | Responses to incoming requests, and requests that the function sends to other functions |
| Logs | Function to zombied | Protobuf log records |
| Stats | Function to zombied | Protobuf stats messages, which include health and the heartbeat |
| cfg | Both directions | Reads and writes of the function’s key/values and secrets |

The function’s stdout and stderr point to `/dev/null`.

### Egress networking

Each replica has its own network namespace with one virtual network interface (a TUN device), as is usual for rootless containers. zombied holds the other end of the interface, so zombied is the only way out of the container. The Go standard library stays unchanged, and any Go library works as it does on a normal network.

1. The function opens a connection to an outside destination. Its packets go through the virtual interface to zombied.
2. zombied rebuilds the connection from the packets with a network stack in user space.
3. zombied checks the destination, port and protocol against the egress rules of the function, and refuses the connection if they do not allow it.
4. zombied passes an allowed connection to the local zombie-edge, which connects to the destination.

DNS lookups go the same way. zombied answers a lookup only for a destination that the egress rules allow, and zombie-edge resolves the name.

The container has no certificate files, so the trusted root CA certificates are built into the binary of the function. The SDK supplies them, and HTTPS and other TLS connections work without a change to the code. To update the certificates, build and deploy the function again.

The interface accepts no incoming connections. All ingress still terminates at zombie-edge and reaches the function on the inbound socket, so a function does not manage how it gets its input. If egress is disabled, the replica has no virtual interface.

### Request path

1. zombie-edge accepts the client connection and selects a host. If it is another host, zombie-edge sends the request to the zombie-edge on that host.
2. The zombie-edge on the selected host sends the request to its local zombied, which holds the connection open.
3. zombied starts a new replica, generates a message ID and records the request in its mapping table.
4. zombied writes the request to the inbound socket of the replica as one or more frames.
5. The SDK reads the frames and puts the request on a Go channel.
6. The function gets the request through the SDK and replies.
7. The SDK writes the response to the outbound socket as frames with the same message ID.
8. zombied finds the message ID in the mapping table and returns the response on the correct connection.

A scheduled invocation starts at step 3, when zombie-cron tells zombied to start the function. Its result returns to zombie-cron.

Large messages are divided into chunks. The message ID keeps the incoming request separate from the requests that the function originates. The mapping table also supplies the request statistics.

The SDK does this work with goroutines and Go channels. The function does not see frames, chunks or message IDs.

### Retries

zombie.yaml controls all of the retry logic. Only a crash is retried: a replica that stops without a result, which includes a panic, or the loss of zombied or its host. An error that the function returns is a result. zombied sends it to the caller and does not retry the request, and the caller can retry if it wants to. An external client gets status 500 for HTTP or INTERNAL for gRPC, unless the function set another status.

If the crash occurs after part of the response has gone to the client, the request is not retried, because the client would get that part twice. zombie-edge ends the connection. If the connection carries other requests too, zombie-edge ends only the stream of this request.

#### A container stops during a request

- zombied retries the request in a new container, unless it killed the container for exceeding the maximum runtime.
- If all retries fail or the time limit expires, zombied returns an error to zombie-edge, which returns it to the client.

#### zombied or its host stops during a request

1. The zombie-edge that holds the client connection keeps the connection open and waits for the retry delay.
2. If zombied has restarted by then, the request runs again on the same host.
3. If zombied or its host is still down, zombie-edge sends the request to the zombie-edge on another host over gRPC. The response returns to the client through the first zombie-edge.

These retries count toward the number of retries and the total time limit in zombie.yaml. If the zombie-edge that holds the client connection stops, the client must retry.

#### Errors to the client

zombie-edge returns its own error to the client only when no retry can recover the request: all retries failed, the time limit expired, or no host can run the function. The error is status 502 for HTTP and UNAVAILABLE for gRPC, with a message that the error came from Zombie.

#### Raw TCP and raw UDP

Raw TCP connections and raw UDP sessions are never retried, because part of the data has already passed through. If the replica, zombied or the host fails, the client tries again or accepts the loss:

- **Raw TCP.** zombie-edge resets the connection (RST). It closes a connection normally (FIN) only when the function finished normally, so the client can tell a failure from a normal end.
- **Raw UDP.** zombie-edge drops the session and sends nothing to the client.

These rules are for requests. The zombie-cron section defines the retries of scheduled invocations.

## SDK runtime

The SDK supplies `main`, the init functions, and the goroutines for requests, logs and stats. The author writes only the entry point function and the code that it calls.

`main` calls the entry point function through the decorator, which the Functions section defines. The decorator handles the standard Linux signals that a process can catch, such as SIGINT, SIGTERM and SIGHUP.

### Exit

The decorator converts the error that the entry point function returns into the exit code.

| Error returned | Action by the decorator |
| --- | --- |
| nil | Return exit code zero. |
| Not nil | Log the error, send it to the caller, then return a non-zero exit code. |

Before any exit, the decorator flushes the logs and stats and waits until zombied has the data. This includes a panic, which returns a non-zero exit code.

## SDK logs

Highly structured logs are essential to this project. Log records and logging methods follow the syslog standard RFC 5424, including its structured data.

A function has only one logger, which all of its replicas share. The logs of a function are always a single stream.

- The SDK creates the logger when the function starts, so the author does not create or name one.
- The logger name is the logical name of the function, which the SDK converts to a byte slice once.
- The logger has one method for each RFC 5424 severity: emergency, alert, critical, error, warning, notice, informational and debug.
- Each method takes a message and structured key/value data.

Each log record keeps its data in separate protobuf fields. The SDK sends each record in its own wrapper protobuf, which carries the logger name in a `bytes` field.

Each logger has its own pipeline in zombie-logs:

- A goroutine batches the records and writes them as Parquet files.
- Logs are never merged across loggers, so each function has one set of files.
- The files share one schema and load into a database as a single table.
- Structured data is stored in one key/value map column.

### Log flush

`log.Flush` sends the records of the logger to zombied. The SDK calls it on a timer. The function can also call it at any time.

A mutex protects the log state. While it holds the lock, `log.Flush` only copies the records to a Go channel. A goroutine at the other end writes them to zombied. If the channel is full, `log.Flush` drops the records and does not block.

## SDK stats

The SDK uses one protobuf stats message type for stats from the function and from the runtime. The message contains:

- A boolean that indicates health
- The heartbeat
- Repeated key/value records

The key is a bytes field. The value is a oneof with one field for each supported Go type. The field number tells the receiver which type was sent.

| Go type | Type on the wire |
| --- | --- |
| `int` | int64 |
| `int8` | int32 |
| `int16` | int32 |
| `int32` | int32 |
| `int64` | int64 |
| `uint8` | uint32 |
| `uint16` | uint32 |
| `uint32` | uint32 |
| `uint64` | uint64 |
| `float32` | float |
| `float64` | double |
| `bool` | bool |

### Typed keys

`stats.CreateKey` takes a name and a type, converts the name to a byte slice once, and returns a stats object. `s.Emit(value)` then accepts only that type. The SDK supplies an emitter for every supported type.

### Counters

`stats.CreateCounter` takes a name and a type (int32, int64, uint32 or uint64), converts the name to a byte slice once, and returns a counter.

The methods are increment, decrement, add, subtract, multiply, divide and peek. Peek returns the current value. The other methods return an error on a wraparound or a divide by zero.

### Stats flush

`stats.Flush` sends all counters and other metrics to zombied at the same time. The SDK calls it on a timer. The function can also call it at any time.

`stats.Flush` uses a mutex, a Go channel and a goroutine in the same way as `log.Flush`. If the channel is full, it drops the stats and does not block.

## SDK secrets

The SDK’s secrets module gives the function code access to the secrets of that function:

- `secrets.Get` takes the name of a secret and returns its plain text as a secrets.Value. It returns an error if the secret does not exist.
- `secrets.Set` takes a name, a secrets.Value, and the option for encryption, which is disabled by default.
- `secrets.List` returns the names of the secrets, without their values.

All three calls obey these rules:

- The calls go to zombied on the cfg socket.
- Encryption and decryption are part of these calls and occur in zombie-cfg, so the keys are never exposed to the function or its developer.
- The calls work only on the secrets in the namespace of the function. zombied sets the namespace, so a function cannot get, set or list the secrets of another function.

### Secret values

`secrets.Value` is a wrapper around a byte slice that holds the plain text of a secret. The plain text must be overwritten with zeros when it is no longer needed:

- `Destroy` overwrites the bytes with zeros. The function calls it when it no longer needs the value, usually with `defer`.
- As a backstop, the SDK registers a cleanup with the Go runtime that calls `Destroy` when the value is freed. The Go runtime does not guarantee that the cleanup runs.
- Before any exit, which includes a panic, the decorator destroys every value that still exists.

A destroyed value cannot be used again:

- Every later use of it returns an error, which includes a call to `secrets.Set` with it.
- All copies of a value share the same bytes and state, so if one copy is destroyed, all of them are.
- A second call to `Destroy` has no effect.

The SDK and zombied also overwrite their own buffers that held the plain text. An attacker who reads the memory later can thus learn the size of a secret, but not its content.

## libcoffin

libcoffin is the container runtime of Zombie. libcoffin is a library, written in C++23, that is statically linked into zombied. It has a C interface, which zombied calls through cgo. The launcher uses it to run the containers of the seven services, and the runtime uses it to run the function containers. It is not a separate binary.

### Feature list

libcoffin has these operations:

| Command | Use in Zombie |
| --- | --- |
| `create` | Creates a container without starting its binary. zombied then sets up the virtual network interface |
| `start` | Starts the binary in a created container |
| `run` | Creates and starts a container in one step. The zombied launcher uses it for the containers of the services |
| `state` | Reports the state of a container |
| `list` | Lists all containers, so zombied can find the containers that remain after it restarts |
| `kill` | Sends a signal to a container, such as SIGKILL when a replica exceeds its maximum runtime |
| `delete` | Removes a container and all of its resources. `--force` also stops a container that still runs |

libcoffin has these features:

- **OCI bundle.** It reads the config.json file and the root file system, as the OCI runtime specification defines.
- **Rootless containers.** It creates a user namespace and maps the user and group identifiers.
- **Namespaces.** It creates mount, PID, IPC, UTS, cgroup and network namespaces. A service container can use the network of the host.
- **Nested containers.** It runs inside the zombied container and creates the function containers there.
- **Root file system.** It changes the root of the container with `pivot_root` and makes the root file system read-only.
- **Mounts.** It supports bind mounts for the Unix sockets and host directories, tmpfs, proc and the minimum of device files, such as /dev/null.
- **cgroup v2.** It sets the memory and CPU limits, and works in a cgroup subtree that systemd delegates.
- **Lockdown.** It drops capabilities, sets `no_new_privs` and applies a seccomp filter.
- **File descriptors.** It passes open sockets to the container, which includes stdin.
- **Exit code.** It returns the exit code of the binary.

The Development standards section defines the rules for the C++ code of libcoffin.

## Deliverables

Each version of Zombie has these deliverables, all with the same version number:

| Deliverable | Content |
| --- | --- |
| `zombied` | One binary for each host. The libcoffin library is statically linked into it, and the containers of all seven services are embedded in it |
| `zombie` | The binary of the Zombie CLI |
| Zombie SDK | The Go library that every function is built with |

Because zombied contains everything that a host runs, a host needs only this one binary, and all services on the host always have the same version. A change to any service is delivered as a new version of zombied.

Each version is published as a GitHub release of the repository by a GitHub workflow, which runs when a version tag is pushed, with the arm64 binaries and the SHA-256 hash of each one. When the CLI sets up or upgrades a host, it downloads the zombied binary of the version in zombie.yaml from the GitHub releases and checks its hash. If the hash does not match, the CLI stops and does not install the binary.

## Development standards

### Repository structure

The project is one GitHub repository, `asymmetric-effort/zombie`, with one Go module, `github.com/asymmetric-effort/zombie`:

```text
zombie/
├── .github/                 GitHub workflows, Dependabot and CodeQL
├── go.mod
├── go.sum
├── LICENSE                  MIT
├── README.md
├── roadmap.md               This specification
├── docs/                    Project documentation
├── cmd/                     One small main package for each binary
│   ├── zombie/              CLI
│   ├── zombied/             Launcher and runtime
│   ├── zombie-edge/
│   ├── zombie-cron/
│   ├── zombie-cfg/
│   ├── zombie-hub/
│   ├── zombie-logs/
│   └── zombie-stats/
├── internal/                Go code that only this project uses
│   ├── cli/
│   ├── coffin/              Go package that calls libcoffin through cgo
│   ├── launcher/
│   ├── zombied/
│   ├── edge/
│   ├── cron/
│   ├── cfg/
│   ├── hub/
│   ├── logs/
│   └── stats/
├── sdk/                     Zombie SDK, which functions import
│   ├── cfg/
│   ├── internal/            Scope and sockets, not visible to functions
│   ├── log/
│   ├── request/
│   ├── response/
│   ├── runtime/             Decorator
│   ├── secrets/
│   ├── stats/
│   └── zombie/              zombie.Go
├── proto/                   .proto files between services
├── libcoffin/               C++23 library
│   ├── CMakeLists.txt
│   ├── cmake/               Small CMake modules
│   ├── include/             Headers, mirrors src/
│   │   └── common/exceptions/
│   ├── src/
│   └── test/                Mirrors src/
├── tools/                   Project tools: go run ./tools
└── test/
    ├── e2e/                 End-to-end tests
    └── functions/           Functions and zombie.yaml for the tests
```

The unit and integration tests of the Go code are next to the code that they test, in `_test.go` files.

#### Branches

The default branch of the repository is `main`. Each feature is built in its own feature branch and merged into `main` through a pull request.

#### Versioning

The project uses semantic versioning, MAJOR.MINOR.PATCH, such as 1.4.2:

| Part | Compatibility with the previous version |
| --- | --- |
| MAJOR | Not backward compatible. An upgrade requires the function lock |
| MINOR | Backward compatible if possible, but this is not guaranteed |
| PATCH | Always backward compatible |

The version number does not tell if the functions must be built again. This is decided for each version, from what changed in it. For example, a PATCH version that fixes a security problem in the SDK can require it. The release notes of each version state if a rebuild is required.

### Coding style

In both languages, code is in small, modular files, as far as this makes the code more readable.

#### Go

All Go code is idiomatic Go and follows the standard conventions of the Go project:

- [Effective Go](https://go.dev/doc/effective_go) and [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) define the style.
- All Go code is formatted with `gofmt` and passes `go vet`.
- Every exported name has a doc comment in the standard Go format.
- Errors are returned as values. Code does not use a panic for normal error handling.

The invariants of this specification have priority over these conventions, such as byte slices in preference to strings.

#### C++

libcoffin is the only C++ code. It uses C++23 with Clang and LLVM. The build pipelines use CMake and Ninja. It is linked with glibc and libc++, whose licenses are permitted.

Design:

- The design is object-oriented and uses polymorphism: components are behind abstract interfaces, and high-level classes depend only on those interfaces.
- Dependencies are injected through constructors. This includes an observability interface, which sends logs and stats to zombie-logs and zombie-stats over Unix sockets, consistent with the other services.
- RAII is followed strictly, without exceptions. It manages every resource, such as memory, file descriptors, mounts and namespaces. There is no manual memory management.
- There is no recursion, except tail calls.
- Asynchronous lambdas with coroutines are preferred where they are feasible.

Exceptions:

- Every type of error has its own well-defined, custom exception class. All exceptions derive from one base exception of the project, which inherits `std::runtime_error`. Code never throws a standard library exception directly.
- Each exception class has its own header in `common/exceptions/` and follows the Rule of Zero.
- No exception crosses the C interface. The interface converts each exception into an error code and a message, which zombied converts into a Go error.

Files:

- Declarations are in header files, and definitions are in .cpp files. Lint enforces this strictly. The only exception is code that the language requires in a header, such as templates.
- Each `.h` file declares one entity, and each `.cpp` file defines one.
- Headers are in `include/` and tests are in `test/`. Both mirror `src/`.
- Each test file defines exactly one test function, with the prefix `unit_`, `integration_` or `e2e_`.
- Indentation uses only spaces, with a soft wrap at 120 columns.
- The CMake files are modular: many small files, each with one purpose, not one large file.

Documentation:

- Every file has a Doxygen header with `@file` and `@copyright`.
- Every class, type, function, method and test has a Doxygen comment with `@name` and `@brief`, and with `@param`, `@return` and `@throws` where they apply.
- Every class property has `@name` and `@brief`.

Checks:

- `go run ./tools lint` must pass, which includes clang-tidy and cppcheck, with the strictest settings: all checks are enabled, every warning is an error, and code never suppresses a warning. A check is disabled only in the configuration file, with a written reason, and only if it conflicts with another check or with a rule in this section.
- `go run ./tools cover` must show the coverage that the Testing section requires.

### Restrictions

These things are never permitted in the project:

1. **Shell scripts.** The project has no shell scripts of any type, such as bash or Z shell. A linter detects shell scripts and fails if it finds one.
2. **Python.** The project has no Python code. The same linter fails if it finds any.
3. **Perl.** The project has no Perl code. The same linter fails if it finds any.
4. **Makefiles.** A Makefile requires a shell. The same linter fails if it finds one.

Every tool or script that the project needs is written in Go and runs with `go run`.

### Project tools

The tools are one Go program in the `tools` directory, with a subcommand for each task. It starts programs such as Clang, clang-tidy, CMake and the Go tools directly, without a shell:

```text
go run ./tools help [<command>]    Show help for the tools or one command
go run ./tools lint                Run all linters and check the restrictions
go run ./tools build               Build libcoffin and all deliverables
go run ./tools test                Run the unit and integration tests
go run ./tools e2e                 Run the end-to-end tests
go run ./tools cover               Measure the test coverage and fail if it is too low
go run ./tools changes <commit>    Select the stages and files that a change needs
go run ./tools hooks               Install the local Git pre-commit hook
```

Every command returns a non-zero exit code if it fails, and reports each problem with its file and line.

#### help

With no command name, it lists all commands with one line for each. With a command name, it explains that command and its options.

#### lint

It runs all of these checks and reports every failure, not only the first one:

| Check | What it does |
| --- | --- |
| Go | `gofmt` and `go vet` |
| C++ | clang-tidy and cppcheck with the strictest settings, the format, the separation of declarations and definitions, and the Doxygen comments |
| CMake | Correctness and format of `CMakeLists.txt` and the CMake modules |
| Protobuf | Correctness and format of the `.proto` files |
| YAML | Correctness and format |
| JSON | Correctness and format |
| Markdown | Correctness and format |
| GitHub workflows | Correctness of the workflows, in addition to the YAML check |
| Restrictions | No shell scripts, Python, Perl or Makefiles |
| Third-party packages | An exact version and a permitted license for each package |

Every type of file in the repository has a linter, which checks that the file is correct and has the correct format. Plain text files, such as LICENSE and .gitignore, are checked for encoding, line endings and trailing spaces. Lint fails if it finds a type of file that has no linter.

#### build

1. It builds libcoffin as a static library with CMake, Ninja and Clang.
2. It builds the static Go binaries of the seven services and packs each one into its container.
3. It builds the zombied binary, with libcoffin linked in and the containers embedded.
4. It builds the `zombie` CLI binary.

#### test

It runs the unit and integration tests for Go and for C++ (GoogleTest).

#### e2e

It runs the end-to-end tests against the binaries that `build` made.

#### cover

It runs the unit and integration tests with coverage, which includes the tests that start a real binary. It reports the coverage of Go and C++ separately, and fails if either one is below 98%.

#### changes

It compares the current code with a base commit, and writes the stages to run and the files for each stage. The continuous integration pipeline uses it. The Continuous integration section defines the rules.

#### hooks

It installs the local Git pre-commit hook. The hook is a compiled Go binary, not a shell script. Before each commit, the hook does these steps on the files that changed:

1. It runs `gofmt` on the changed Go files and adds the formatted files to the commit. If no Go file changed, it skips this step.
2. It runs the linters for the types of the changed files, which includes `go vet` for Go.
3. It stops the commit if a linter fails.

### Third-party packages

- Go and C++ code uses the standard library of its language by default.
- Each third-party package, which includes every library that is linked into libcoffin, is approved before use and pinned to an exact version.
- Each package has the MIT license or a license that is compatible with it, such as BSD, ISC or Apache 2.0.
- Copyleft licenses, such as GPL, LGPL, AGPL and MPL, are not permitted. Go and its standard library are always accepted, whatever their license.
- An automated check fails the build if a package breaks these rules.

### Development process

All work is tracked in GitHub issues, in three levels:

```text
Roadmap ticket                  One for the project
└── Epic                        Sub-issue of the roadmap ticket
    ├── Story                   Sub-issue of the epic
    ├── Story
    └── Gap analysis audit      The last story of every epic
```

#### Roadmap structure

The project is defined as a single roadmap ticket, which is decomposed into epics. It contains:

1. **Objective.** The objective of the project.
2. **Summary.** A summary of what the project includes.
3. **Specification.** A link to `roadmap.md`, the file in the root of the repository that contains this full specification.

#### Epic structure

Each epic is decomposed into stories. It contains these sections, in this order:

1. **Problem statement.** The problem that the epic solves.
2. **Solution.** A detailed solution to the problem statement.
3. **Invariants.** A list of measurable invariants, which must never be violated.
4. **Acceptance criteria.** A list of measurable acceptance criteria.
5. **Test standards.** The minimum standards of testing that the epic requires.

The sections must agree with each other:

- The acceptance criteria are consistent with the invariants.
- The test standards are consistent with the acceptance criteria and the invariants.
- The invariants, the acceptance criteria and the test standards all relate specifically to the problem statement and the solution.

#### Story structure

A story is the smallest unit of work that leads to solving the problem of its epic. It solves one specific, atomic problem, and it relates specifically to its epic.

Each story contains these sections, in this order:

1. **Problem statement.** The one atomic problem that the story solves, and how it relates to the problem statement of the epic.
2. **Solution.** A detailed solution to the problem statement.
3. **Invariants.** A list of measurable invariants, which must never be violated. The invariants of the epic also apply.
4. **Acceptance criteria.** A numbered list of measurable acceptance criteria.
5. **Test plan.** One entry for every acceptance criterion, which meets the test standards of the epic.

The test plan has this format, with at least one happy path test and one sad path test for each acceptance criterion:

| Acceptance criterion | Path | What is tested | How it is tested | Test type |
| --- | --- | --- | --- | --- |
| Number of the criterion | Happy | The behavior that must work | Input, steps and expected result | Unit, integration or end-to-end |
| Number of the criterion | Sad | The error or invalid input that must be handled | Input, steps and expected result | Unit, integration or end-to-end |

A reviewer must be able to confirm these points from the story alone:

- Every acceptance criterion has its tests, and no test conflicts with a criterion or an invariant.
- The test plan covers the whole solution.
- 100% of the features in the solution have end-to-end tests.
- The unit and integration tests are planned to cover at least 98% of the code of the story.
- The story agrees with its epic.

#### Gap analysis audit

The last story in every epic is an audit. It has the same structure as the other stories. The audit reviews every story of the epic and does a complete gap analysis, in this order:

1. **Completeness.** All of the code that the solutions of the epic and its stories describe exists.
2. **Correctness.** The solution is correct, not only feature complete. Every acceptance criterion is met and every test plan is met.
3. **Security.** The solution is secure and has no security gaps.

During development, the evidence is recorded in the comments of the audit ticket: evidence that a requirement is satisfied, or evidence of a defect.

An audit ticket is not closed until every defect that it finds is fixed.

#### Execution order

Before development starts, the system evaluates all epics and stories and determines the order in which to execute them. It records the order in a separate field of each ticket.

Development follows the execution order. The order ensures that all dependencies of a story are complete before work on the story starts.

#### Ticket status

| Status | Story | Epic |
| --- | --- | --- |
| In progress | When work on the story starts | When work on its first story starts |
| Done | When the story is finished | Only when its audits for completeness, correctness and security are all satisfied |

### GitHub workflows

The project uses GitHub workflows, in the `.github` directory. They enable:

- **Dependabot**, for updates to the dependencies.
- **CodeQL**, for security analysis of the Go and C++ code.

#### Continuous integration

A workflow runs the continuous integration pipeline. Each stage runs one command of the project tools, and starts only if the stage before it passed:

1. **Lint:** `go run ./tools lint`
2. **Tests:** `go run ./tools cover`, which runs the unit and integration tests and checks the coverage
3. **Build:** `go run ./tools build`
4. **End-to-end tests:** `go run ./tools e2e`

The pipeline does only the work that a change needs, on the minimum number of files. It first runs `go run ./tools changes`, which selects the stages and the files from the files that changed:

| Changed files | Lint, on the changed files only | Tests | Build and end-to-end tests |
| --- | --- | --- | --- |
| Markdown | Markdown | None | No |
| GitHub workflows | GitHub workflows | None | No |
| Go | Go | The Go tests of the changed code and of all code that depends on it | Yes |
| C++ (libcoffin) | C++ | The C++ tests and all Go tests, because a change in libcoffin can cause a failure in Go code that did not change | Yes |
| Any other type | All linters, on all files | All | Yes |

If a change contains more than one type of file, the pipeline runs everything that each type needs. A stage that is not needed is skipped and counts as passed. When only some of the tests run, the coverage check applies to the packages that changed.

### Testing

All testing is automated. There are no manual tests.

- Unit and integration tests cover at least 98% of the Go code and at least 98% of the C++ code. The goal is 100%.
- 100% of the features of the project have end-to-end tests, for both the happy path (the feature works as intended) and the sad path (the feature handles errors and invalid input correctly).
- Some code, such as main, is not reachable from a unit or integration test. For this code, a test starts the real binary and interacts with it as in production, through standard input, standard output, standard error, files and sockets. The binary is built with go build -cover, so these tests count toward the coverage.
- The C++ tests use GoogleTest.

## Glossary

| Term | Definition |
| --- | --- |
| Binary diff | The differences between two binaries. A host that has one of the binaries can rebuild the other from the diff. |
| Branch | A set of changes that is not yet merged into the main branch. |
| Claim | The exclusive right to run one function at one scheduled time, which a quorum of hosts grants. |
| Function family | A set of functions in which one function calls another. |
| Entry point function | The Go function, named in zombie.yaml, that the SDK’s `main` calls to start the function’s code. |
| Fast map table | The table in zombie-cfg that maps each replica to its host. |
| Frame | One binary protobuf object on the inbound or outbound socket. It carries a frame type (request or response), a message ID and raw bytes. For HTTP and gRPC, the frames of a request also carry all of the request details, and the frames of a response carry its status, headers and trailers. It holds a full request or response, or one chunk. |
| Function | A Go program built with the Zombie SDK that zombied runs in its own container. |
| Gossip | A protocol in which each host regularly sends its changes to some other hosts until all hosts have them. |
| Heartbeat | A uint64 that the SDK increments each time the heartbeat runs. |
| libcoffin | The container runtime of Zombie, which is a library in zombied. It runs the containers of the services and the functions. |
| Logical name | The name of a function in zombie.yaml and on the cluster. It is a single identifier in camel case, without spaces. |
| Merkle tree | A tree of hashes in which each parent is the hash of its children. Equal root hashes mean equal data. |
| Message ID | The identifier that matches a response to its request. zombied generates it for incoming requests, and the SDK for requests that the function originates. |
| Namespace | The key/values in zombie-cfg that belong to one function or one service. In zombie-stats, the stats that belong to one function or one service. |
| Quorum | More than half of all hosts that are set to available in the configuration, whether or not they are online or visible. The quorum for a claim also counts tombstoned hosts. |
| Replica | One invocation of a function, in its own container. Each request, raw TCP connection, raw UDP session and scheduled invocation starts a new replica. A function can have many replicas at the same time. |
| Tombstone | A record in the configuration that marks a host as removed. |
| Version | A locked state of a configuration, identified by the root hash of its Merkle tree. For a function, one build of its binary, identified by its hash. |
| Zombie | The project as a whole. |
| zombie-cfg | The service that stores the configuration and replicates it to all hosts. |
| Zombie CLI | The command-line application that builds, tests and runs functions and controls the services. |
| zombie-cron | The service that starts functions on their schedules. |
| zombie-edge | The edge of the platform. It routes requests to zombied. |
| zombie-hub | The service that stores the function binaries and replicates them to all hosts. |
| zombie-logs | The service that receives all logs on a host and writes them as Parquet files. |
| Zombie SDK | The Go library that every function is built with and that the services reuse. |
| zombie-stats | The service that receives all stats on a host and writes them as Parquet files. |
| zombie.yaml | The manifest that holds all declarative configuration for a project. |
| zombied | The daemon that runs the functions. Its launcher starts the containers of all seven services, and its runtime runs the functions. |
| Function identifier | A UUID, which is numeric and non-sequential, that identifies a function uniquely in its function family. It is generated when the function is deployed to the cluster, or earlier if a secret is set for the function first. |
