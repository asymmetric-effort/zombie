// Package cron implements the zombie-cron decentralized scheduler.
//
// zombie-cron runs on every host and coordinates with other zombie-cron
// instances to ensure scheduled functions run exactly once. It uses
// quorum-based claims to prevent duplicate executions and survives host
// failures and network partitions.
//
// The scheduler reads schedules from zombie-cfg, ranks hosts deterministically
// by hashing (function ID, scheduled time, host ID), acquires claims through
// quorum grants, records invocations on a quorum, and handles failures and
// retries.
package cron
