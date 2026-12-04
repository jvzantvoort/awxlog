---

description: "Task list for awxlog: AWX/AAP/Ascender job & workflow log downloader"
---

# Tasks: AWX/AAP/Ascender Job & Workflow Log Downloader

**Input**: Design documents from `/specs/001-awx-log-download/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/ (cli.md, config.md, summary.schema.json), quickstart.md

**Tests**: These are included. You asked for CI testing, and [quickstart.md](./quickstart.md) maps each acceptance scenario to an automated test against the fake AWX server. Within each story, write the test tasks first and check that they fail.

**Organization**: Tasks are grouped by the user stories in spec.md (US1 to US5). The `list` command (FR-020) is grouped with US5, because it serves the same "consume the downloaded data" journey.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: Which user story the task belongs to (US1 to US5)
- Paths are relative to the repository root. Go module: `github.com/jvzantvoort/awxlog`. Layout follows plan.md "Source Code".
- References such as `R9` point to sections in [research.md](./research.md). References such as `data-model.md TokenFile.reason` point to the canonical field definition. Follow the cited definition and do not re-derive it.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Module, tooling and CI skeleton.

- [X] T001 Initialise the Go module `github.com/jvzantvoort/awxlog` with `go 1.25` in go.mod. Add the dependencies `github.com/spf13/cobra`, `github.com/spf13/viper`, `github.com/gofrs/flock`, `golang.org/x/sync`, `golang.org/x/text` and (test only) `github.com/santhosh-tekuri/jsonschema/v6`, then run `go mod tidy`.
- [X] T002 Create the directory skeleton from plan.md: `cmd/`, `internal/{config,awx,awx/fake,resolve,layout,store,fetch,summary,report,listing,timeparse,version}/`, `testdata/` and `test/e2e/`, each package with a `doc.go` that has a one-line package comment.
- [X] T003 [P] Create internal/version/version.go with the variables `Version="dev"`, `Commit="none"` and `Date="unknown"`, set by `-ldflags -X`, plus `String()` that returns `awxlog <version> (<commit>, <date>, <go version>)`.
- [X] T004 [P] Create .golangci.yml (golangci-lint v2). Enable `govet`, `staticcheck`, `errcheck`, `ineffassign`, `unused`, `gosec`, `revive`, `misspell`, `gofumpt` and `goimports`, with `local-prefixes: github.com/jvzantvoort/awxlog`.
- [X] T005 [P] Create a Makefile with the targets `build` (ldflags from `git describe`), `test` (`go test -race -coverprofile=coverage.out ./...`), `lint`, `vuln` (`govulncheck ./...`), `snapshot` (`goreleaser release --snapshot --clean`) and `clean`.
- [X] T006 [P] Create .github/workflows/ci.yml, triggered on push and pull_request, with `permissions: contents: read`. Jobs (R16):
  - `lint`: golangci-lint-action v2 config.
  - `test`: matrix {ubuntu-latest, macos-latest, windows-latest} × go {stable, oldstable}. Runs `go vet ./...` and `go test -race -coverprofile`, and uploads coverage as an artifact from ubuntu/stable.
  - `build`: `go build ./...` with `CGO_ENABLED=0`.
  - `govulncheck`: `golang/govulncheck-action`.
- [X] T007 [P] Create .gitignore covering `bin/`, `dist/`, `coverage.out` and local `*.token`.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Config, the base API client, layout, atomic storage, the fake server and the root command. Every story depends on these.

**⚠️ CRITICAL**: No user story work can start until this phase is complete.

### Configuration

- [X] T008 Implement the `ServerConfig` and global `Config` structs in internal/config/config.go, with the fields from data-model.md ServerConfig and these defaults:
  - `data-model.md ServerConfig.type` defaults to `auto`;
  - `data-model.md ServerConfig.timeout` defaults to `60s`;
  - `data-model.md ServerConfig.retries` defaults to `5`;
  - `data-model.md ServerConfig.enabled` defaults to true;
  - globals: `output_dir` `.` and `concurrency` 4.
- [X] T009 Implement `Validate()` in internal/config/validate.go. It checks:
  - `data-model.md ServerConfig.name` against its pattern;
  - `data-model.md ServerConfig.url` must be absolute http(s), and a plain-http URL is flagged for WARN;
  - `data-model.md ServerConfig.type` is in its enum;
  - `data-model.md ServerConfig.retries` is ≥ 0;
  - exactly one auth source, following `data-model.md ServerConfig.token`/`token_env`/`token_file` and `data-model.md ServerConfig.username`/`password`/`password_env`.

  Each error must name the server and the field (contracts/config.md "Rules").
- [X] T010 Implement secret resolution in internal/config/secrets.go.
  - Precedence follows `data-model.md ServerConfig.token_env` > `token_file` > `token` (R3).
  - Expand `~` in paths.
  - Return a WARN when the config file contains a literal `token` or `password` and its mode is group- or world-readable.
- [X] T011 Implement `Load(v *viper.Viper)` in internal/config/load.go:
  - XDG path resolution;
  - the `AWXLOG_` env prefix for global keys only;
  - `--config` override;
  - `EnabledServers()` and `Select(names []string)`, which returns an error for an unknown name.
- [X] T012 [P] Write unit tests in internal/config/config_test.go covering every validation rule from T009, secret precedence from T010, permission warnings, and the server-selection behaviour.

### API client (base)

- [X] T013 Implement the transport in internal/awx/transport.go:
  - a per-server `http.Transport` with `tls.Config{MinVersion: TLS12}` and the system root pool (verification ON in this phase);
  - `ProxyFromEnvironment`, with the proxy taken from `data-model.md ServerConfig.proxy` when it is set;
  - an auth `RoundTripper` that sets `Authorization: Bearer` or Basic. It must never log header values.
- [X] T014 Implement the `Client` in internal/awx/client.go:
  - `New(cfg ServerConfig)` and `getJSON(ctx, path, query, out)`;
  - `getStream(ctx, path, query) (io.ReadCloser, error)`;
  - a typed `APIError{Server, Status, Path}`, with `IsNotFound` and `IsAuth` helpers;
  - a per-request timeout from `data-model.md ServerConfig.timeout`.
- [X] T015 Implement pagination in internal/awx/paginate.go: generic `Paginate[T](ctx, c, path, query, fn func(T) error)`. It uses `page_size=200`, follows absolute or relative `next` links, and stops early when `fn` returns an error.
- [X] T016 Implement base-path detection in internal/awx/detect.go:
  - Probe `/api/v2/ping/`. On a 404 or a redirect, fall back to `/api/controller/v2/ping/`.
  - `data-model.md ServerConfig.api_path` overrides detection.
  - Cache the detected path per client.
  - Read `config/` to fill `ServerType` and `ServerVersion` (R2).
- [X] T017 Define the remote types in internal/awx/types.go: `UnifiedJob`, `Job`, `WorkflowJob`, `WorkflowNode`, `HostSummary` and `Event` (as `json.RawMessage` plus decoded `counter`, `event`, `host_name`, `task`, `play`, `role`, `event_data.res.msg` and `failed`/`ignore_errors`), and `SummaryFields`. Add the method `Run()` mapping to the unified Run with the fields of data-model.md Run.
- [X] T018 Implement `IsFinal(status)` in internal/awx/status.go, following `data-model.md Run.status` (final = successful, failed, error, canceled). Validate `data-model.md Run.kind` against its enum. Add a table test in internal/awx/status_test.go.

### Fake server (test infrastructure)

- [X] T019 Implement the fake AWX server in internal/awx/fake/server.go:
  - `httptest.NewTLSServer` serving `/api/v2/` and, as an option, the `/api/controller/v2/` prefix;
  - fixture registration (`AddJob`, `AddWorkflow`, `SetStatus`);
  - pagination with `next`;
  - per-path request counters (`Hits(path)`);
  - a token check that returns 401 on mismatch.
- [X] T020 [P] Add fault injection to internal/awx/fake/faults.go: `FailNext(path, status, n)`, `DropConnection(path, n)`, `RetryAfter(path, seconds)`, `Plain HTTP` mode, and access to the self-signed CA PEM for tests.
- [X] T021 [P] Create fixtures in testdata/:
  - `job_1234_successful/` with `job.json`, `stdout.txt`, `host_summaries.json` and `events.json`;
  - `job_2000_failed/`, with failed and unreachable hosts and `runner_on_failed` events, including one with `ignore_errors: true`;
  - `workflow_5000/` with children 5001, 5002 and 5003, one node `do_not_run`;
  - `workflow_6000_nested/` with a nested workflow 6100 and its jobs;
  - `adhoc_7000/`, with no project.

### Layout and storage

- [X] T022 Implement name cleaning in internal/layout/sanitize.go, following R8: NFC normalisation, replace `/\:*?"<>|` and control characters with `_`, trim spaces and dots, cut to 80 bytes on a rune boundary, add a `_` suffix to Windows reserved names, and map an empty result to `_unnamed`.
- [X] T023 Implement path building in internal/layout/path.go:
  - `TopDir(root, server, org, project, topID)` and `RunDir(top, id)`;
  - the placeholders `_no_organisation`, `_no_project` and `_workflows` (FR-012a);
  - `FindExisting(root, server, topID)`, which globs `<root>/<server>/*/*/<topID>` and reuses the folder when there is exactly one match (R8).
