## awxlog update

Download every run in a time window (default: the last 7 days)

### Synopsis

Download every job and workflow that started (or finished, with --by finished)
in [--since, --until) from all enabled servers or those named with --server.

Times: RFC 3339, YYYY-MM-DD, "YYYY-MM-DD HH:MM" (local time) or a duration
such as 7d, 36h, 2w, 90m counted back from --until.

Runs whose local folder is complete are reused; runs with awxlog.pending are
refreshed. A job that ran inside a workflow is stored with its workflow.

```
awxlog update [flags]
```

### Examples

```
  awxlog update
  awxlog update --since 2026-12-01 -s awx-prod
  awxlog update --since 1d --org Ops --status failed -o json
```

### Options

```
      --by string          timestamp that decides the window: started|finished (default "started")
  -j, --concurrency int    top-level runs fetched in parallel (default 4)
      --dry-run            show what would be downloaded, reused or refreshed; write nothing
      --force              download again even when the local copy is complete
  -h, --help               help for update
      --insecure           skip TLS verification for the servers named with --server
      --org strings        organisation filter
      --project strings    project filter (a workflow is kept when any child matches)
  -s, --server strings     servers to query (default: all enabled)
      --since string       start of the window (default "7d")
      --status strings     remote status filter
      --template strings   template name filter
      --type strings       run types to include (default [job,workflow_job])
      --until string       end of the window, exclusive (default: now)
```

### Options inherited from parent commands

```
      --config string       config file (default $XDG_CONFIG_HOME/awxlog/config.yaml)
      --log-format string   log format on stderr: text|json (default "text")
      --log-level string    log level: debug|info|warn|error (default "info")
  -o, --output string       result format on stdout: table|json (list: also name) (default "table")
  -d, --output-dir string   root of the download tree (default: output_dir from config, else .)
```

### SEE ALSO

* [awxlog](awxlog.md)	 - Download job and workflow logs from AWX, AAP and Ascender

