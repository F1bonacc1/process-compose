# Logger

## Per Process Log Collection

```yaml
process2:
  log_location: ./pc.process2.log #if undefined or empty no logs will be saved
```

Captures StdOut and StdErr output

## Merge into a single file (Unified Logging)

```yaml
environment:
  - "ABC=42"
log_location: ./pc.global.log #if undefined or empty, no logs will be saved (if not defined per process)
processes:
  process2:
    command: "chmod 666 /path/to/file"
```

## Process compose console log level

```yaml
log_level: info # other options: "trace", "debug", "info", "warn", "error", "fatal", "panic"
processes:
  process2:
    command: "chmod 666 /path/to/file"
```

This setting controls the `process-compose` log level. The processes log level should be defined inside the process. It is recommended to support this definition with an environment variable in `process-compose.yaml`

## Log Rotation

```yaml
# unified log
version: "0.5"
log_level: info 
log_location: /tmp/pc.log
log_configuration:
  rotation:
    max_size_mb: 1  # the max size in MB of the logfile before it's rolled
    max_age_days: 3 # the max age in days to keep a logfile
    max_backups: 3  # the max number of rolled files to keep
    compress: true  # determines if the rotated log files should be compressed using gzip. The default is false

#process level logging (same syntax)
processes:
  someProc:
    command: "some command"
    log_configuration:
      rotation:
        max_size_mb: 1  # the max size in MB of the logfile before it's rolled
        max_age_days: 3 # the max age in days to keep a logfile
        max_backups: 3  # the max number of rolled files to keep
        compress: true  # determines if the rotated log files should be compressed using gzip. The default is false
```

## Logger Configuration

```yaml
log_configuration:
  fields_order: ["time", "level", "message"] # order of logging fields. The default is time, level, message
  disable_json: true                         # output as plain text. The default is false
  timestamp_format: "06-01-02 15:04:05.000"  # timestamp format. The default is RFC3339
  no_metadata: true                          # don't log process name and replica number
  add_timestamp: true                        # add timestamp to the logger. Default is false
  no_color: true                             # disable ANSII colors in the logger. Default is false
  flush_each_line: true                      # disable buffering and flush each line to the log file. Default is false
```

| Parameter Name     | Description                                                  | Depends On                                                   | Default Value                                                |
| ------------------ | ------------------------------------------------------------ | ------------------------------------------------------------ | ------------------------------------------------------------ |
| `fields_order`     | Order of the logging fields. The default is time, level, message. In case one of the fields is omitted, it will be missing in the log as well. | `disable_json: true`<br />`add_timestamp: true` for `"time"` | `["time", "level", "message"]`                               |
| `disable_json`     | Disables JSON logging format. Use *Console Mode Format*.     |                                                              | `false`                                                      |
| `timestamp_format` | Sets the format of the logger [timestamp](https://pkg.go.dev/time#pkg-constants). | `add_timestamp: true`                                        | If `disable_json: true`:`3:04PM`<br />If `disable_json: false`:`"2006-01-02T15:04:05Z07:00"` |
| `no_metadata`      | Don't log the process name and replica number.               |                                                              | `false`                                                      |
| `add_timestamp`    | Add timestamp to the logger. Useful for processes without an internal logger. |                                                              | `false`                                                      |
| `no_color`         | Disable ANSII colors in the log file.                        | `disable_json: true`                                         | `false`                                                      |
| `flush_each_line`  | Disable buffering and flush each line to the log file.       |                                                              | `false`                                                      |

## Console Output Without the TUI

When the TUI is disabled (`-t=false`), process-compose prints the output of every process to its own stdout, prefixing each line with the process name:

```
[api	] INFO:     Uvicorn running on http://127.0.0.1:8000
[worker	] processing job 42
```

### Process Name Color

By default, the color of the name prefix is derived from the process name, so it stays the same across runs but different processes can end up with the same color. Use `color` to choose it:

```yaml
processes:
  api:
    command: "uvicorn app.main:app"
    color: "#5fafff"
  worker:
    command: "python worker.py"
    color: 214
  db:
    command: "postgres -D ./data"
    color: bright-magenta
```

`color` accepts:

| Format                 | Example                    | Notes                                                                                       |
|------------------------|----------------------------|---------------------------------------------------------------------------------------------|
| Color name             | `cyan`, `bright-cyan`      | `black`, `red`, `green`, `yellow`, `blue`, `magenta`, `cyan`, `white` and their `bright-` variants. Follows your terminal theme. |
| 256-color palette index | `214`                      | `0`-`255`. Requires a 256-color terminal.                                                    |
| Hex RGB                | `"#5fafff"`                | Requires a true-color terminal. Quote it, since `#` starts a YAML comment.                   |

All replicas of a process share its color. An invalid color is reported as a warning and the default color is used instead, unless [`is_strict`](configuration.md#strict-configuration-validation) is set, in which case the project fails to load.

### Stderr Color

By default, lines a process writes to stderr are printed in red. Many tools write ordinary output to stderr, so this can be turned off for a process or for the whole project:

```yaml
disable_stderr_color: true # all processes

processes:
  api:
    command: "uvicorn app.main:app"
    disable_stderr_color: true # only this process
```

Stderr is printed without color when either the project or the process sets `disable_stderr_color: true`. Neither setting affects the TUI or the log files, which never color stderr.

> :bulb: Both settings only change the colors process-compose adds. ANSI colors written by the processes themselves are printed as they are. Setting the `NO_COLOR` environment variable, or redirecting the output to a file or a pipe, turns off the colors process-compose adds.

## Process Compose Internal Log

Default log location: `/tmp/process-compose-$USER.log`

### Client Commands and `PC_LOG_FILE`

Client commands (`down`, `attach`, `list`, `process`, `project`, `namespace`) write to
their own log file so they don't overwrite the log of a running `process-compose`
server. By default that's `/tmp/process-compose-$USER-client.log`, next to the
server's `/tmp/process-compose-$USER.log`.

`PC_LOG_FILE` sets the server's path, and the clients follow it to a sibling file with a
`-client` suffix. Exporting `PC_LOG_FILE=.pc/logs/pc.log` in your shell sends the server
to `.pc/logs/pc.log` and every client command to `.pc/logs/pc-client.log`.

Use `PC_CLIENT_LOG_FILE` to place the client log yourself:

```shell
export PC_LOG_FILE=.pc/logs/process-compose.log
export PC_CLIENT_LOG_FILE=.pc/logs/client.log
```

For client commands the precedence is `--log-file`, then `PC_CLIENT_LOG_FILE`, then the
`-client` sibling of `PC_LOG_FILE`, then `/tmp/process-compose-$USER-client.log`.

> :warning: Each invocation truncates its log file on open. Don't point a client command at the server's log file with an explicit `--log-file` - it would start the server's log over.

By default, the internal log file contains ANSI color codes. You can disable color output using the `--log-no-color` flag or the `PC_LOG_NO_COLOR` environment variable.

```bash
process-compose --log-no-color
# OR
export PC_LOG_NO_COLOR=1
process-compose
```

> :bulb: It is recommended to add the following process configuration to your `process-compose.yaml`:

```yaml
processes:
  pc_log:
    command: "tail -f -n100 process-compose-${USER}.log"
    working_dir: "/tmp"
```

This will allow you to spot any issues with the processes execution, without leaving the `process-compose` TUI.