- [X] T024 [P] Write unit tests in internal/layout/layout_test.go: a sanitiser table (unicode, reserved names, long names, empty names), placeholder paths, and `FindExisting` reusing a folder after a rename.
- [X] T025 Implement atomic writes in internal/store/atomic.go:
  - `WriteFileAtomic(path, data)` and `WriteStreamAtomic(path, r io.Reader)`;
  - both write `<name>.tmp`, `fsync`, then `rename`, and remove the tmp file on error;
  - `WriteJSONAtomic(path, v)` writes indented output.
- [X] T026 Implement folder locking in internal/store/lock.go: `TryLock(dir) (unlock func(), ok bool, err error)`, using `gofrs/flock` on `<dir>/.awxlog.lock` (non-blocking).
- [X] T027 [P] Write unit tests in internal/store/atomic_test.go and internal/store/lock_test.go: no partial file is visible after a simulated writer error, and a second `TryLock` on the same folder returns `ok=false`.

### CLI root and reporting

- [X] T028 Implement the root command in cmd/root.go and main.go. Persistent flags per contracts/cli.md "Global flags", bound to viper. A slog handler writes to stderr (text or JSON) and redacts any attribute whose key is `authorization`, `token` or `password`. `Execute()` maps errors to exit codes per R14.
- [X] T029 [P] Implement `awxlog version` in cmd/version.go: plain output, plus `-o json` with `version`, `commit`, `date` and `go`.
- [X] T030 Implement the report types in internal/report/report.go, following data-model.md RequestReport:
  - `RequestReport`, server entries and run entries;
  - `data-model.md RequestReport.runs[].outcome` limited to `downloaded|refreshed|reused|pending|failed|locked`;
  - the method `ExitCode()` implementing R14 (0/1/3; code 2 is reserved for config and usage errors raised in cmd).
