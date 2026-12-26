# SDK reference

The Zombie SDK is the Go library that every function is built with. Import paths are under `github.com/asymmetric-effort/zombie/sdk/`.

## Entry point

A function has one entry point with no parameters that returns only an error:

```go
func CreateOrder() error {
    // function logic
    return nil
}
```

The SDK supplies `main`, which wraps the entry point in a decorator that handles signals, sockets, cleanup and exit codes. The author writes only the entry point and the code it calls.

## request -- Read incoming data

**Import:** `github.com/asymmetric-effort/zombie/sdk/request`

### request.Read

```go
func Read() ([]byte, error)
```

Returns the request body as a byte slice. Behavior depends on the protocol:

| Protocol | Behavior |
|---|---|
| HTTP/gRPC | Returns the complete body |
| Raw TCP | Returns the next data from the connection; `io.EOF` when closed |
| Raw UDP | Returns the next packet; `io.EOF` when the session ends |

Returns an error if the replica is shutting down.

### Request metadata

```go
func Protocol() []byte              // e.g. "HTTP/2" or "gRPC"
func Method() []byte                // e.g. "GET" or "/orders.Orders/Create"
func Path() []byte                  // path including query string
func Host() []byte                  // Host header or :authority
func Header(name []byte) [][]byte   // all values of one header/metadata key
func Headers() map[string][][]byte  // all headers with all values
func Trailers() map[string][][]byte // all trailers
func Deadline() (time.Time, bool)   // gRPC deadline, if set
func ClientAddress() []byte         // client IP:port
func TLS() *TLSInfo                 // TLS version, cipher, server name, client cert
```

The `TLSInfo` struct:

```go
type TLSInfo struct {
    Version          []byte
    CipherSuite      []byte
    ServerName       []byte
    PeerCertificates []*x509.Certificate
}
```

## response -- Send data back

**Import:** `github.com/asymmetric-effort/zombie/sdk/response`

### response.Write

```go
func Write(data []byte) error
```

Sends data on the response. Can be called multiple times for HTTP/gRPC streaming. For UDP, sends one packet. Returns an error if the replica is shutting down.

### Response metadata

```go
func Status(code int, message []byte) error           // must be before first Write
func Header(name []byte, values ...[]byte) error       // must be before first Write
func Trailer(name []byte, values ...[]byte) error      // can be set at any time
```

For HTTP, the default status is 200. For gRPC, the default is OK. Calling `Status` or `Header` after the first `Write` returns an error.

**Example:**

```go
func MyHandler() error {
    body, err := request.Read()
    if err != nil {
        return err
    }

    response.Status(201, []byte("Created"))
    response.Header([]byte("Content-Type"), []byte("application/json"))

    return response.Write([]byte(`{"status":"ok"}`))
}
```

## log -- Structured logging

**Import:** `github.com/asymmetric-effort/zombie/sdk/log`

One method per RFC 5424 severity level. Each takes a message and optional structured key/value data:

```go
func Emergency(message []byte, data map[string][]byte)
func Alert(message []byte, data map[string][]byte)
func Critical(message []byte, data map[string][]byte)
func Error(message []byte, data map[string][]byte)
func Warning(message []byte, data map[string][]byte)
func Notice(message []byte, data map[string][]byte)
func Informational(message []byte, data map[string][]byte)
func Debug(message []byte, data map[string][]byte)
```

The logger name is set automatically to the function's logical name. Each function has one logger shared across replicas. Logs are flushed on a timer and before every exit (including panics). The function can also call `log.Flush()` explicitly.

**Example:**

```go
log.Informational([]byte("order received"), map[string][]byte{
    "orderId": orderID,
    "size":    []byte("42"),
})

log.Error([]byte(err.Error()), nil)
```

## stats -- Metrics and counters

**Import:** `github.com/asymmetric-effort/zombie/sdk/stats`

### stats.CreateKey

```go
func CreateKey[T Emittable](name []byte) *Key[T]
```

Creates a typed stats key. The name is converted to a byte slice once and reused. Supported types: all integer types (`int`, `int8` through `int64`, `uint8` through `uint64`), `float32`, `float64` and `bool`.

```go
func (k *Key[T]) Emit(value T)
```

Records a value for the key.

**Example:**

```go
latency := stats.CreateKey[float64]([]byte("request_latency_ms"))

// In a request handler:
start := time.Now()
// ... handle request ...
latency.Emit(float64(time.Since(start).Milliseconds()))
```

### stats.CreateCounter

```go
func CreateCounter[T CounterInt](name []byte) *Counter[T]
```

Creates a typed counter. Supported types: `int32`, `int64`, `uint32`, `uint64`.

**Methods:**

```go
func (c *Counter[T]) Increment() error       // +1
func (c *Counter[T]) Decrement() error       // -1
func (c *Counter[T]) Add(v T) error          // +v
func (c *Counter[T]) Subtract(v T) error     // -v
func (c *Counter[T]) Multiply(v T) error     // *v
func (c *Counter[T]) Divide(v T) error       // /v
func (c *Counter[T]) Peek() T                // current value
```

