## awxlog get workflow

Download workflow ID

```
awxlog get workflow ID [flags]
```

### Options

```
      --force            download again even when the local copy is complete
  -h, --help             help for workflow
      --insecure         skip TLS verification for the --server named
  -s, --server strings   server to query (required when several are configured)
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

* [awxlog get](awxlog_get.md)	 - Download a single job or workflow by number

