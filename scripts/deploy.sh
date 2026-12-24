#!/usr/bin/env bash
# Deploy the platform to a local k3d cluster.
#   bash scripts/deploy.sh
# Creates the cluster "todo-platform" if missing (host ports 8081/8082 mapped to
# NodePorts 30081/30082), builds and imports both images, creates the JWT Secret
# once, applies deployments/kubernetes with kustomize and waits for the rollout.
# Requires: docker, k3d, kubectl. Re-running it is safe (idempotent).
set -euo pipefail

CLUSTER="${CLUSTER:-todo-platform}"
NAMESPACE="todo-platform"
SECRET="todo-platform-secrets"
TAG="${TAG:-dev}"
CTX="k3d-${CLUSTER}"

cd "$(dirname "$0")/.."
k() { kubectl --context "$CTX" "$@"; }

if ! k3d cluster list "$CLUSTER" >/dev/null 2>&1; then
  echo ">> creating k3d cluster $CLUSTER"
  k3d cluster create "$CLUSTER" \
    --servers 1 --agents 0 \
    -p "8081:30081@server:0" \
    -p "8082:30082@server:0" \
    --k3s-arg "--disable=traefik@server:0" \
    --wait
else
  echo ">> k3d cluster $CLUSTER already exists"
fi

echo ">> building images"
docker build -f deployments/docker/auth.Dockerfile -t "todo-platform/auth:${TAG}" .
docker build -f deployments/docker/todo.Dockerfile -t "todo-platform/todo:${TAG}" .

echo ">> importing images into the cluster"
# Only the locally built images are imported. valkey/valkey is public and the
# node pulls it itself: importing a pulled multi-platform image fails on Docker's
# containerd image store ("content digest ... not found", only the host platform
# is stored locally) and aborts the whole import.
k3d image import -c "$CLUSTER" "todo-platform/auth:${TAG}" "todo-platform/todo:${TAG}"
# k3d reports success even when the import into the node fails, so check.
for img in auth todo; do
  if ! docker exec "k3d-${CLUSTER}-server-0" crictl inspecti "docker.io/todo-platform/${img}:${TAG}" >/dev/null 2>&1; then
    echo "image todo-platform/${img}:${TAG} is not in the cluster after import" >&2
    exit 1
  fi
done

# Remember whether this is an update, so a rebuilt image with the same tag is rolled out.
existing=false
if k -n "$NAMESPACE" get deployment auth >/dev/null 2>&1; then existing=true; fi

k apply -f deployments/kubernetes/namespace.yaml
if ! k -n "$NAMESPACE" get secret "$SECRET" >/dev/null 2>&1; then
  echo ">> creating Secret $SECRET with a random JWT_SECRET"
  jwt_secret="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
  k -n "$NAMESPACE" create secret generic "$SECRET" --from-literal=JWT_SECRET="$jwt_secret"
else
  echo ">> keeping existing Secret $SECRET (issued tokens stay valid)"
fi

echo ">> applying manifests"
k apply -k deployments/kubernetes

if [ "$existing" = true ]; then
  k -n "$NAMESPACE" rollout restart deployment/auth deployment/todo
fi

echo ">> waiting for rollout"
for d in valkey auth todo; do
  k -n "$NAMESPACE" rollout status "deployment/$d" --timeout=180s
done

k -n "$NAMESPACE" get pods,svc,pvc
cat <<MSG

Deployed to k3d cluster "$CLUSTER" (kubectl context $CTX, namespace $NAMESPACE):
  auth:    http://localhost:8081   (healthz: http://localhost:8081/healthz)
  todo:    http://localhost:8082   (Swagger UI: http://localhost:8082/docs)
Tear down with: bash scripts/teardown.sh
MSG
