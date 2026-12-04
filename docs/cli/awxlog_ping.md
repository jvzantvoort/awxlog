## awxlog ping

Check reachability, TLS trust and credentials of the configured servers

```
awxlog ping [flags]
```

### Options

```
  -h, --help             help for ping
      --insecure         skip TLS verification for the servers named with --server
  -s, --server strings   servers to check (default: all enabled)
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

