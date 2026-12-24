#!/usr/bin/env bash
# Remove the local k3d cluster (and with it the namespace, PVCs and data).
#   bash scripts/teardown.sh          # delete the k3d cluster
#   bash scripts/teardown.sh --all    # also stop docker compose and delete its volumes
set -euo pipefail

CLUSTER="${CLUSTER:-todo-platform}"
cd "$(dirname "$0")/.."

if k3d cluster list "$CLUSTER" >/dev/null 2>&1; then
  k3d cluster delete "$CLUSTER"
else
  echo ">> k3d cluster $CLUSTER not found, nothing to delete"
fi

if [ "${1:-}" = "--all" ]; then
  docker compose down -v --remove-orphans
fi
