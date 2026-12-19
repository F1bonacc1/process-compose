## process-compose process logs truncate

Truncate the logs for a running or stopped process

```
process-compose process logs truncate [PROCESS] [flags]
```

### Options

```
  -h, --help[=true|false]   help for truncate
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

* [process-compose process logs](process-compose_process_logs.md)	 - Fetch the logs of a process(es). For multiple processes, separate them with a comma (proc1,proc2)

