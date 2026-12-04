## awxlog get

Download a single job or workflow by number

### Synopsis

Download one run. Asking for a job that ran inside a workflow downloads the
whole top-level workflow and reports where the job was placed.

### Options

```
  -h, --help   help for get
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
* [awxlog get job](awxlog_get_job.md)	 - Download job ID
* [awxlog get workflow](awxlog_get_workflow.md)	 - Download workflow ID

