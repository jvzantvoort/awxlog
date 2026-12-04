## awxlog

Download job and workflow logs from AWX, AAP and Ascender

### Synopsis

awxlog downloads job and workflow runs from one or more AWX, Red Hat Ansible
Automation Platform and Ascender servers into a stable tree:

  <server>/<organisation>/<project>/<workflow|job id>/<job id>/

Workflows use "_workflows" as their project folder. A folder containing
awxlog.pending is incomplete or still running and is refreshed on the next
request; a folder without it is final and reused as-is.

### Options

```
      --config string       config file (default $XDG_CONFIG_HOME/awxlog/config.yaml)
  -h, --help                help for awxlog
      --log-format string   log format on stderr: text|json (default "text")
      --log-level string    log level: debug|info|warn|error (default "info")
  -o, --output string       result format on stdout: table|json (list: also name) (default "table")
  -d, --output-dir string   root of the download tree (default: output_dir from config, else .)
```

### SEE ALSO

* [awxlog get](awxlog_get.md)	 - Download a single job or workflow by number
* [awxlog list](awxlog_list.md)	 - List downloaded workflows and jobs (local only, no server contact)
* [awxlog ping](awxlog_ping.md)	 - Check reachability, TLS trust and credentials of the configured servers
* [awxlog update](awxlog_update.md)	 - Download every run in a time window (default: the last 7 days)
* [awxlog version](awxlog_version.md)	 - Print version information

