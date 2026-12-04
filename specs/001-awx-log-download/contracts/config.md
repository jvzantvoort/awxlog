# Configuration Contract

The tool reads configuration with viper from YAML, at `$XDG_CONFIG_HOME/awxlog/config.yaml` (or `~/.config/awxlog/config.yaml`). Use `--config` or `AWXLOG_CONFIG` to point elsewhere.

Precedence, highest first: flags, environment (`AWXLOG_*`), config file, defaults.

```yaml
output_dir: ~/awxlogs          # root of the download tree
concurrency: 4
log_level: info

servers:
  awx-prod:
    url: https://awx.example.internal
    type: awx                  # awx | aap | ascender | auto (default)
    token_env: AWX_PROD_TOKEN  # read the token from this environment variable
    ca_file: /etc/pki/tls/certs/internal-ca.pem

  aap-acc:
    url: https://aap-acc.example.internal
    type: aap
    # api_path: /api/controller/v2/   # optional; detected automatically
    token_file: ~/.config/awxlog/aap-acc.token
    retries: 8
    retry_wait: 2s             # base of the exponential backoff (default 1s)
    timeout: 120s

  lab-ascender:
    url: https://10.0.0.15
    type: ascender
    username: admin
    password_env: LAB_PASSWORD
    insecure_skip_verify: true # self-signed lab certificate; logs a warning on every run
    proxy: http://proxy.example.internal:3128

  old-awx:
    url: https://old-awx.example.internal
    enabled: false             # skipped unless named with -s
```

## Rules

- The server key is the folder name, so it must match `^[A-Za-z0-9._-]+$`. Keys are case-insensitive: viper stores them lower-case, so `AWX-Prod` becomes the folder `awx-prod`.
- Each server must have exactly one auth source: a token (`token_env`, `token_file` or `token`) or a username/password pair.
- Literal `token` and `password` values are allowed. If the file is readable by group or others, the tool logs a WARN.
- `~` in path values is expanded.
- If any server definition is invalid, `update`, `get` and `ping` exit with code 2 and name the server and the field. `list` does not need the config file and never fails because of it.
- Environment overrides for global keys: `AWXLOG_OUTPUT_DIR`, `AWXLOG_CONCURRENCY`, `AWXLOG_LOG_LEVEL`. Per-server secrets come only through `token_env` / `password_env`, not through viper's automatic env mapping, to avoid ambiguous key names.
