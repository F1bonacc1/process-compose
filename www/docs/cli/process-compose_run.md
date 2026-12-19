## process-compose run

Run PROCESS in the foreground, and its dependencies in the background

### Synopsis

Run selected process with std(in|out|err) attached, while other processes run in the background.
Command line arguments, provided after --, are passed to the PROCESS.

```
process-compose run PROCESS [flags] -- [process_args]
```

### Options

```
  -f, --config stringArray            path to config files to load (env: PC_CONFIG_FILES)
      --disable-dotenv[=true|false]   disable .env file loading (env: PC_DISABLE_DOTENV=1)
  -h, --help[=true|false]             help for run
      --no-deps[=true|false]          don't start dependent processes
```

### Options inherited from parent commands

```
      --address string                  address to listen on (env: PC_ADDRESS) (default "localhost")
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

