# CLI Contract: `awxlog`

The command line is the tool's public interface. Results go to stdout, and logs and diagnostics go to stderr. Exit codes are defined in [research.md R14](../research.md#r14-exit-codes).

## Global flags (persistent)

| Flag | Env | Default | Meaning |
|---|---|---|---|
| `--config PATH` | `AWXLOG_CONFIG` | `$XDG_CONFIG_HOME/awxlog/config.yaml`, otherwise `~/.config/awxlog/config.yaml` | Config file |
| `-d, --output-dir DIR` | `AWXLOG_OUTPUT_DIR` | `output_dir` from the config file, otherwise `.` | Root of the download tree |
| `--log-level LEVEL` | `AWXLOG_LOG_LEVEL` | `info` | `debug\|info\|warn\|error` |
| `--log-format FMT` | `AWXLOG_LOG_FORMAT` | `text` | `text\|json` (stderr) |
| `-o, --output FMT` | | `table` | Result format on stdout: `table\|json` (and `name` for `list`) |

## `awxlog update`

Downloads every run in a time window, across the selected servers (US2, US3).

```text
awxlog update [flags]
```

| Flag | Default | Meaning |
|---|---|---|
| `-s, --server NAME` (repeatable) | all enabled servers | Servers to query |
| `--since TIME` | `7d` | Start of the window. Takes RFC 3339, `YYYY-MM-DD[ HH:MM]` (local time), or a duration counted back from `--until` |
| `--until TIME` | now | End of the window (exclusive) |
| `--by started\|finished` | `started` | Which timestamp decides whether a run is in the window |
| `--org NAME` (repeatable) | | Organisation filter |
| `--project NAME` (repeatable) | | Project filter, applied to standalone jobs and to child jobs of a workflow. A workflow is kept when any of its child jobs matches. |
| `--template NAME` (repeatable) | | Template name filter |
| `--status STATUS` (repeatable) | | Remote status filter |
| `--type KIND` (repeatable) | `job,workflow_job` | Adds `ad_hoc_command`, `project_update`, `inventory_update` or `system_job` |
| `--force` | false | Downloads runs again even when they have no token file |
| `-j, --concurrency N` | 4 | Number of top-level runs fetched in parallel |
| `--insecure` | false | Skips TLS verification, **only** for the servers named with `--server`. Requires at least one `--server`. |
| `--dry-run` | false | Resolves and prints what would be downloaded, reused or refreshed, and writes nothing |

**Output**:
- `table`: one row per top-level run (`SERVER ID KIND OUTCOME STATUS PATH`), followed by totals per server.
- `json`: a RequestReport ([data-model.md](../data-model.md#requestreport-output-of-update-and-get)).

**Example**:

```text
$ awxlog update --since 2026-12-01 -s awx-prod
SERVER    ID     KIND          OUTCOME     STATUS      PATH
awx-prod  5000   workflow_job  downloaded  failed      awx-prod/Ops/_workflows/5000
awx-prod  5120   job           reused      successful  awx-prod/Ops/infra/5120
awx-prod  5133   job           pending     running     awx-prod/Ops/infra/5133

awx-prod: 1 downloaded, 0 refreshed, 1 reused, 1 pending, 0 failed
```

## `awxlog get`

Downloads one run by number (US1). It follows the same reuse and token rules as `update`.

```text
awxlog get job ID      -s SERVER [--force] [--insecure]
awxlog get workflow ID -s SERVER [--force] [--insecure]
```

- `get job` on a job that belongs to a workflow downloads the **whole top-level workflow** and prints where the job was placed.
- `--server` is required when more than one server is configured.
- A run that does not exist gives exit code 1 with the message `server "awx-prod": job 1234 not found`. No folders are created.

## `awxlog list`

Lists the downloaded workflows and standalone jobs. It reads only the local tree and never contacts a server (FR-020).

```text
awxlog list [flags]
```

| Flag | Meaning |
|---|---|
| `-s, --server NAME` (repeatable) | Filter by server folder |
| `--org NAME`, `--project NAME` | Filter by path segment |
| `--kind workflow\|job` | Workflows only, or standalone jobs only (default: both) |
| `--status STATUS` (repeatable) | Filter by the status in the summary |
| `--since TIME`, `--until TIME` | Filter by start time in the summary. No default, so everything is listed. |
| `--pending` | Show only runs with a token file anywhere in the run |
| `--failed` | Show only runs that have a failed or errored job |
| `--sort started\|id\|server` | Defaults to `started`, newest first |

**Output**:
- `table` columns: `SERVER ORG PROJECT ID KIND STATUS STARTED JOBS FAILED PENDING`.
- `json`: an array of ListEntry.
- `name`: one relative path per line, so it can be piped to other tools or agents.

```text
$ awxlog list --kind workflow --failed
SERVER    ORG  PROJECT     ID    KIND      STATUS  STARTED               JOBS  FAILED  PENDING
awx-prod  Ops  _workflows  5000  workflow  failed  2026-12-03T08:00:12Z  3     1       no
```

## `awxlog ping`

Checks that each configured server can be reached and that its credentials work (US4).

```text
awxlog ping [-s SERVER]... [--insecure]
```

Prints `SERVER URL API_PATH TYPE VERSION TLS AUTH RESULT`, where `TLS` is one of `verified`, `custom-ca` or `UNVERIFIED`. Exits with 1 if any server fails.

## `awxlog version`

Prints `awxlog <version> (<commit>, <date>, <go version>)`. Use `-o json` for structured output.

## Messages (stderr), examples

- `WARN TLS verification disabled server=lab-awx`
- `ERROR certificate not trusted server=lab-awx hint="set ca_file or insecure_skip_verify for this server"`
- `ERROR authentication failed server=aap-acc status=401`
- `WARN run locked by another awxlog process server=awx-prod id=5000`

No message ever includes a token, a password or an `Authorization` header.
