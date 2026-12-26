#!/usr/bin/env sh
# Shared by aws.sh, azure.sh and gcp.sh: starts, stops or checks one emulator container.
# An existing container is started again, never replaced, and nothing here deletes one.
# Usage: HEALTH_PATH=/health emulator.sh <start|stop|status> <name> <image> <port> [KEY=value ...]
set -eu
action=$1 name=$2 image=$3 port=$4
shift 4

healthy() { curl -fsS "http://localhost:$port$HEALTH_PATH" >/dev/null 2>&1; }

wait_until_healthy() {
  for _try in $(seq 1 60); do
    healthy && return 0
    sleep 1
  done
  docker logs --tail 30 "$name" >&2
  echo "$name did not answer on port $port" >&2
  return 1
}

create() {
  docker image inspect "$image" >/dev/null 2>&1 || docker pull "$image"
  for pair in "$@"; do set -- "$@" -e "$pair"; shift; done
  MSYS_NO_PATHCONV=1 docker run -d --name "$name" -u root \
    --add-host host.docker.internal:host-gateway \
    -p "127.0.0.1:$port:$port" -v /var/run/docker.sock:/var/run/docker.sock \
    "$@" "$image" >/dev/null
}

start() {
  docker info >/dev/null 2>&1 || { echo "Docker is not running" >&2; exit 1; }
  if docker container inspect "$name" >/dev/null 2>&1; then docker start "$name" >/dev/null; else create "$@"; fi
  wait_until_healthy
  echo "$name is ready on http://localhost:$port"
}

case $action in
  start) start "$@" ;;
  stop) docker stop "$name" ;;
  status) healthy && echo "$name is ready" ;;
  *) echo "Unknown action: $action" >&2; exit 2 ;;
esac
