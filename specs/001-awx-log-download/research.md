# Research: awxlog

**Feature**: [spec.md](./spec.md) · **Plan**: [plan.md](./plan.md) · **Date**: 2026-12-04

Each section records one decision: what was chosen, why, and what else was considered.

---

## R1. Language, CLI framework and configuration

- **Decision**:
  - Go 1.25+ (the `go.mod` `go` directive is `1.25`; development uses 1.26). Module `github.com/jvzantvoort/awxlog`.
  - `github.com/spf13/cobra` for commands and `github.com/spf13/viper` for configuration.
  - Configuration precedence, highest first: flags, then environment (`AWXLOG_` prefix), then the config file, then defaults.
- **Rationale**: The user chose this stack. Go produces one static binary per platform, which suits engineers on jump hosts. Cobra and viper are the de facto standard pairing.
- **Alternatives considered**: `urfave/cli` and `kong`. Both were rejected because the user named cobra and viper.

## R2. One API client for AWX, AAP and Ascender

- **Decision**: Use a single REST client with an **API base path** that is detected on first contact and cached for the run.
  1. Try `GET /api/v2/ping/`. This works for AWX, Ascender (an AWX fork with the same API) and AAP ≤ 2.4.
  2. If that returns 404, or redirects to the gateway, try `GET /api/controller/v2/ping/`. This is AAP 2.5+, where the controller API sits behind the platform gateway.
  3. Users can set `api_path` per server to skip detection.

  The server *type* (`awx`, `aap`, `ascender`) is taken from the `config` endpoint (`version`, plus the `ansible_version` and branding fields) when it is available. Otherwise the user's configured `type` is used. The type is only recorded in summaries and does not change behaviour.
- **Rationale**: All three products share the `/api/v2` resource model for jobs, workflow jobs, events and host summaries. Only the prefix differs on AAP 2.5+.
- **Alternatives considered**: A separate client per product. Rejected: it duplicates code for no behavioural gain.

## R3. Authentication

- **Decision**:
  - The preferred method is `Authorization: Bearer <token>`, which accepts AWX/AAP personal access tokens and AAP 2.5 gateway tokens.
  - HTTP Basic (username/password) is the fallback.
  - The secret can come from any of these, highest precedence first: `token_env` / `password_env` (the name of an environment variable), `token_file` (a file path), or a literal `token` in the config file.
  - The tool warns when the config file holds a literal secret and the file can be read by group or others.
  - Auth headers are attached by a custom `http.RoundTripper`. The logger redacts any `Authorization` value.
- **Rationale**: This meets FR-007 and FR-008, and keeps secrets out of argv and shell history.
- **Alternatives considered**: Session or cookie login. Rejected: it needs CSRF handling and gives nothing over tokens.

## R4. TLS on untrusted lines

- **Decision**: Each server gets its own `tls.Config`:
  - `RootCAs` starts from the system pool, and the PEM file in `ca_file` is added to it (FR-004).
  - `insecure_skip_verify: true` sets `InsecureSkipVerify`. Every command that touches that server logs a WARN line naming the server (FR-005).
  - `MinVersion` is TLS 1.2.
  - `http.ProxyFromEnvironment` is honoured, and a per-server `proxy` can override it.

  A certificate error is turned into a friendly message that names `ca_file` and `insecure_skip_verify` as the fixes (US4, scenario 1).
- **Rationale**: Secure by default, with an explicit escape hatch for one server at a time and no global "insecure" switch.
- **Alternatives considered**: A global `--insecure` flag. Rejected as the default because it weakens every server at once. It is still offered as a flag, applied only to the servers named with `--server`.

## R5. Retry and resilience

- **Decision**: Retries live in the client and use no third-party dependency.
  - **Retried**: network errors, `429`, `502`, `503` and `504`.
  - **Backoff**: exponential with full jitter. Base 1 s, capped at 30 s, `retries: 5` by default.
  - **`Retry-After`**: honoured when the server sends it.
  - **Not retried**: other 4xx responses.
  - **Timeouts**: each request has a timeout (default 60 s). The plain-text stdout download is streamed and has no overall timeout; instead it gets an idle timeout of 60 s with no bytes received.
- **Rationale**: Covers SC-006 (short drops are absorbed) with a small amount of code that is easy to test.
- **Alternatives considered**: `hashicorp/go-retryablehttp`. Viable, but adds a dependency for about 80 lines of code.

## R6. Endpoints used

All paths below are relative to the detected API base. Every list call uses `page_size=200` and follows `next` links.

