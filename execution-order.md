# Story Execution Order

Stories are grouped into phases. All stories within a phase can run in parallel. A phase starts only after all stories in its prerequisite phases are complete.

## Phase 1 — Foundation

| Story | Epic | Title |
|-------|------|-------|
| #3 | 1 | Repository Structure and Go Module |
| #4 | 1 | tools help |
| #5 | 1 | tools lint |
| #6 | 1 | tools build |
| #7 | 1 | tools test |
| #8 | 1 | tools e2e |
| #9 | 1 | tools cover |
| #10 | 1 | tools changes |
| #11 | 1 | tools hooks |
| #12 | 1 | Gap Analysis Audit (Epic 1) |

Sequential within Epic 1. No parallelism.

## Phase 2 — Proto, libcoffin core, CI/CD

Starts after Phase 1. Epics 2 (stories 2.1–2.6), 3, and 15 can run in parallel.

| Story | Epic | Title | Notes |
|-------|------|-------|-------|
| #18 | 3 | Frame Protocol Proto | |
| #21 | 3 | Log and Stats Protos | after #18 |
| #24 | 3 | Inter-Host gRPC Service Protos | after #21 |
| #26 | 3 | Function-to-Function Call Contract | after #24 |
| #29 | 3 | Code Generation and Compilation | after #26 |
| #33 | 3 | Gap Analysis Audit (Epic 3) | after #29 |
| #14 | 2 | CMake Build System and Project Scaffolding | parallel with Epic 3 |
| #16 | 2 | OCI Bundle and Container Lifecycle | after #14 |
| #20 | 2 | Namespaces and Root Filesystem | after #16 |
| #25 | 2 | Resource Limits and Security Lockdown | after #20 |
| #30 | 2 | File Descriptor Passing and Nested Containers | after #25 |
| #35 | 2 | C Interface and Go Bindings | after #30 |
| #124 | 15 | CI Workflow | parallel with Epics 2 and 3 |
| #126 | 15 | Dependabot and CodeQL | after #124 |
| #128 | 15 | Release Workflow | after #126 |
| #129 | 15 | Gap Analysis Audit (Epic 15) | after #128 |

## Phase 3 — libcoffin observability, zombie-logs, zombie-stats

Starts after Epic 3 is complete. Epic 2 Story 2.7 needs Epic 3 Story 3.5. Epics 4 and 5 can run in parallel.

| Story | Epic | Title | Notes |
|-------|------|-------|-------|
| #39 | 2 | Observability Interface | blocked by #29 (Story 3.5) |
| #40 | 2 | Gap Analysis Audit (Epic 2) | after #39 |
| #22 | 4 | Unix Socket Listener and Rate Limiting | parallel with Epic 2 completion and Epic 5 |
| #27 | 4 | Logger Pipeline and Parquet Writing | after #22 |
| #31 | 4 | Retention and Restart Persistence | after #27 |
| #36 | 4 | Health Check and Metrics Endpoints | after #31 |
| #37 | 4 | Gap Analysis Audit (Epic 4) | after #36 |
| #23 | 5 | Unix Socket Listener and Rate Limiting | parallel with Epic 4 |
| #28 | 5 | Namespace Routing and Parquet Writing | after #23 |
| #32 | 5 | Retention and Restart Persistence | after #28 |
| #34 | 5 | Health Check and Metrics Endpoints | after #32 |
| #38 | 5 | Gap Analysis Audit (Epic 5) | after #34 |

## Phase 4 — Zombie SDK

Starts after Epics 3, 4, and 5 are complete.

| Story | Epic | Title |
|-------|------|-------|
| #42 | 6 | sdk/internal and Decorator (sdk/runtime) |
| #45 | 6 | sdk/zombie (zombie.Go) |
| #48 | 6 | sdk/request and sdk/response |
| #51 | 6 | sdk/log |
| #54 | 6 | sdk/stats |
| #57 | 6 | sdk/cfg |
| #61 | 6 | sdk/secrets |
| #64 | 6 | Trusted Root CA Certificates |
| #66 | 6 | Gap Analysis Audit (Epic 6) |

Sequential within Epic 6.

## Phase 5 — zombie-cfg

Starts after Epic 6 is complete.

| Story | Epic | Title |
|-------|------|-------|
| #47 | 7 | Fast Map Table |
| #49 | 7 | Merkle Tree and Key/Value Store |
| #52 | 7 | Versioning, Branches and Merges |
| #55 | 7 | Gossip Protocol |
| #59 | 7 | Change Locks |
| #60 | 7 | Tombstones and Host Recovery |
| #63 | 7 | Network Partition Recovery |
| #65 | 7 | Function Namespaces |
| #67 | 7 | Encrypted Secret Storage |
| #68 | 7 | Apply History and Schedule Records |
| #69 | 7 | Health Check and Cluster Stats |
| #70 | 7 | Gap Analysis Audit (Epic 7) |