- [X] T031 [P] Implement report output in internal/report/render.go: a table (`SERVER ID KIND OUTCOME STATUS PATH`, then one totals line per server, per contracts/cli.md `update`) and JSON.

**Checkpoint**: Config loads and validates, the client talks to the fake server over verified TLS, and the layout and atomic storage are tested. Stories can start.

---

## Phase 3: User Story 1 - Download a single job or workflow by number (Priority: P1) 🎯 MVP

**Goal**: `awxlog get job|workflow ID -s SERVER` writes the full target set into `<server>/<org>/<project>/<top>/<job>/`.

**Independent Test**: Run `get job 1234` against the fake server. Then `testdata`-equivalent targets exist in `srv/Org/proj/1234/1234/`. Run `get workflow 5000`: the workflow files plus the folders `5001/`, `5002/` and `5003/` exist. `get job 9999` exits with code 1 and creates no folders (quickstart US1-1 to US1-3).

### Tests for User Story 1 ⚠️

- [X] T032 [P] [US1] Write an integration test in cmd/get_test.go for US1-1: a standalone finished job gives the folder `srv/Org/proj/1234/1234/` containing every file in data-model.md RunFolder for kind `job` (except `awxlog.pending`).
- [X] T033 [P] [US1] Write an integration test in cmd/get_test.go for US1-2: workflow 5000 gives `srv/Org/_workflows/5000/{workflow.json,workflow_nodes.json,summary.json}` plus child folders 5001 to 5003. The `do_not_run` node gets no folder.
- [X] T034 [P] [US1] Write an integration test in cmd/get_test.go for US1-3: an unknown job gives exit code 1, the message `server "<name>": job 9999 not found`, and no folders under the root.
- [X] T035 [P] [US1] Write an integration test in cmd/get_test.go for these edge cases: an ad hoc command with no project goes to `_no_project`, and `get job 5002` (a workflow child) downloads the whole workflow 5000 and prints the child's path.

### Implementation for User Story 1

- [X] T036 [P] [US1] Implement the typed fetch calls in internal/awx/jobs.go:
  - `GetUnifiedJob(id)`, `GetJob(id)` and the other kinds (R6 table);
  - `StreamStdout(kind, id)` using `format=txt_download`;
  - `HostSummaries(id)`;
  - `StreamEvents(kind, id, afterCounter, fn)` with `order_by=counter` and `counter__gt`.