| Purpose | Endpoint | Notes |
|---|---|---|
| Health and type detection | `ping/`, `config/` | `config/` may need auth |
| Timeframe query | `unified_jobs/?type__in=job,workflow_job&started__gte=…&started__lt=…&order_by=id` | Filters by `finished__*` when `--by finished` is given. Extra types come from `--type`. |
| Job details | `jobs/{id}/` | Includes `extra_vars`, `summary_fields.{organization,project,job_template,inventory,created_by,source_workflow_job}` |
| Job stdout | `jobs/{id}/stdout/?format=txt_download` | Streamed to disk. Unlike `format=txt`, this is never truncated. |
| Host summaries | `jobs/{id}/job_host_summaries/` | |
| Events | `jobs/{id}/job_events/?order_by=counter` | Streamed to JSONL. A retry resumes from `counter__gt=<last>`. |
| Workflow details | `workflow_jobs/{id}/` | |
| Workflow graph | `workflow_jobs/{id}/workflow_nodes/` | `summary_fields.job{id,type,status}`, plus `success_nodes`, `failure_nodes`, `always_nodes` and `do_not_run` |
| Parent lookup | `workflow_job_nodes/?job={id}` | Gives the parent `workflow_job`. Used for nested workflows, and as a fallback when `source_workflow_job` is absent. |
| Other job types | `ad_hoc_commands/{id}/`, `project_updates/{id}/`, `inventory_updates/{id}/`, `system_jobs/{id}/` | Same artifact set. Events come from `*/events/` where the type has them. |

- **Final states**: `successful`, `failed`, `error`, `canceled`.
- **Non-final states**: `new`, `pending`, `waiting`, `running`.

## R7. Finding the top-level run

- **Decision**: For any unified job `J`:
  1. If `J` is a `job` and `summary_fields.source_workflow_job` is set, the parent is that workflow job. Otherwise, look the parent up with `workflow_job_nodes/?job=J`.
  2. Keep walking parents until none is found. The last workflow reached is the **top-level run**. If there is no parent at all, `J` is its own top-level run.
  3. Memoise lookups for the duration of the command.

  A timeframe query resolves every match to its top-level run and removes duplicates *before* downloading. As a result:
  - a child job is never stored on its own (spec edge case);
  - a workflow is fetched once, even if 30 of its children fall in the window;
  - the workflow is downloaded with all its children, including any that fall outside the window.
- **Rationale**: The spec's folder layout is keyed on the top-level run.
- **Alternatives considered**: Storing children only when they are in the window. Rejected: it leaves workflow folders incomplete.

## R8. Folder layout, names and stability

- **Decision**:
  - The path is `<root>/<server>/<org>/<project>/<top>/<job>/`.
  - For a workflow, `<project>` is `_workflows`. A missing org or project becomes `_no_organisation` or `_no_project`.
  - A standalone job is stored at `<top>/<top>/`.
  - A nested workflow gets its own sub-folder `<top>/<nested_wf_id>/`, which holds its workflow files. The nested workflow's jobs sit next to it under `<top>/`.
  - **Name cleaning**: Unicode NFC normalisation, then each of `/ \ : * ? " < > |` and control characters becomes `_`. Leading and trailing spaces and dots are trimmed. The result is cut to 80 bytes on a rune boundary. Reserved Windows names get `_` added at the end. An empty result becomes `_unnamed`.
  - **Stability**: Before computing a path for top-level run `T` on server `S`, the tool globs `<root>/<S>/*/*/<T>`. If a match exists it is reused, so a renamed org or project never moves or duplicates existing data. IDs are unique per server, so at most one match can exist.
- **Rationale**: Meets FR-012, FR-012a and FR-013, plus the rename edge case. There is no index file to go stale.
- **Alternatives considered**: A per-server index file. Rejected: it is extra state that can drift from the tree.

## R9. Token file, atomic writes and locking

- **Decision**:
  - **Token file**: named `awxlog.pending`, a small JSON file. It is visible on purpose (no leading dot) so that people and agents notice it.
    ```json
    {"written_at":"…Z","status":"running","reason":"not_final|incomplete|interrupted","missing":["events"],"tool_version":"…"}
    ```
  - **Download order for one run folder**:
    1. Take the lock.
    2. Write `awxlog.pending` with reason `interrupted`.
    3. Write each artifact to `<name>.tmp`, `fsync` it, then `rename` it into place.
    4. Work out the outcome. If the run is final and nothing is missing, remove `awxlog.pending`. Otherwise rewrite it with the right reason and the missing targets.
  - **What this guarantees**: a crash at any point leaves the token file in place (FR-015c). A folder without the token file was fully written while the run was final.
  - **Workflows**: the workflow folder gets its own `awxlog.pending`. It is removed only when the workflow is final *and* every child job folder is token-free (US3, scenario 4).
  - **Locking**: `github.com/gofrs/flock` takes a non-blocking lock on `<run folder>/.awxlog.lock`. If the lock is busy, the run is skipped and reported as `locked`.
- **Rationale**: Satisfies FR-015 to FR-015d and the edge case of two concurrent copies.
- **Alternatives considered**: A hidden `.running` file. Rejected because it is easy to miss when browsing. A per-file checksum manifest. Rejected as overkill.

## R10. Reuse decision

