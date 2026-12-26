#!/bin/sh
# Prints the total memory (bytes) and CPU (percent of one core) used by the
# containers of a docker compose project, in the format that metrics_probe reads.
# The arguments are passed to `docker compose`, e.g. -f other-compose.yaml.
set -eu

ids=$(docker compose "$@" ps -q)
if [ -z "$ids" ]; then
  echo '{"mem": 0, "cpu": 0}'
  exit 0
fi

# Assigned first, so that a failure of docker is not hidden by the pipe.
# shellcheck disable=SC2086 # one argument per container
stats=$(docker stats --no-stream --format '{{.CPUPerc}} {{.MemUsage}}' $ids)

# Input lines look like: 0.52% 12.3MiB / 7.6GiB
echo "$stats" | LC_ALL=C awk '
  BEGIN {
    unit["B"] = 1
    unit["KiB"] = 1024
    unit["MiB"] = 1024 * unit["KiB"]
    unit["GiB"] = 1024 * unit["MiB"]
    unit["TiB"] = 1024 * unit["GiB"]
  }
  {
    cpu += $1
    suffix = $2
    sub(/^[0-9.]+/, "", suffix)
    mem += $2 * unit[suffix]
  }
  END { printf "{\"mem\": %.0f, \"cpu\": %.2f}\n", mem, cpu }
'
