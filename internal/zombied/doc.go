// Package zombied implements the zombied daemon runtime.
//
// zombied has two parts: the launcher (runs on the host, in internal/launcher)
// and the runtime (runs inside the zombied container, in this package). The
// runtime creates function containers nested inside its own container,
// manages Unix sockets per replica, enforces resource limits, handles egress
// networking, and retries failed requests.
package zombied
