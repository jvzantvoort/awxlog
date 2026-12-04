# Data Model: awxlog

**Source**: [spec.md](./spec.md) Key Entities · **Decisions**: [research.md](./research.md)

## ServerConfig (configuration)

| Field | Type | Required | Rules |
|---|---|---|---|
| `name` | string | yes | Map key in the config file. Must match `^[A-Za-z0-9._-]+$`. Used as-is as the top folder. |
| `url` | string | yes | Absolute URL with `https://` or `http://`. Using `http://` logs a WARN. |
| `type` | enum `awx\|aap\|ascender\|auto` | no | Defaults to `auto`. Only informational (R2). |
| `api_path` | string | no | Overrides the detected API base, e.g. `/api/controller/v2/`. |
| `token` / `token_env` / `token_file` | string | one auth source | Precedence: `token_env`, then `token_file`, then `token`. |
| `username` + `password` / `password_env` | string | alternative auth | Only used when no token source is set. |
| `ca_file` | path | no | PEM bundle added to the system pool. |
| `insecure_skip_verify` | bool | no | Defaults to false. When true, every run logs a WARN. |
| `proxy` | URL | no | Overrides `HTTPS_PROXY` for this server. |
| `timeout` | duration | no | Defaults to `60s`. |
| `retries` | int ≥ 0 | no | Defaults to `5`. |
| `retry_wait` | duration | no | Base of the exponential backoff. Defaults to `1s`; each single wait is capped at 30 s (R5). |
| `enabled` | bool | no | Defaults to true. A disabled server is skipped when no `--server` is given. |

Global settings: `output_dir` (default `.`), `concurrency` (default 4) and `log_level`.

## Run (remote, read-only)

`Run` is a unified view of an AWX unified job.

| Field | Source | Notes |
|---|---|---|
| `id` | `id` | Unique per server |
| `kind` | `type` | `job`, `workflow_job`, `ad_hoc_command`, `project_update`, `inventory_update`, `system_job` |
| `name` | `name` | |
| `status` | `status` | See the state list below |
| `started`, `finished` | `started`, `finished` | UTC; may be null |
| `elapsed` | `elapsed` | Seconds |
| `organization` | `summary_fields.organization.{id,name}` | May be absent |
| `project` | `summary_fields.project.{id,name}` | Absent for workflow jobs and some job kinds |
| `template` | `summary_fields.{job_template\|workflow_job_template\|unified_job_template}` | |
| `parent_workflow_id` | `summary_fields.source_workflow_job.id`, or from the node lookup | |
| `launch_type`, `launched_by`, `inventory`, `limit` | details | |

**State classification**: `IsFinal(status)` is true for `successful`, `failed`, `error` and `canceled`. Every other status is non-final.

## TopLevelRun (resolution result)

| Field | Notes |
|---|---|
| `server` | ServerConfig.name |
| `run` | The root Run: a workflow job, or a standalone job |
| `children` | For workflows: the ordered list of WorkflowNode entries, nested workflows included (flattened, see below) |
| `path` | The resolved folder `<root>/<server>/<org>/<project>/<id>`, reused when one already exists (R8) |

Uniqueness: `(server, run.id)`. A timeframe query removes duplicate matches on this key.

## WorkflowNode

| Field | Notes |
|---|---|
| `node_id` | ID of the workflow job node |
| `identifier`, `unified_job_template` | Node identity |
| `job_id`, `job_kind`, `job_status` | Null when the node never ran (`do_not_run`) |
| `success_nodes`, `failure_nodes`, `always_nodes` | Edges, given as node IDs |
| `nested_workflow_id` | Set when `job_kind` is `workflow_job` |

Nested workflows are flattened as follows:
- The nested workflow's own files go in `<top>/<nested_id>/`.
- Its child jobs go in `<top>/<job_id>/`.
- Each node records `parent_workflow_id` so the original tree can be rebuilt.

## RunFolder (local)

`<root>/<server>/<org>/<project>/<top>/<id>/` holds:

| File | Present for | Content |
|---|---|---|
| `job.json` | every non-workflow run | Full details response. `extra_vars` is also saved separately. |
| `stdout.txt` | runs with output | Complete plain-text log (`txt_download`) |
| `extra_vars.json` | `job`, `ad_hoc_command` | Parsed `extra_vars`. Values the server masks stay masked. |
| `host_summaries.json` | `job` | Array of `{host, ok, changed, failures, dark, skipped, ignored, rescued, processed}` |
| `events.jsonl` | kinds that have events | One event per line, ordered by `counter` |
| `summary.json` | always | See [contracts/summary.schema.json](./contracts/summary.schema.json) |
| `awxlog.pending` | when incomplete or not final | See TokenFile below |
| `.awxlog.lock` | while a copy of the tool is writing | Lock file. Empty when idle and safe to ignore. |

The top-level workflow folder `<root>/<server>/<org>/_workflows/<wf>/` holds `workflow.json`, `workflow_nodes.json`, `summary.json`, and possibly `awxlog.pending`. Each child job has its own folder beside these files.

The top-level folder of a standalone job, `<…>/<project>/<job>/`, holds only the sub-folder `<job>/`.

## TokenFile (`awxlog.pending`)

| Field | Type | Notes |
|---|---|---|
| `written_at` | RFC 3339 UTC | |
| `status` | string | Remote status at the time of writing |
| `reason` | enum `not_final\|incomplete\|interrupted` | |
| `missing` | []string | Names of targets not saved. Empty when the reason is `not_final`. |
| `tool_version` | string | |

### Token states (one run folder)

```text
            ┌──────────────── download starts ────────────────┐
 (absent) ──┤                                                 ▼
            │                                      PENDING(interrupted)
            │                                                 │ all targets written
            │                          ┌──────────────────────┼─────────────────────┐
            │              status final & nothing missing   status not final     missing targets
            │                          ▼                      ▼                      ▼
            └──────── reuse ◀──── COMPLETE (absent)   PENDING(not_final)   PENDING(incomplete)
                                       ▲                      │                      │
                                       └──── next request: refresh ─────────────────┘
```

- In the COMPLETE state, a request is answered with `reused` unless `--force` is given. `--force` goes back through "download starts".
- A workflow folder is COMPLETE only when the workflow is final *and* every child folder is COMPLETE.

## RequestReport (output of `update` and `get`)

| Field | Notes |
|---|---|
| `started_at`, `finished_at`, `window{since,until,by}` | Only for `update` |
| `servers[]` | `{name, reachable, error?, counts{downloaded,refreshed,reused,pending,failed,locked}, runs[]}` |
| `runs[]` | `{id, kind, path, outcome, status, error?}`, where `outcome` is one of the count keys |
| `exit_code` | As in R14 |

## ListEntry (output of `list`)

Built only from local `summary.json` files and the presence of `awxlog.pending`.

| Column | Source |
|---|---|
| SERVER, ORG, PROJECT | Path segments |
| ID, KIND, NAME, STATUS | Top-level `summary.json` (for a standalone job, the inner job folder's summary) |
| STARTED, FINISHED | summary |
| JOBS | Number of child job folders (1 for a standalone job) |
| FAILED | Number of child jobs whose status is `failed` or `error` |
| PENDING | `yes` when `awxlog.pending` exists in the top folder or in any child folder |
| PATH | Folder path relative to the root |
