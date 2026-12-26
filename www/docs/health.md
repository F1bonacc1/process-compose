# Health Checks

Many applications running for long periods of time eventually transition to broken states, and cannot recover except by being restarted. Process Compose provides liveness and readiness probes to detect and remedy such situations.

Probes configuration and functionality are designed to work similarly to [Kubernetes liveness and readiness probes](https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/).

## Liveness Probe

Liveness probes are used to monitor a [**daemon's**](launcher.md#background-detached-processes) state. If unhealthy, the daemon will transition to the next defined [`availability`](launcher.md#auto-restart-on-exit) state. If it's `always` this will cause a restart, if none the daemon will transition to the completed or failed state.

```yaml
processes:
  nginx:
    command: "docker run -d --rm -p80:80 --name nginx_test nginx"
    is_daemon: true
    shutdown:
      command: "docker stop nginx_test"
      signal: 15
      timeout_seconds: 5
    liveness_probe:
      exec:
        command: "[ $(docker inspect -f '{{.State.Running}}' nginx_test) = 'true' ]"
        working_dir: /tmp # if not specified the process working dir will be used
      initial_delay_seconds: 5
      period_seconds: 2
      timeout_seconds: 5
      success_threshold: 1
      failure_threshold: 3
```

## Readiness Probe

Readiness probes are used to monitor a **process's** state. If the process is unhealthy, it can be restarted according to the [`availability`](launcher.md#auto-restart-on-exit) policy.

```yaml
processes:
  nginx:
    command: "docker run -d --rm -p80:80 --name nginx_test nginx"
    is_daemon: true
    shutdown:
      command: "docker stop nginx_test"
    readiness_probe:
      http_get:
        host: 127.0.0.1
        scheme: http
        path: "/"
        port: 80
      initial_delay_seconds: 5
      period_seconds: 10
      timeout_seconds: 5
      success_threshold: 1
      failure_threshold: 3
```

A readiness probe can be combined with a `ready_log_line`, so that one dependent waits for the log line and another waits for the probe. See [Combining with a Readiness Probe](launcher.md#combining-with-a-readiness-probe).

Each probe type (`liveness_probe` or `readiness_probe`) can be configured to use one of the 2 mutually exclusive modes:

1. `exec`: Will run a configured `command` and based on the `exit code` decide if the process is in a correct state. 0 indicates success. Any other value indicates failure.
2. `http_get`: For an HTTP probe, the Process Compose sends an HTTP request to the specified path and port to perform the check. Response code 200 indicates success. Any other value indicates failure.
   - `host`: Host name to connect to.
   - `scheme`: Scheme to use for connecting to the host (HTTP or HTTPS). Defaults to HTTP.
   - `path`: Path to access on the HTTP server. Defaults to /.
   - `port`: Number of port to access the process. The number must be in the range 1 to 65535.
   - `headers`: Optional headers to send.
   - `status_code`: Optional. Defaults to 200.

## Configure Probes

Probes have a number of fields that you can use to control the behavior of liveness and readiness checks more precisely:

- `initial_delay_seconds`: Number of seconds after the container has started before liveness or readiness probes are initiated. Defaults to 0 seconds. The minimum value is 0.
- `period_seconds`: How often (in seconds) to perform the probe. Defaults to 10 seconds. The minimum value is 1.
- `timeout_seconds`: Number of seconds after which the probe times out. Defaults to 1 second. The minimum value is 1.
- `success_threshold`: Minimum consecutive successes for the probe to be considered successful after failing. Defaults to 1. Must be 1 for liveness and startup Probes. The minimum value is 1. **Note**: this value is not respected and was added as a placeholder for future implementation.
- `failure_threshold`: When a probe fails, Process Compose will try `failure_threshold` times before giving up. Giving up in case of readiness probe means restarting the process. In case of liveness probe and `is_daemon` set to `true` the daemon will be considered stopped. Process Compose will follow the availability configuration to decide if restart is needed.  Defaults to 3. The minimum value is 1.

## Auto Restart if not Healthy

In order to ensure that the process is restarted (and not transitioned to a completed state) in case of readiness check fail, please make sure to define the `availability` configuration. For background (`is_daemon=true`) processes, the `restart` policy should be `always`.

## Metrics Probe

The `MEM` and `CPU` columns show the usage of a process, and with `--recursive-metrics` that of its children as well. Work that a process hands over to something else, such as the containers that `docker compose` starts under the Docker daemon, is not included in either case. A `metrics_probe` runs a command that reports this usage:

```yaml
processes:
  stack:
    command: "docker compose up"
    metrics_probe:
      exec:
        command: "./compose-metrics.sh"
        working_dir: /tmp # if not specified the process working dir will be used
      mode: add
      initial_delay_seconds: 0
      period_seconds: 10
      timeout_seconds: 5
```

The command must exit with 0 and print a JSON object to its standard output:

```json
{"mem": 12030312, "cpu": 0.16}
```

- `mem`: Memory in bytes.
- `cpu`: CPU in percent of a single core. It may exceed 100.

The `mode` defines what happens with these values:

- `add` (default): They are added to the usage of the process itself. Use it for a command that reports only what is missing, such as the usage of containers.
- `replace`: They are shown instead of the usage of the process itself. Use it for a command that measures the process as well, for example by reading a cgroup, or by counting shared memory only once.

For a [daemon](launcher.md#background-detached-processes), which has no usage of its own, both modes show the values as they are.

Either field can be omitted, in which case the usage of the process itself is shown for it. The same goes for both if the command fails, times out or prints something else, until the next successful run. The first of consecutive failures is written to the Process Compose log.

The fields that control the timing are:

- `initial_delay_seconds`: Number of seconds after the process has started before the command first runs. Defaults to 0.
- `period_seconds`: Number of seconds to wait between runs. Defaults to 10. The minimum value is 1.
- `timeout_seconds`: Number of seconds after which the command and the processes it started are killed. Defaults to 5. The minimum value is 1.

The command runs in the shell, with the working directory and the environment variables of the process, including `PC_PROC_NAME` and `PC_REPLICA_NUM`. `PC_PROC_PID` is the PID of the process, and is not set for a daemon. No arguments are added to it. Pass what the script needs in the command, where [variables](configuration.md#variables) can be used as well:

```yaml
processes:
  stack:
    command: "docker compose -f {{.FILE}} up"
    vars:
      FILE: docker-compose.yaml
    metrics_probe:
      exec:
        command: "./compose-metrics.sh -f {{.FILE}}"
```

See [examples/docker-compose-metrics](https://github.com/F1bonacc1/process-compose/tree/main/examples/docker-compose-metrics) for a script that sums up the usage of a `docker compose` project.

> :bulb: Process Compose renders `{{ }}` in the command as a [template](configuration.md#variables). To use a command that has its own, such as `docker stats --format`, put it in a script or set `is_template_disabled: true` on the process.