All arithmetic methods return `ErrWraparound` on overflow/underflow. `Divide` returns `ErrDivideByZero` if the divisor is zero.

**Example:**

```go
processed := stats.CreateCounter[int64]([]byte("orders_processed"))

// In a request handler:
if err := processed.Increment(); err != nil {
    log.Error([]byte("counter overflow"), nil)
}

current := processed.Peek()
```

### Stats flush

Stats are flushed on a timer and before every exit. The function can also call `stats.Flush()` explicitly. If the flush channel is full, stats are dropped without blocking.

## cfg -- Key/value configuration

**Import:** `github.com/asymmetric-effort/zombie/sdk/cfg`

Each function has at most one namespace, shared by all its replicas. A function cannot access another function's namespace.

```go
func Get(key []byte) ([]byte, error)        // returns ErrNotFound if missing
func Set(key []byte, value []byte) error     // returns ErrConflict on conflict
func Delete(key []byte) error                // returns ErrNotFound if missing
func List() ([][]byte, error)                // key names only, excludes secrets
```

Keys and values are byte slices. Each namespace has its own Merkle tree and versioning. Concurrent writes from different replicas that change the same key are resolved by the same merge rules as the platform configuration: one wins and the other rolls back.

Rate limits apply per replica (`cfg.replica_rate_limit`) and per namespace (`cfg.namespace_rate_limit`), both set in zombie.yaml.

**Example:**

```go
// Store a value
err := cfg.Set([]byte("lastProcessed"), []byte("2026-12-23"))

// Read it back
val, err := cfg.Get([]byte("lastProcessed"))
if errors.Is(err, cfg.ErrNotFound) {
    // key does not exist
}

// List all keys (excludes secrets)
keys, err := cfg.List()

// Delete
err = cfg.Delete([]byte("lastProcessed"))
```

## secrets -- Secret management

**Import:** `github.com/asymmetric-effort/zombie/sdk/secrets`

```go
func Get(name []byte) (*Value, error)                // returns ErrNotFound if missing
func Set(name []byte, value *Value, encrypt bool) error
func List() ([][]byte, error)                        // names only, no values
```

Encryption and decryption occur in zombie-cfg. The keys are never exposed to the function.

### secrets.Value

`Value` wraps a byte slice holding the plain text of a secret.

```go
func NewValue(data []byte) *Value       // copies the data
func (v *Value) Bytes() ([]byte, error) // returns ErrDestroyed if destroyed
func (v *Value) Destroy()               // overwrites bytes with zeros
func (v *Value) IsDestroyed() bool
func (v *Value) Copy() *Value           // shares underlying state
```

All copies of a Value share the same bytes and state. If one copy is destroyed, all are destroyed.

**Important:** Call `Destroy` when done (usually with `defer`). The decorator also calls `DestroyAll` before every exit as a backstop.

**Example:**

```go
val, err := secrets.Get([]byte("dbPassword"))
if err != nil {
    return err
}
defer val.Destroy()

password, err := val.Bytes()
if err != nil {
    return err
}
// use password...
```

## zombie -- Goroutine management

**Import:** `github.com/asymmetric-effort/zombie/sdk/zombie`

```go
func Go(f func())
```

Runs a function in a new goroutine. A panic in it becomes an error that ends the invocation instead of crashing the process. **Functions must use `zombie.Go` instead of `go` statements.** The linter rejects bare `go` statements.

The invocation ends when the entry point function returns. Goroutines that still run stop with it, so the function must wait for any goroutines it needs.

**Example:**

```go
func ProcessBatch() error {
    items, err := request.Read()
    if err != nil {
        return err
    }

    var wg sync.WaitGroup
    results := make(chan []byte, 10)

    for _, item := range splitItems(items) {
        wg.Add(1)
        item := item
        zombie.Go(func() {
            defer wg.Done()
            results <- process(item)
        })
    }

    zombie.Go(func() {
        wg.Wait()
        close(results)
    })

    for r := range results {
        if err := response.Write(r); err != nil {
            return err
        }
    }
    return nil
}
```

## Decorator lifecycle

The SDK decorator wraps every function call and handles:

1. Creates context and channels in its own scope (not visible to the author)
2. Binds them to internal SDK packages so `request.Read`, `response.Write` and `zombie.Go` work
3. Starts goroutines that move data between Unix sockets and channels
4. Runs the entry point in a goroutine; first result (return or panic) ends the invocation
5. Logs errors, sends response or error, destroys secret values, flushes logs and stats
6. Returns exit code: 0 for nil, non-zero for error

Before every exit, including panics:

- Logs and stats are flushed
- All secret Values are destroyed (bytes overwritten with zeros)
- The response or error is sent to the caller
