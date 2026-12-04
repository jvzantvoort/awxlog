# awxlog

`awxlog` downloads job and workflow logs from **AWX**, **Red Hat Ansible Automation
Platform (AAP)** and **Ascender**. It writes them into a stable folder tree that
engineers and analysis agents can read offline to write reports and debug
recurring problems.

```text
<output_dir>/<server>/<organisation>/<project>/<workflow|job id>/<job id>/
    job.json  stdout.txt  extra_vars.json  host_summaries.json  events.jsonl  summary.json
```

It is **read-only**: it never launches, cancels or changes anything on a server.

## Install

Download a release archive (linux, darwin or windows; amd64 or arm64) from the
GitHub releases page, or build from source:

```bash
go install github.com/jvzantvoort/awxlog@latest
# or
make build   # -> bin/awxlog
```

## Configure

Create `~/.config/awxlog/config.yaml` (or `$XDG_CONFIG_HOME/awxlog/config.yaml`,
or pass `--config`). See [docs/config.example.yaml](docs/config.example.yaml):

```yaml
output_dir: ~/awxlogs
servers:
  awx-prod:
    url: https://awx.example.internal
    token_env: AWX_PROD_TOKEN          # token read from the environment
    ca_file: /etc/pki/tls/certs/internal-ca.pem
  lab:
    url: https://10.0.0.15
    username: admin
    password_env: LAB_PASSWORD
    insecure_skip_verify: true         # warned about on every run
```

Each server needs exactly one way to log in: a token (`token_env`, `token_file`
or `token`), or `username` with `password_env`/`password`. Prefer the `*_env` and
`*_file` forms so secrets stay out of the config file and your shell history.
awxlog warns when a config file containing a literal secret can be read by other
users. Server names are case-insensitive.

Global settings can also come from the environment: `AWXLOG_CONFIG`,
`AWXLOG_OUTPUT_DIR`, `AWXLOG_CONCURRENCY`, `AWXLOG_LOG_LEVEL` and `AWXLOG_LOG_FORMAT`.

## Use

```bash
awxlog ping                                   # check reachability, TLS trust and login
awxlog update                                 # everything from the last 7 days, all servers
awxlog update --since 2026-12-01 -s awx-prod  # one server, from a date
awxlog update --since 36h --org Ops --status failed
awxlog get job 1234 -s awx-prod               # one job (its whole workflow if it ran in one)
awxlog get workflow 5000 -s awx-prod
awxlog list --kind workflow --failed          # what is on disk (no server contact)
awxlog list --pending -o name                 # runs that are still incomplete
```

`--since` and `--until` accept RFC 3339 timestamps, `YYYY-MM-DD`, `"YYYY-MM-DD HH:MM"`
(local time) or a duration such as `7d`, `36h`, `2w` or `90m`, counted back from
`--until`. `-o json` prints machine-readable results. The full command reference
is in [docs/cli](docs/cli) (regenerate it with `make docs`).

## Folder layout

| Level | Value |
|---|---|
| `<server>` | the server's name in the config |
| `<organisation>` | the run's organisation, or `_no_organisation` |
| `<project>` | the job's project; `_workflows` for workflows; `_no_project` for runs without a project |
| `<workflow\|job id>` | the top-level run: the outermost workflow, or the standalone job itself |
| `<job id>` | each job inside it (a standalone job is stored as `<id>/<id>/`); a nested workflow has its own folder holding its `workflow.json` |

Every run folder contains a `summary.json` with the same fields for every server
type. The fields are listed in
[specs/001-awx-log-download/contracts/summary.schema.json](specs/001-awx-log-download/contracts/summary.schema.json):
status, timing, template, failed and unreachable hosts, failed tasks, and which
targets are present or missing. A workflow folder also has `workflow.json`,
`workflow_nodes.json` (the graph) and a summary listing every child.

Folder names are cleaned so they are safe on any filesystem. Once a run has been
downloaded its folder stays where it is, even if the organisation or project is
renamed later.

## The `awxlog.pending` token

| Folder state | Meaning | Next `update`/`get` |
|---|---|---|
| contains `awxlog.pending` | the run was still running, or not everything was saved (the file says why) | downloads it again; removes the token once the run is finished and complete |
| no `awxlog.pending` | the local copy is final | reuses it; nothing is downloaded (unless `--force`) |

The token is written *before* anything is downloaded and removed last, so an
interrupted download never looks complete. A workflow loses its token only when
the workflow is finished **and** all of its jobs are complete. Only one awxlog
process can write a run at a time: a second one reports `locked`.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | everything requested was downloaded, refreshed or reused (runs that are still running count as success) |
| 1 | partial failure: a run failed or was locked, or some server was unreachable |
| 2 | usage or configuration error |
| 3 | nothing could be done: every selected server was unreachable |

## TLS and security

- Certificates are verified by default. To trust an internal CA for a server, set
  `ca_file` (it is added to the system trust store).
- `insecure_skip_verify: true` or `--insecure` (which only affects the servers named
  with `--server`) turns verification off. awxlog then warns on every run.
- Plain `http://` URLs work but are warned about.
- Failed requests (network errors, 429/502/503/504) are retried with exponential
  backoff and jitter, and awxlog honours `Retry-After`. A broken event stream resumes
  where it stopped.
- Credentials are sent only to the configured host. They are never written to
  output, logs or downloaded files, and log fields named token, password or
  authorization are redacted.
- Values the server masks (e.g. `$encrypted$`) stay masked in `extra_vars.json`.

## Development

```bash
make test     # go test -race with coverage; uses an in-process fake AWX server
make lint     # golangci-lint
make vuln     # govulncheck
make snapshot # local GoReleaser build
```

An optional live smoke test runs against a real server:
`AWXLOG_E2E_URL=… AWXLOG_E2E_TOKEN=… go test -tags e2e ./test/e2e/...`.

CI (`.github/workflows/ci.yml`) lints, tests on linux, macOS and windows, builds
and runs govulncheck. Pushing a `v*` tag runs `.github/workflows/release.yml`,
which publishes archives, deb/rpm packages, checksums and SBOMs with GoReleaser.
The design documents are in [specs/001-awx-log-download](specs/001-awx-log-download).

## License

MIT. See [LICENSE](LICENSE).
