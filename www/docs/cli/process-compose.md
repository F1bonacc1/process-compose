## process-compose

Processes scheduler and orchestrator

```
process-compose [flags]
```

### Options

```
      --address string                   address to listen on (env: PC_ADDRESS) (default "localhost")
  -f, --config stringArray               path to config files to load (env: PC_CONFIG_FILES)
      --detach-on-success[=true|false]   detach the process-compose TUI after successful startup. Requires --detached-with-tui
  -D, --detached[=true|false]            run process-compose in detached mode
      --detached-with-tui[=true|false]   run process-compose in detached mode with TUI
      --disable-dotenv[=true|false]      disable .env file loading (env: PC_DISABLE_DOTENV=1)
      --dry-run[=true|false]             validate the config and exit
  -e, --env stringArray                  path to env files to load (default [.env])
  -h, --help[=true|false]                help for process-compose
  -d, --hide-disabled[=true|false]       hide disabled processes (env: PC_HIDE_DISABLED_PROC)
      --keep-project[=true|false]        keep the project running even after all processes exit
  -L, --log-file string                  Specify the log file path (env: PC_LOG_FILE) (default "/tmp/process-compose-<user>.log")
      --log-no-color[=true|false]        disable color output in the log file (env: PC_LOG_NO_COLOR)
      --logs-truncate[=true|false]       truncate process logs buffer on startup
  -n, --namespace stringArray            run only specified namespaces (default all, env: PC_NAMESPACES)
      --no-server[=true|false]           disable HTTP server (env: PC_NO_SERVER)
      --no-watch[=true|false]            disable file watching, ignoring all 'watch' configuration (env: PC_NO_WATCH)
      --ordered-shutdown[=true|false]    shut down processes in reverse dependency order
  -p, --port int                         port number (env: PC_PORT_NUM) (default 8080)
      --read-only[=true|false]           enable read-only mode (env: PC_READ_ONLY)
      --recursive-metrics[=true|false]   collect metrics recursively (env: PC_RECURSIVE_METRICS)
  -r, --ref-rate duration                TUI refresh interval in seconds or as a Go duration string (e.g. 1s) (default 1)
  -R, --reverse[=true|false]             sort in reverse order
      --shortcuts stringArray            paths to shortcut config files to load (env: PC_SHORTCUTS_FILES) (default [/home/<user>/.config/process-compose/shortcuts.yml])
      --slow-ref-rate duration           Slow(er) refresh interval for resources (CPU, RAM) in seconds or as a Go duration string (e.g. 1s). The value should be higher than --ref-rate (default 1)
  -S, --sort string                      sort column name. legal values (case insensitive): [AGE, CPU, EXIT, HEALTH, MEM, NAME, NAMESPACE, PID, RESTARTS, STATUS] (default "NAME")
      --theme string                     select process compose theme (default "Default")
      --token-file string                path to a file containing the API token (env: PC_API_TOKEN_PATH)
  -t, --tui[=true|false]                 enable TUI (disable with -t=false) (env: PC_DISABLE_TUI) (default true)
      --tui-fs[=true|false]              enable TUI full screen (env: PC_TUI_FULL_SCREEN=1)
  -u, --unix-socket string               path to unix socket (env: PC_SOCKET_PATH) (default "/tmp/process-compose-<pid>.sock")
  -U, --use-uds[=true|false]             use unix domain sockets instead of tcp
```

### SEE ALSO

* [process-compose analyze](process-compose_analyze.md)	 - Analyze startup timing and dependency information
* [process-compose attach](process-compose_attach.md)	 - Attach the Process Compose TUI Remotely to a Running Process Compose Server
* [process-compose completion](process-compose_completion.md)	 - Generate the autocompletion script for the specified shell
* [process-compose down](process-compose_down.md)	 - Stops all the running processes and terminates the Process Compose
* [process-compose graph](process-compose_graph.md)	 - Display process dependency graph
* [process-compose info](process-compose_info.md)	 - Print configuration info
* [process-compose list](process-compose_list.md)	 - List available processes
* [process-compose namespace](process-compose_namespace.md)	 - Perform operations on a namespace (start, stop, restart, list)
* [process-compose process](process-compose_process.md)	 - Execute operations on the available processes
* [process-compose project](process-compose_project.md)	 - Execute operations on a running Process Compose project
* [process-compose recipe](process-compose_recipe.md)	 - Manage process-compose recipes
* [process-compose run](process-compose_run.md)	 - Run PROCESS in the foreground, and its dependencies in the background
* [process-compose up](process-compose_up.md)	 - Run process compose project
* [process-compose version](process-compose_version.md)	 - Print version and build info