- [X] T037 [P] [US1] Implement the workflow calls in internal/awx/workflows.go: `GetWorkflowJob(id)`, `WorkflowNodes(id)` and `ParentWorkflowOf(jobID)` (using `source_workflow_job`, falling back to `workflow_job_nodes/?job=`).
- [X] T038 [US1] Implement top-level resolution in internal/resolve/toplevel.go: `ResolveTop(ctx, client, kind, id)`. It walks parents to the root (R7), memoises results per command, and returns a TopLevelRun as defined in data-model.md TopLevelRun.
- [X] T039 [US1] Implement the basic summary builder in internal/summary/summary.go. It fills the identity, timing and template fields required by contracts/summary.schema.json (`schema_version` 1, `server`, `server_type`, `id`, `kind`, `status`, `final`, `organization`, `project`, `template`, `started`, `finished`, `elapsed_seconds`, `top_level_id`, `parent_workflow_id`, `targets`, `downloaded_at`, `tool_version`). Failure details are left empty here and filled in US5.
- [X] T040 [US1] Implement the single-run download in internal/fetch/job.go:
  - Use `store` atomic writes to save `job.json`, `stdout.txt` (streamed), `extra_vars.json` (parsed from `extra_vars`, masked values left as-is), `host_summaries.json`, `events.jsonl` (streamed one per line) and `summary.json`.
  - The file set per kind follows data-model.md RunFolder.
  - Record each target as present or missing.
- [X] T041 [US1] Implement the workflow download in internal/fetch/workflow.go:
  - Write `workflow.json` and `workflow_nodes.json`.
  - Iterate the nodes in order and fetch each child with `fetch/job.go` into `<top>/<job_id>/`.
  - Handle nested workflows: their files go in `<top>/<nested_id>/` and their jobs are flattened under `<top>/` (data-model.md WorkflowNode).
  - Skip `do_not_run` nodes.
  - Write the workflow `summary.json` with `children[]`.
- [X] T042 [US1] Implement `fetch.TopLevel(ctx, client, root, top)` in internal/fetch/fetch.go. It resolves the path with `layout.FindExisting`/`TopDir`, takes `store.TryLock` (a busy lock gives outcome `locked`), dispatches to the job or workflow fetch, and returns a `report.RunEntry`.
- [X] T043 [US1] Implement `awxlog get job ID` and `awxlog get workflow ID` in cmd/get.go per contracts/cli.md `get`:
  - `-s/--server` is required when more than one server is configured;
  - `--force` and `--insecure` are wired in but no-ops until US3 and US4;
  - prints the report;
  - not-found gives exit code 1 with no folders created.

**Checkpoint**: The MVP. A single run can be downloaded in full and read offline.

---

## Phase 4: User Story 2 - Download all jobs in a timeframe across servers (Priority: P1)

**Goal**: `awxlog update` (default `--since 7d`) fetches every top-level run in the window from all selected servers, with filters, keeping the US1 layout.

**Independent Test**: Two fake servers with 10 and 15 runs in the window give 25 runs locally. With one server down, the other server's runs still arrive, the report names the error, and the exit code is 1. `--org Ops` keeps only Ops runs (quickstart US2-1 to US2-3).

### Tests for User Story 2 ⚠️

- [X] T044 [P] [US2] Write unit tests in internal/timeparse/timeparse_test.go: RFC 3339, `YYYY-MM-DD`, `YYYY-MM-DD HH:MM` in local time, the durations `7d`, `2w`, `36h` and `90m` counted back from `--until`, the defaults (7 days, now), and `since >= until` as an error.
- [X] T045 [P] [US2] Write an integration test in cmd/update_test.go for US2-1 (two servers, 25 runs, all present) and the de-duplication rule: children of one workflow in the window give one workflow folder and no standalone duplicates.
- [X] T046 [P] [US2] Write an integration test in cmd/update_test.go for US2-2 (one server unreachable, so a partial result and exit code 1) and US2-3 (`--org Ops` filter). Also cover all servers unreachable (exit code 3) and an unknown `--server` (exit code 2).

### Implementation for User Story 2

- [X] T047 [P] [US2] Implement internal/timeparse/timeparse.go: `ParseWindow(since, until string, now time.Time) (Window, error)` per R13. The result is UTC and the window is half-open.
- [X] T048 [US2] Implement the window query in internal/resolve/window.go:
  - `ListInWindow(ctx, client, Window, by, types, filters)` using `unified_jobs/` with `type__in`, `started__gte`/`started__lt` (or `finished__*` for `--by finished`), `order_by=id` and pagination;
  - server-side `organization__name`, `name` and `status` filters where they are available, with client-side filtering as a fallback.
- [X] T049 [US2] Implement de-duplication in internal/resolve/dedupe.go: map each match through `ResolveTop` (T038) and remove duplicates on `(server, run.id)` per data-model.md TopLevelRun. Apply the `--project` rule from contracts/cli.md: a workflow is kept when any child matches.
- [X] T050 [US2] Implement the bulk runner in internal/fetch/runner.go:
  - `Run(ctx, servers, plan, concurrency)` using `errgroup.SetLimit`;
  - top-level runs in parallel, while children inside a workflow are fetched one after another (R11);
  - an error on one server or run is recorded in the report and the runner keeps going (FR-019).
