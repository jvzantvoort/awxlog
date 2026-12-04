# Quickstart & Validation: awxlog

These scenarios show end to end that the feature meets the [spec](./spec.md). The command details are in [contracts/cli.md](./contracts/cli.md), the configuration in [contracts/config.md](./contracts/config.md), and the file layout in [data-model.md](./data-model.md).

## Prerequisites

- Go 1.25 or later (to build), plus `make` (optional).
- To run the automated suite: nothing else. It uses a fake AWX server over TLS.
- For a manual check against a real server: read access to an AWX, AAP or Ascender instance and a personal access token.

## Build and automated checks

```bash
go build -o bin/awxlog .
go test -race ./...            # unit tests and fake-server integration tests (every US scenario)
golangci-lint run              # same linter configuration as CI
./bin/awxlog version
```

Expected: every test passes, and `version` prints the version, commit and date. A local build shows `dev`.

## Scenario map

Each automated test lives under `internal/...` or `cmd/...` and is named after the scenario it covers.

| Scenario | Test focus | Expected outcome |
|---|---|---|
| US1-1 | `get job` on a finished standalone job | `srv/Org/proj/1234/1234/` holds the six targets and no `awxlog.pending` |
| US1-2 | `get workflow` with 3 children | `srv/Org/_workflows/5000/` holds the workflow files and the folders `5001/`, `5002/`, `5003/` |
| US1-3 | `get job` on an unknown ID | Exit code 1, the message names the job, and no folders exist |
| US2-1 | `update` over 2 fake servers | 25 runs present |
| US2-2 | One fake server down | The other server's runs are present, the report shows the error, exit code 1 |
| US2-3 | `--org Ops` | Only Ops runs |
| US3-1/2 | Fake job goes from running to successful between two calls | First call: token present. Second call: files refreshed and token gone. |
| US3-3 | Third call | No artifact endpoints are hit (checked with the fake server's request counter), and the outcome is `reused` |
| US3-4 | Running workflow with a mix of finished and running children | The token sits only on the workflow folder and on the running children |
| US3-5 | `--force` | Artifacts are fetched again |
| US4-1 | Self-signed certificate, no trust settings | Refused, and the hint names `ca_file` |
| US4-2 | `insecure_skip_verify` | Succeeds, with a WARN naming the server |
| US4-3/4 | Fake 503s and dropped connections | Retried until it succeeds. Once retries run out, the token is kept. |
| US5-1 | Failed job fixture | `summary.json` lists the failed hosts and tasks and validates against `contracts/summary.schema.json` |
| Edge | Crash in the middle of a download (cancel the context) | Folder has `awxlog.pending` with reason `interrupted` |
| Edge | Two copies of the tool on the same root | The second one reports `locked` and nothing is corrupted |

## Manual smoke test against a real server

```bash
mkdir -p ~/.config/awxlog
cat > ~/.config/awxlog/config.yaml <<'EOF'
output_dir: ~/awxlogs
servers:
  lab:
    url: https://awx.lab.internal
    token_env: AWX_LAB_TOKEN
    ca_file: /path/to/lab-ca.pem      # or: insecure_skip_verify: true
EOF
export AWX_LAB_TOKEN=...              # not passed on the command line

awxlog ping                           # expect: lab ... TLS=custom-ca AUTH=ok RESULT=ok
awxlog update --since 1d              # downloads the last 24 hours
awxlog update --since 1d              # run again: completed runs are "reused"
awxlog list --kind workflow
awxlog list --pending -o name         # runs that were still in progress
find ~/awxlogs -name awxlog.pending   # these should disappear once the runs finish and update runs again
```

## Optional live end-to-end test

```bash
AWXLOG_E2E_URL=https://awx.lab.internal AWXLOG_E2E_TOKEN=... \
AWXLOG_E2E_INSECURE=1 go test -run E2E ./test/e2e/...
```

The test is skipped when these variables are not set. CI never sets them.

## Release check

Push a tag `vX.Y.Z`. The `release` workflow then publishes archives for linux, darwin and windows on amd64 and arm64, along with `checksums.txt` and SBOMs. Running `awxlog version` on a downloaded binary prints `vX.Y.Z`.
