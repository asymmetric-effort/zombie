// Package stats implements the zombie-stats metrics collection service.
//
// zombie-stats receives protobuf stats messages from all services and functions
// on a host over separate Unix sockets. Each socket has its own configurable rate
// limit. Stats are organized by namespace (one per function and one per service)
// and written as Parquet files. Files older than the retention time are deleted
// automatically. The service exposes health check and metrics endpoints.
package stats
