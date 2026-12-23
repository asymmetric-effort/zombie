// Package cfg implements the zombie-cfg configuration store.
//
// zombie-cfg is a distributed configuration store that uses Merkle trees for
// data integrity, gossip for replication between hosts, and multiple lock
// types (quorum, host, operator, function) to ensure configuration consistency.
//
// Sub-packages:
//
//   - fastmap: In-memory fast map table with TTL-based expiry
//   - merkle: Merkle tree and persistent key/value store
//   - version: Versioning, branches, and merge conflict resolution
//   - gossip: Gossip protocol for inter-host state exchange
//   - lock: Change locks (quorum, host, operator, function)
//   - tombstone: Host tombstoning and recovery
//   - partition: Network partition detection and recovery
//   - namespace: Per-function configuration namespaces
//   - secret: Encrypted secret storage with AES-256-GCM
//   - history: Apply history and schedule records
//   - health: Health check endpoint and cluster stats
package cfg