- [X] T051 [US2] Implement `awxlog update` in cmd/update.go with every flag from contracts/cli.md `update`:
  - `--server`, `--since` (default `7d`), `--until`, `--by`, `--org`, `--project`, `--template`, `--status`, `--type` (default `job,workflow_job`), `--force`, `-j/--concurrency`, `--insecure` and `--dry-run`;
  - `--dry-run` prints the planned outcomes and writes nothing;
  - prints the table or JSON report and exits per R14.
- [X] T052 [US2] Add the per-server totals line and the `window{since,until,by}` block (data-model.md RequestReport) to internal/report/render.go and internal/report/report.go.

**Checkpoint**: Bulk, multi-server, period-based collection works on top of the US1 layout.

---

## Phase 5: User Story 3 - Incremental re-download with running-job markers (Priority: P2)

**Goal**: The `awxlog.pending` token marks folders that are not final or not complete. A folder without a token is reused; a folder with one is refreshed, and the token is removed once the run is final and complete.

**Independent Test**: The fake job goes from running to successful between calls. Call 1 leaves a token. Call 2 refreshes the files and removes the token. Call 3 makes zero artifact requests (`Hits`) and gives outcome `reused` (quickstart US3-1 to US3-5).

### Tests for User Story 3 ⚠️

- [X] T053 [P] [US3] Write unit tests in internal/store/token_test.go for the token state machine in data-model.md TokenFile:
  - every transition in the diagram;
  - `data-model.md TokenFile.reason` values `not_final`, `incomplete` and `interrupted`;
  - `data-model.md TokenFile.missing` is empty when the reason is `not_final`;
  - `data-model.md TokenFile.written_at` is RFC 3339 UTC.
- [X] T054 [P] [US3] Write an integration test in cmd/update_test.go for US3-1, US3-2 and US3-3: a running job leaves a token; once it finishes, the next call refreshes and removes the token; the call after that has zero hits on the artifact endpoints and outcome `reused`.
- [X] T055 [P] [US3] Write integration tests in cmd/get_test.go:
  - US3-4: a running workflow with mixed children. The token is present on the workflow folder and on the running children only.
  - US3-5: `--force` re-fetches a folder that has no token.
  - Interruption: cancelling the context mid-stream leaves a token with reason `interrupted`.

### Implementation for User Story 3

- [X] T056 [US3] Implement internal/store/token.go:
  - `WritePending(dir, TokenFile)`, `ReadPending(dir)`, `RemovePending(dir)` and `HasPending(dir)`;
  - all fields per data-model.md TokenFile (`written_at`, `status`, `reason`, `missing`, `tool_version`);
  - the file name is `awxlog.pending`, written atomically.
- [X] T057 [US3] Implement the reuse decision in internal/store/decide.go: `Decide(dir, force) Outcome` gives `downloaded` (new), `refreshed` (token present) or `reused` (no token and no force), per R10.
- [X] T058 [US3] Wire the token lifecycle into internal/fetch/job.go:
  - write `WritePending(reason=interrupted)` before the first artifact;
  - after all targets are written: if the run is final and nothing is missing, call `RemovePending`; otherwise rewrite the token with `not_final` or `incomplete` and the missing list (FR-015 to FR-015d);
  - set the outcome to `pending` when a token remains.
- [X] T059 [US3] Wire the token lifecycle and per-child reuse into internal/fetch/workflow.go and internal/fetch/fetch.go:
  - a child folder with no token is reused without fetching artifacts;
  - the workflow token is removed only when the workflow is final *and* every child folder has no token (data-model.md TokenFile, workflow rule);
  - when the decision is `reused`, `fetch.TopLevel` makes no artifact calls (SC-003).
- [X] T060 [US3] Enable `--force` in cmd/get.go and cmd/update.go, passing it through to `store.Decide`. Make `--dry-run` in cmd/update.go show the per-run `Decide` result.
- [X] T061 [US3] Handle a run that no longer exists on the server after a partial local download, in internal/fetch/fetch.go: keep the token, report the run as `failed` with "no longer exists remotely", and never delete local files.

**Checkpoint**: Repeated and scheduled runs are cheap, and incomplete data is never mistaken for final data.

---

## Phase 6: User Story 4 - Connect to servers with untrusted or self-signed certificates (Priority: P2)

**Goal**: A per-server CA bundle, an explicit per-server skip-verify with a warning, retries with backoff, friendly certificate errors, and `awxlog ping`.

**Independent Test**: The self-signed fake server is refused by default with a hint naming `ca_file`. It is accepted with `ca_file`. It is accepted with `insecure_skip_verify`, and a WARN names the server. A short burst of 503s or dropped connections is absorbed. Once retries run out, the token is kept (quickstart US4-1 to US4-4).

