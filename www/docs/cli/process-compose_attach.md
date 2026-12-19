## process-compose attach

Attach the Process Compose TUI Remotely to a Running Process Compose Server

```
process-compose attach [flags]
```

### Options

```
  -a, --address string         address of the target process compose server (default "localhost")
  -h, --help[=true|false]      help for attach
  -l, --log-length int         log length to display in TUI (default 1000)
  -r, --ref-rate duration      TUI refresh rate in seconds or as a Go duration string (e.g. 1s) (default 1)
  -R, --reverse[=true|false]   sort in reverse order
  -S, --sort string            sort column name. legal values (case insensitive): [AGE, CPU, EXIT, HEALTH, MEM, NAME, NAMESPACE, PID, RESTARTS, STATUS] (default "NAME")
      --theme string           select process compose theme (default "Default")
```

### Options inherited from parent commands

```
  -L, --log-file string                 Specify the log file path (env: PC_LOG_FILE) (default "/tmp/process-compose-<user>.log")
      --log-no-color[=true|false]       disable color output in the log file (env: PC_LOG_NO_COLOR)
      --no-server[=true|false]          disable HTTP server (env: PC_NO_SERVER)
      --ordered-shutdown[=true|false]   shut down processes in reverse dependency order
  -p, --port int                        port number (env: PC_PORT_NUM) (default 8080)
      --read-only[=true|false]          enable read-only mode (env: PC_READ_ONLY)
      --token-file string               path to a file containing the API token (env: PC_API_TOKEN_PATH)
  -u, --unix-socket string              path to unix socket (env: PC_SOCKET_PATH) (default "/tmp/process-compose-<pid>.sock")
  -U, --use-uds[=true|false]            use unix domain sockets instead of tcp
```

### SEE ALSO

* [process-compose](process-compose.md)	 - Processes scheduler and orchestrator

