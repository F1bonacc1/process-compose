## process-compose process send-keys

Send keystroke(s) to an interactive process's stdin

### Synopsis

Send keystroke(s) to a running interactive process's stdin.

The process must be configured with is_interactive: true. Control keys can be
expressed with escape sequences, e.g. '\x03' for Ctrl-C, '\r' for Enter.

```
process-compose process send-keys [PROCESS] [KEYS] [flags]
```

### Options

```
  -h, --help[=true|false]   help for send-keys
```

### Options inherited from parent commands

```
  -a, --address string                  address of the target process compose server (default "localhost")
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

* [process-compose process](process-compose_process.md)	 - Execute operations on the available processes