- **Decision**: For each top-level run:
  - **reused**: the folder exists, there is no `awxlog.pending`, and `--force` is not set. The only server call made is the one that resolved the run. No artifacts are transferred (FR-015b, SC-003).
  - **refreshed**: `awxlog.pending` is present. All artifacts are re-fetched.
  - **downloaded**: the folder is new.
  - **Workflows**: each child is decided individually under the same rules, so a token-free child is reused inside a workflow that is being refreshed.
- **Rationale**: Exactly the user's rule.

## R11. Concurrency and memory

- **Decision**:
  - `golang.org/x/sync/errgroup` with `SetLimit(--concurrency)` (default 4) runs top-level runs in parallel. Children inside one workflow are fetched one after another, which keeps the load on any one server modest.
  - stdout and events are streamed to disk with `io.Copy` and a JSON encoder, never buffered whole (large-log edge case).
  - The figures for the summary (failed hosts, failed tasks) are collected while events stream past.
- **Rationale**: SC-002 needs throughput. The large-log edge case needs constant memory.

## R12. Summary contents

- **Decision**:
  - `summary.json` has a fixed, versioned schema (`schema_version: 1`). See [contracts/summary.schema.json](./contracts/summary.schema.json).
  - **Failed tasks** come from these events: `runner_on_failed` where `ignore_errors` is false, plus `runner_on_unreachable` and `runner_item_on_failed`. Each is stored as `{host, task, play, role, msg}`, where `msg` is cut to 500 characters.
  - **Failed and unreachable hosts** come from host summaries, where `failures > 0` or `dark > 0`.
- **Rationale**: Meets FR-016 and SC-007: an agent can triage a run from the summary alone.

## R13. Time handling

- **Decision**:
  - `--since` and `--until` accept RFC 3339, `YYYY-MM-DD`, `YYYY-MM-DD HH:MM` (local time), or a relative duration such as `7d`, `36h`, `2w` or `90m`, which counts back from `--until`.
  - Defaults: `--until` is now and `--since` is 7 days before it (FR-009c).
  - All times are sent to the server and stored in UTC. The window is half-open, `[since, until)`.
- **Rationale**: The user asked for a 7-day default. Relative durations cover the common case.

## R14. Exit codes

| Code | Meaning |
|---|---|
| 0 | Every requested run was downloaded, refreshed or reused. Runs still in progress count as success. |
| 1 | Partial failure: at least one run or server failed, or was skipped because of a lock. |
| 2 | Usage or configuration error (bad flags, unknown server, unreadable config). |
| 3 | Nothing could be done: every selected server was unreachable or refused authentication. |

- **Rationale**: Meets FR-018 for scheduled and scripted use.

## R15. Testing strategy

- **Decision**:
  - **Unit tests** cover: name cleaning, time parsing, path resolution, the token state machine and the summary builder.
  - **Integration tests** (`internal/awx` and `cmd`) run against a **fake AWX server** built on `httptest.NewTLSServer`, with fixtures in `testdata/`. The fake also simulates:
    - a self-signed certificate (refused, then accepted with `ca_file`, then accepted with skip-verify);
    - 503 responses and connection drops (retry);
    - a job that moves from running to successful between two calls (token lifecycle);
    - the AAP 2.5 `/api/controller/v2` prefix.
  - The race detector is on in CI. Coverage is reported.
  - **Optional live test**: when `AWXLOG_E2E_URL` and `AWXLOG_E2E_TOKEN` are set, a smoke test runs against a real server. It is skipped otherwise.
- **Rationale**: Every acceptance scenario can be checked without a live server.

## R16. GitHub Actions and releases

- **Decision**:
  - `.github/workflows/ci.yml` runs on push and pull request. Jobs:
    - `golangci-lint` (v2 action);
    - `go vet`;
    - `go test -race -coverprofile` on a matrix of {ubuntu, macos, windows} × {stable, oldstable};
    - a `go build` check;
    - `govulncheck`.
  - `.github/workflows/release.yml` runs on `v*` tags. GoReleaser v2 builds linux, darwin and windows for amd64 and arm64, and produces tar.gz/zip archives, checksums, SBOMs (syft) and a changelog. The version, commit and date are injected with `-ldflags -X`. Optional: `.deb` and `.rpm` packages via nfpm.
  - `.github/workflows/codeql.yml` runs weekly and on pull requests.
  - `.github/dependabot.yml` checks `gomod` and `github-actions` weekly.
  - Actions are pinned to major versions. Permissions are kept minimal: `contents: read` by default, and `contents: write` only in the release job.
- **Rationale**: This is what the user meant by "build, testing, releasing, etc." It is a standard Go open-source setup.
- **Alternatives considered**: A hand-written build matrix with `actions/upload-release-asset`. Rejected: GoReleaser is less work and does more.

## R17. Logging and output

- **Decision**:
  - Logging uses `log/slog` and goes to stderr. The level is set with `--log-level` (default `info`) and the format with `--log-format text|json`.
  - Results go to stdout:
    - `update` and `get` print a final report as a table, or as JSON with `-o json`.
    - `list` prints a table, JSON or names only (`-o table|json|name`).
- **Rationale**: Keeps results that can be piped separate from diagnostics.
