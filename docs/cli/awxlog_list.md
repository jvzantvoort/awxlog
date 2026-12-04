## awxlog list

List downloaded workflows and jobs (local only, no server contact)

```
awxlog list [flags]
```

### Examples

```
  awxlog list --kind workflow --failed
  awxlog list --pending -o name
```

### Options

```
      --failed            only runs with a failed or errored job
  -h, --help              help for list
      --kind string       workflow or job (default: both)
      --org strings       organisation folder filter
      --pending           only runs with an awxlog.pending token
      --project strings   project folder filter
  -s, --server strings    server folder filter
      --since string      only runs started at or after this time
      --sort string       sort by started (newest first), id or server (default "started")
      --status strings    status filter
      --until string      only runs started before this time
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