Sequential within Epic 7.

## Phase 6 — zombie-hub

Starts after Epic 7 is complete.

| Story | Epic | Title |
|-------|------|-------|
| #46 | 8 | Binary Storage and Upload |
| #50 | 8 | Gossip Replication and Binary Diffs |
| #53 | 8 | Quorum-Based Version Switching |
| #56 | 8 | Rollback and Older Version Storage |
| #58 | 8 | Binary Availability Reporting and Health Check |
| #62 | 8 | Gap Analysis Audit (Epic 8) |

Sequential within Epic 8.

## Phase 7 — zombied

Starts after Epics 2 and 8 are complete (Epic 2 for libcoffin, Epic 8 for zombie-hub).

| Story | Epic | Title |
|-------|------|-------|
| #72 | 9 | Launcher and Service Container Management |
| #73 | 9 | Function Container Lifecycle |
| #75 | 9 | Resource Limits |
| #78 | 9 | Egress Networking |
| #81 | 9 | Retry Logic and Restart Recovery |
| #84 | 9 | Health Check and Log/Stats Forwarding |
| #89 | 9 | Gap Analysis Audit (Epic 9) |

Sequential within Epic 9.

## Phase 8 — zombie-edge and zombie-cron

Starts after Epic 9 is complete. Epics 10 and 11 can run in parallel.

| Story | Epic | Title | Notes |
|-------|------|-------|-------|
| #77 | 10 | TLS Termination and Protocol Handling | parallel with Epic 11 |
| #80 | 10 | Virtual Host Routing | after #77 |
| #83 | 10 | Raw TCP and UDP | after #80 |
| #86 | 10 | TLS Certificate Management | after #83 |
| #88 | 10 | Rate Limits and Request Size Limits | after #86 |
| #91 | 10 | Host Selection and Fast Map | after #88 |
| #93 | 10 | Retry Logic | after #91 |
| #95 | 10 | Function-to-Function Calls | after #93 |
| #96 | 10 | Health Check Endpoint | after #95 |
| #97 | 10 | Gap Analysis Audit (Epic 10) | after #96 |
| #79 | 11 | Schedule Reading and Host Ranking | parallel with Epic 10 |
| #82 | 11 | Claim Acquisition and Quorum Grants | after #79 |
| #85 | 11 | Invocation Recording and Execution | after #82 |
| #87 | 11 | Claim Renewal and Expiry | after #85 |
| #90 | 11 | Retries and Failure Handling | after #87 |
| #92 | 11 | Persistence, Fast Map and Health Check | after #90 |
| #94 | 11 | Gap Analysis Audit (Epic 11) | after #92 |

## Phase 9 — Zombie CLI

Starts after Epics 2, 3, 6, 7, 8, 9, 10, and 11 are all complete.

| Story | Epic | Title |
|-------|------|-------|
| #100 | 12 | CLI Framework and Help |
| #102 | 12 | zombie init |
| #105 | 12 | zombie join |
| #108 | 12 | zombie plan |
| #112 | 12 | zombie apply |
| #113 | 12 | zombie apply logs |
| #116 | 12 | zombie lock/unlock and function lock/unlock |
| #119 | 12 | zombie secret set/get |
| #123 | 12 | zombie backup |
| #125 | 12 | zombie restore |
| #127 | 12 | zombie dev build |
| #130 | 12 | zombie dev lint, test, local |
| #131 | 12 | Gap Analysis Audit (Epic 12) |

Sequential within Epic 12.

## Phase 10 — Host Lifecycle, zombie.yaml Validation

Starts after Epic 12 is complete. Epics 13 and 14 can run in parallel.

| Story | Epic | Title | Notes |
|-------|------|-------|-------|
| #101 | 13 | Host Removal Drain Sequence | parallel with Epic 14 |
| #104 | 13 | Host Availability | after #101 |
| #107 | 13 | Blue-Green Upgrade Setup | after #104 |
| #110 | 13 | Upgrade Schedule Continuity | after #107 |
| #114 | 13 | Upgrade Cutover and Health Verification | after #110 |
| #117 | 13 | Upgrade Failure Handling and Version Constraints | after #114 |
| #121 | 13 | Gap Analysis Audit (Epic 13) | after #117 |
| #106 | 14 | Schema Parsing and Version Validation | parallel with Epic 13 |
| #109 | 14 | Key Validation and Defaults | after #106 |
| #111 | 14 | Function Name and Source Validation | after #109 |
| #115 | 14 | Network Rule Validation | after #111 |
| #118 | 14 | Schedule, Runtime and Host Validation | after #115 |
| #120 | 14 | Gap Analysis Audit (Epic 14) | after #118 |