### Tests for User Story 4 ⚠️

- [X] T062 [P] [US4] Write tests in internal/awx/transport_test.go: the self-signed fake server is refused with no settings, works with `ca_file` (the fake server's CA PEM written to a temp file), and works with `insecure_skip_verify`. The certificate error wraps to a message containing `ca_file` and `insecure_skip_verify`.
- [X] T063 [P] [US4] Write tests in internal/awx/retry_test.go:
  - `FailNext(503, 3)` succeeds;
  - `RetryAfter` is honoured;
  - a 404 or 401 is never retried;
  - `DropConnection` mid-stream on events resumes from `counter__gt`;
  - running out of retries returns an error.

  Use an injectable clock or sleeper so the tests run fast.
- [X] T064 [P] [US4] Write integration tests in cmd/ping_test.go and cmd/update_test.go:
  - `ping` output columns and the TLS states `verified`, `custom-ca` and `UNVERIFIED`;
  - US4-4: once retries are exhausted during `update`, the folder keeps `awxlog.pending` with reason `incomplete`;
  - `--insecure` without `--server` gives exit code 2.

### Implementation for User Story 4

- [X] T065 [US4] Extend internal/awx/transport.go:
  - `data-model.md ServerConfig.ca_file` adds a PEM to a copy of the system pool; an unreadable or invalid PEM is a config error;
  - `data-model.md ServerConfig.insecure_skip_verify` sets `InsecureSkipVerify` and logs `WARN TLS verification disabled server=<name>` once per command;
  - a plain `http://` URL logs a WARN.
- [X] T066 [US4] Implement internal/awx/retry.go per R5:
  - retry network errors and 429, 502, 503 and 504;
  - full-jitter exponential backoff, base 1 s, capped at 30 s, up to `data-model.md ServerConfig.retries` attempts;
  - honour `Retry-After`;
  - an injectable sleeper.

  Wrap `getJSON` and `getStream` (connection setup only).
- [X] T067 [US4] Add resumable streaming in internal/awx/jobs.go:
  - on a mid-stream failure, `StreamEvents` restarts from the last written `counter`;
  - `StreamStdout` uses an idle-read timeout of `data-model.md ServerConfig.timeout` with no overall deadline, and on failure the target is marked missing so the token stays.
- [X] T068 [US4] Implement friendly error mapping in internal/awx/errors.go: `x509` and `tls` errors become `ERROR certificate not trusted server=<name> hint="set ca_file or insecure_skip_verify for this server"`, and 401 or 403 become `authentication failed`. Surface these in the report entries.
- [X] T069 [US4] Implement `--insecure` in cmd/root.go and cmd/update.go (and cmd/get.go and cmd/ping.go). It applies skip-verify only to the servers named with `--server`, and gives exit code 2 when no `--server` is given (contracts/cli.md).
- [X] T070 [US4] Implement `awxlog ping` in cmd/ping.go per contracts/cli.md `ping`: columns `SERVER URL API_PATH TYPE VERSION TLS AUTH RESULT`, exit code 1 when any server fails, and `-o json`.

**Checkpoint**: The tool works on internal networks with bad certificates and unstable links, and is secure by default.

---

## Phase 7: User Story 5 - Machine-readable output for reports and analysis agents (Priority: P3), including `awxlog list`

**Goal**: `summary.json` holds the failed hosts and tasks, host counts and workflow children in a fixed schema for every server type. `awxlog list` gives an offline, filterable overview of downloaded runs (FR-020).

**Independent Test**: For the failed-job fixture, `summary.json` lists the failed and unreachable hosts and the failed tasks, leaves out the event with `ignore_errors`, and validates against contracts/summary.schema.json. `awxlog list --kind workflow --failed` on a populated tree prints the expected rows, and does so with networking disabled.

### Tests for User Story 5 ⚠️

- [X] T071 [P] [US5] Write tests in internal/summary/summary_test.go:
  - the failed-job fixture gives the expected `failed_hosts`, `unreachable_hosts` and `failed_tasks` (including `runner_item_on_failed`, excluding `ignore_errors`);
  - `msg` is cut to 500 characters;
  - every produced summary (job, workflow, ad hoc, nested) validates against specs/001-awx-log-download/contracts/summary.schema.json, which is copied to internal/summary/schema/summary-v1.json.
- [X] T072 [P] [US5] Write tests in internal/listing/listing_test.go and cmd/list_test.go:
  - a tree built from fixtures gives ListEntry rows with every column of data-model.md ListEntry;
  - filters `--server`, `--org`, `--project`, `--kind`, `--status`, `--since`/`--until`, `--pending` and `--failed`;
  - `--sort`;
  - output formats `table`, `json` and `name`;
  - `list` works with no config file present.

### Implementation for User Story 5

- [X] T073 [US5] Implement the event aggregator in internal/summary/events.go: an `Aggregator` with `Observe(Event)` called during `StreamEvents`. It collects `failed_tasks` entries `{host, task, play, role, event, msg}` per R12. Wire it into internal/fetch/job.go so no second pass over events is needed.
- [X] T074 [US5] Extend internal/summary/summary.go:
  - `host_counts`, `failed_hosts` and `unreachable_hosts` from the host summaries (`failures > 0` or `dark > 0`);
  - `children[]` for workflows (`status: not_run` for `do_not_run` nodes, each child's real `project`, and its relative `path`);
  - `server_version`, `inventory`, `limit`, `launch_type` and `launched_by`.
- [X] T075 [US5] Embed internal/summary/schema/summary-v1.json with `//go:embed`. Add `summary.Validate(b []byte) error`, used in tests and by a hidden `--validate-summaries` debug flag on `list`.
- [X] T076 [US5] Implement the tree walker in internal/listing/listing.go:
  - walk `<root>/<server>/<org>/<project>/<top>/`;
  - read the top-level summary (for a standalone job, the inner `<top>/<top>/summary.json`);
  - compute `data-model.md ListEntry.JOBS`, `data-model.md ListEntry.FAILED` and `data-model.md ListEntry.PENDING` (a token in the top folder or in any child folder);
  - apply the filters and sorting from contracts/cli.md `list`;
  - no network access and no config file needed.
- [X] T077 [US5] Implement `awxlog list` in cmd/list.go per contracts/cli.md `list`: the flags `-s`, `--org`, `--project`, `--kind`, `--status`, `--since`, `--until`, `--pending`, `--failed` and `--sort`; output `-o table|json|name`; table columns `SERVER ORG PROJECT ID KIND STATUS STARTED JOBS FAILED PENDING`.

**Checkpoint**: Agents and engineers can triage runs from summaries alone and see what is stored locally.

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Release pipeline, security hardening, docs and validation across all stories.

- [X] T078 [P] Create .goreleaser.yaml (v2):
  - builds for linux, darwin and windows on amd64 and arm64 with `CGO_ENABLED=0`;
  - ldflags `-s -w -X github.com/jvzantvoort/awxlog/internal/version.{Version,Commit,Date}`;
  - tar.gz archives (zip on windows), `checksums.txt`, SBOMs via syft, and a changelog grouped by conventional-commit type;
  - an optional `nfpms` section for deb and rpm.
- [X] T079 [P] Create .github/workflows/release.yml: triggered on `v*` tags; job permissions `contents: write` (plus `id-token: write` if signing is added later); checkout with `fetch-depth: 0`, setup-go stable, install syft, and run `goreleaser/goreleaser-action@v6` with `release --clean`.
- [X] T080 [P] Create .github/workflows/codeql.yml (Go, on push and pull_request to main, plus a weekly schedule) and .github/dependabot.yml (`gomod` and `github-actions`, weekly).
- [X] T081 [P] Write a secret-leak test in cmd/secrets_test.go. Run `update`, `get`, `ping` and `list` against the fake server with a known token and password, using debug-level JSON logs. Then search all of stdout, stderr and every file under the output root, and assert the secrets never appear (SC-008, FR-007).
- [X] T082 [P] Write a concurrency test in internal/fetch/runner_test.go: two runners on the same root and the same run. One gets `locked`, the other completes, and the files are intact.
- [X] T083 [P] Write a large-log test in internal/fetch/job_test.go: the fake server streams 200 MB of stdout and 100k events. Peak heap (sampled with `runtime.ReadMemStats`) stays under 64 MB, and every byte or line is written.
- [X] T084 [P] Create the optional live smoke test in test/e2e/e2e_test.go: the `e2e` build tag, skipped unless `AWXLOG_E2E_URL` and `AWXLOG_E2E_TOKEN` are set; runs `ping`, `update --since 1d`, then `update` again and asserts every run is `reused` or `pending` (quickstart "Optional live end-to-end").
- [X] T085 [P] Write README.md: install (release binaries and `go install`), the config example from contracts/config.md, the command reference from contracts/cli.md, the folder layout including `_workflows`, `_no_organisation` and `_no_project`, the meaning of the `awxlog.pending` token, exit codes, and the TLS and security notes.
- [X] T086 [P] Write example configuration in docs/config.example.yaml, copied from contracts/config.md, and generate a man page or markdown command docs with `cobra/doc` via `make docs` in docs/cli/.
- [X] T087 Run `make lint test vuln` and fix the findings. Then go through every row of the quickstart.md "Scenario map" and confirm a passing test exists for each, and record the mapping as a comment block in cmd/doc.go.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies.
- **Foundational (Phase 2)**: Depends on Setup. Blocks every story.
- **US1 (Phase 3)**: Depends on Foundational. The MVP.
- **US2 (Phase 4)**: Depends on Foundational, plus T038 (`ResolveTop`), T040 to T042 (fetch) from US1.
- **US3 (Phase 5)**: Depends on US1's fetch path (T040 to T042). Independent of US2, but its tests use `update` (T051), so run them after US2 or adapt them to `get`.
- **US4 (Phase 6)**: Depends on Foundational only for T062, T063, T065, T066, T068 and T070. T067 depends on T036. T064's `update` case depends on T051 and T058.
- **US5 (Phase 7)**: The summary work depends on T039 and T040. `list` (T076, T077) depends only on Foundational layout plus the summary types, so it can start right after US1.
- **Polish (Phase 8)**: T078 to T080 can start any time after Setup. T081 to T084 and T087 need every story.

### User Story Dependency Graph

```text
Setup → Foundational → US1 ─┬─→ US2 ─┐
                            ├─→ US3 ─┼─→ Polish
                            ├─→ US5 ─┤
              Foundational ─┴─→ US4 ─┘   (US4 transport and retry work needs only Foundational)
```

### Within Each User Story

- Write the tests first and check that they fail.
- Order: client calls, then resolve, then fetch and store, then cmd wiring.
- Finish each story at its checkpoint before starting the next priority, unless you are working in parallel.

### Parallel Opportunities

- Setup: T003 to T007 in parallel after T001 and T002.
- Foundational: T012, T020, T021, T024, T027, T029 and T031 in parallel with their neighbours. Config (T008 to T011), client (T013 to T018) and layout and store (T022 to T026) are three independent tracks.
- US1: tests T032 to T035 in parallel; T036 and T037 in parallel.
- US2: T044 to T046 in parallel; T047 in parallel with T048.
- US3: T053 to T055 in parallel.
- US4: T062 to T064 in parallel. US4 implementation can run alongside US1 to US3 because it touches only `internal/awx/{transport,retry,errors}.go` and `cmd/ping.go`.
- US5: T071 and T072 in parallel. The `list` track (T076, T077) runs in parallel with the summary track (T073 to T075).
- Polish: T078 to T086 are all [P].

---

## Parallel Example: User Story 1

```bash
# Tests first (all in cmd/get_test.go, but as separate test functions that can be written together):
Task: "US1-1 standalone job integration test in cmd/get_test.go"
Task: "US1-2 workflow integration test in cmd/get_test.go"
Task: "US1-3 not-found integration test in cmd/get_test.go"

# Client calls in parallel:
Task: "Typed job fetch calls in internal/awx/jobs.go"
Task: "Workflow calls in internal/awx/workflows.go"
```

## Parallel Example: Foundational tracks

```bash
Task: "Config structs/validation/secrets in internal/config/*"
Task: "Transport/client/paginate/detect in internal/awx/*"
Task: "Sanitize/path + atomic/lock in internal/layout/* and internal/store/*"
Task: "Fake server + fixtures in internal/awx/fake/* and testdata/*"
```

## Parallel Example: User Story 5

```bash
Task: "Event aggregator + summary enrichment in internal/summary/*"
Task: "Tree walker + list command in internal/listing/listing.go and cmd/list.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Phase 1 Setup, including CI (T006), so every later commit is tested.
2. Phase 2 Foundational.
3. Phase 3 US1: `awxlog get job|workflow`.
4. **Stop and validate**: quickstart US1-1 to US1-3 pass, and a manual `get` against a lab server works (using `ca_file` once US4 lands, or a server with a valid certificate).

### Incremental Delivery

1. US1, then US2 (`update`, default 7 days). This is the core value both P1 stories asked for.
2. US3: incremental and token handling. Scheduled runs become cheap and safe.
3. US4: TLS and retries. Unlocks internal and lab servers. Pull this forward if your servers have self-signed certificates.
4. US5: rich summaries and `list`, for agents and reports.
5. Polish: release pipeline (tag `v0.1.0`), security tests, docs.

### Parallel Team Strategy

After Foundational: developer A takes US1, then US2. Developer B takes US4 (transport and retry), then US3. Developer C takes the US5 `list` track, then the summary enrichment once US1's fetch lands.

---

## Notes

- [P] means a different file with no dependency on an incomplete task.
- Never send a write request (POST, PATCH, DELETE) to a server. The tool is read-only (spec Assumptions).
- Commit after each task or logical group, and stop at any checkpoint to validate the story on its own.
