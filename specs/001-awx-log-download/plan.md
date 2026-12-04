# Implementation Plan: AWX/AAP/Ascender Job & Workflow Log Downloader

**Branch**: `001-awx-log-download` | **Date**: 2026-12-04 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/001-awx-log-download/spec.md`

## Summary

`awxlog` is a read-only Go command-line tool built on cobra and viper. It downloads job and workflow runs from several AWX, AAP and Ascender servers into the stable tree `<server>/<org>/<project>/<top-level id>/<job id>/<targets>`, using `_workflows` as the project folder for workflows. The targets for each run are:
- the full plain-text log;
- job details;
- extra variables;
- host summaries;
- an event stream;
- a fixed-schema `summary.json` that people and analysis agents can read.

**Commands**:
- `update` downloads everything in a time window across servers. The window defaults to the last 7 days.
- `get` downloads a single job or workflow.
- `list` shows the downloaded workflows and jobs from the local tree only.
- `ping` checks connectivity, TLS and authentication.

**Key behaviours**:
- **Token file**: a visible `awxlog.pending` marks a folder that is not final or not complete. A folder without it is reused as-is.
- **Safe writes**: files are written atomically, and a per-folder lock stops two copies of the tool from writing the same run.
- **TLS**: each server can have its own CA, or skip verification with a warning.
- **Retries**: failed requests are retried with backoff.

GitHub Actions cover linting, tests on three operating systems, vulnerability scanning, CodeQL and GoReleaser releases.

## Technical Context

**Language/Version**: Go 1.26+ (`go.mod` `go 1.26.0`). The plan originally said 1.25, but the current `golang.org/x/{sys,sync,text}` and `gofrs/flock` releases require Go 1.26. CI and releases use the latest 1.26 patch release (`check-latest`), so standard-library security fixes are included.

**Primary Dependencies**:
- `spf13/cobra` and `spf13/viper` (CLI and configuration);
- `gofrs/flock` (folder locking);
- `golang.org/x/sync/errgroup` (bounded concurrency);
- `golang.org/x/text/unicode/norm` (name normalisation);
- standard library `net/http`, `crypto/tls`, `log/slog` and `encoding/json`.

There is no third-party HTTP or retry library (R5).

**Storage**: The local filesystem only: JSON, JSONL and text files in the run tree. There is no database or index file (R8).

**Testing**:
- `go test -race`;
- a fake AWX server built on `httptest.NewTLSServer` with fixtures in `testdata/`;
- JSON-schema validation of `summary.json` (`santhosh-tekuri/jsonschema/v6`). It is used in tests and also by the hidden `list --validate-summaries` flag, so it is a runtime dependency. The schema is embedded from `internal/summary/schema/summary-v1.json`, a copy of `contracts/summary.schema.json`;
- an optional live end-to-end test controlled by environment variables.

**Target Platform**: linux, darwin and windows, on amd64 and arm64. Each build is a single static binary (`CGO_ENABLED=0`).

**Project Type**: CLI tool (single Go module)

**Performance Goals**:
- one run with a log under 10 MB downloads in under 1 minute (SC-001);
- 500 runs across 3 servers complete unattended (SC-002);
- a repeat run with nothing new takes under 10% of the first run's time (SC-003).

**Constraints**:
- logs and events are streamed, so memory stays constant regardless of log size;
- the tool never sends a write request to a server (read-only);
- no secrets appear in output or logs;
- TLS is verified by default;
- the tool works over unstable links (retries, idle timeouts).

**Scale/Scope**: About 2 to 10 servers, up to thousands of runs per window, and single logs of hundreds of MB. The scope is 5 subcommands.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

`.specify/memory/constitution.md` is still the unfilled template, so there are no ratified principles to check against.

**Result: PASS, with no gates.** The design follows the usual defaults anyway: CLI text in and out with JSON output, tests written alongside the code, and a single module with no extra layers. Running `/speckit-constitution` is recommended so that later features have real gates.

*Post-design re-check (after Phase 1)*: PASS. The design adds no projects, services or patterns that need justifying.

## Project Structure

### Documentation (this feature)

```text
specs/001-awx-log-download/
├── plan.md                  # This file
├── research.md              # Phase 0: decisions R1–R17
├── data-model.md            # Phase 1: entities, folder contents, token state machine
├── quickstart.md            # Phase 1: validation scenarios
├── contracts/
│   ├── cli.md               # command, flag, output and exit-code contract
│   ├── config.md            # config file contract
│   └── summary.schema.json  # summary.json schema (v1)
├── checklists/requirements.md
└── tasks.md                 # Phase 2 (/speckit-tasks), not created here
```

### Source Code (repository root)

```text
main.go                       # calls cmd.Execute(); version variables set by ldflags
cmd/
├── root.go                   # root command, persistent flags, viper init, slog setup
├── update.go                 # awxlog update
├── get.go                    # awxlog get job|workflow
├── list.go                   # awxlog list
├── ping.go                   # awxlog ping
├── version.go                # awxlog version
└── *_test.go                 # command-level tests against the fake server
internal/
├── config/                   # ServerConfig loading, validation, secret resolution
├── awx/                      # API client: TLS, auth RoundTripper, retry, pagination,
│                             #   base-path detection, typed calls (jobs, workflow_jobs, events…)
├── resolve/                  # time-window query, finding the top-level run, de-duplication
├── layout/                   # name cleaning, path building, reuse of existing folders by glob
├── store/                    # atomic writes, token file, flock, reuse/refresh decision
├── fetch/                    # downloads one top-level run (workflow + children / job), streaming
├── summary/                  # builds summary.json from details, host summaries and event stream
├── report/                   # RequestReport, table/JSON rendering, exit-code mapping
├── listing/                  # walks the local tree to produce ListEntry rows (for list)
├── timeparse/                # --since/--until parsing (RFC 3339, dates, 7d/2w durations)
└── version/                  # version, commit and date variables
internal/awx/fake/            # test-only fake AWX/AAP server (httptest, TLS, fault injection)
testdata/                     # API fixtures: jobs, workflows, events, host summaries
test/e2e/                     # optional live test (build tag e2e / env-gated)
.github/
├── workflows/ci.yml          # lint, vet, test matrix (race and coverage), build, govulncheck
├── workflows/release.yml     # GoReleaser on v* tags
├── workflows/codeql.yml
└── dependabot.yml
.goreleaser.yaml              # cross builds, archives, checksums, SBOM, changelog, optional nfpm
.golangci.yml
Makefile                      # build, test, lint, snapshot release
README.md                     # usage, config, layout, token semantics
```

**Structure Decision**: This is a single Go module using the standard cobra layout. `cmd/` holds only command wiring. All logic is in focused `internal/` packages so that each can be unit-tested and none forms a public API. The data flow is:

```text
cmd → config → awx client → resolve → (per top-level run, errgroup) fetch → layout + store + summary → report
```

`list` uses only `listing`, which depends on `layout` and `summary` types, and never touches the network.

## Implementation notes per requirement

| Requirement | Where | Key point |
|---|---|---|
| FR-001–002 | `config`, `awx` | Named servers; base path detected (R2) |
| FR-003–005 | `awx` (transport) | Per-server `tls.Config`; WARN on skip-verify (R4) |
| FR-006 | `awx` (retry) | Exponential backoff with jitter; honours `Retry-After` (R5) |
| FR-007–008 | `config`, `awx`, slog handler | Secrets from env or file; redacting handler (R3) |
| FR-009, 009a–c | `resolve`, `timeparse`, `cmd/update` | Defaults to a 7-day window (R13) |
| FR-010–011 | `fetch`, `summary` | Targets streamed to disk (R6, R11, R12) |
| FR-012–014 | `layout` | `_workflows`, placeholders, glob reuse (R8) |
| FR-015, 015a–d | `store` | Token state machine and atomic writes (R9, R10) |
| FR-016 | `summary` | Schema v1 in [contracts/summary.schema.json](./contracts/summary.schema.json) |
| FR-017–019 | `report`, `cmd` | Per-server totals; exit codes 0/1/2/3 (R14); keeps going after errors |
| FR-020 | `listing`, `cmd/list` | Offline, filterable, `table`/`json`/`name` |

## Complexity Tracking

No constitution violations to justify.
