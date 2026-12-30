#!/usr/bin/env bash
# Spin up a local Kubernetes cluster (k3d or kind) with OOPS installed via Helm
# and pre-configured with a `local` environment + local OCI registry.
#
# Usage:
#   ./scripts/try-local.sh [up]    Create/reuse the local demo cluster and install OOPS
#   ./scripts/try-local.sh down    Delete the local demo cluster and registry
#   ./scripts/try-local.sh --help  Show options
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
CHART_PATH="${OOPS_CHART_PATH:-${REPO_ROOT}/charts/oops}"

ACTION="up"
PROVIDER="${OOPS_PROVIDER:-auto}"
CLUSTER_NAME="${OOPS_CLUSTER_NAME:-oops-demo}"
NAMESPACE="${OOPS_NAMESPACE:-oops}"
WORK_NAMESPACE="${OOPS_WORK_NAMESPACE:-oops-work}"
ENV_NAME="${OOPS_ENV_NAME:-local}"
OOPS_PORT="${OOPS_PORT:-8080}"
NODE_PORT="${OOPS_NODE_PORT:-30080}"
ADMIN_PASSWORD="${OOPS_ADMIN_PASSWORD:-admin123}"
IMAGE_TAG="${OOPS_IMAGE_TAG:-}"
REGISTRY_NAME="${CLUSTER_NAME}-registry"

usage() {
  cat <<EOF
Usage: $(basename "$0") [up|down] [options]

Commands:
  up                Create a local k3d/kind cluster, install OOPS via Helm,
                    and register the cluster as the '${ENV_NAME}' environment. (default)
  down              Delete the local demo cluster and its local image registry.

Options:
  --provider <auto|k3d|kind>  Cluster provider (default: ${PROVIDER})
  --name <cluster>            Cluster name (default: ${CLUSTER_NAME})
  --port <port>               Host HTTP port for OOPS UI/API/MCP (default: ${OOPS_PORT})
  --image-tag <tag>           Override OOPS backend/frontend image tag (default: chart appVersion)
  -h, --help                  Show this help

Environment variables:
  OOPS_PROVIDER, OOPS_CLUSTER_NAME, OOPS_NAMESPACE, OOPS_WORK_NAMESPACE,
  OOPS_ENV_NAME, OOPS_PORT, OOPS_ADMIN_PASSWORD, OOPS_IMAGE_TAG
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    up|down)
      ACTION="$1"
      shift
      ;;
    --provider)
      PROVIDER="${2:?--provider requires a value}"
      shift 2
      ;;
    --name)
      CLUSTER_NAME="${2:?--name requires a value}"
      REGISTRY_NAME="${CLUSTER_NAME}-registry"
      shift 2
      ;;
    --port)
      OOPS_PORT="${2:?--port requires a value}"
      shift 2
      ;;
    --image-tag)
      IMAGE_TAG="${2:?--image-tag requires a value}"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

log() {
  printf '\033[1;34m==>\033[0m %s\n' "$*"
}

die() {
  printf '\033[1;31mError:\033[0m %s\n' "$*" >&2
  exit 1
}

require_cmd() {
  local cmd="$1" hint="${2:-}"
  if ! command -v "$cmd" >/dev/null 2>&1; then
    if [ -n "$hint" ]; then
      die "'${cmd}' is required. ${hint}"
    else
      die "'${cmd}' is required."
    fi
  fi
}

detect_provider() {
  case "$PROVIDER" in
    k3d)
      require_cmd k3d "Install from https://k3d.io/"
      echo "k3d"
      ;;
    kind)
      require_cmd kind "Install from https://kind.sigs.k8s.io/"
      echo "kind"
      ;;
    auto)
      if command -v k3d >/dev/null 2>&1; then
        echo "k3d"
      elif command -v kind >/dev/null 2>&1; then
        echo "kind"
      else
        die "Either 'k3d' (https://k3d.io/) or 'kind' (https://kind.sigs.k8s.io/) is required."
      fi
      ;;
    *)
      die "Unsupported provider '${PROVIDER}'. Use auto, k3d, or kind."
      ;;
  esac
}

wait_for() {
  local desc="$1" attempts="$2" interval="$3"
  shift 3
  printf 'Waiting for %s' "$desc"
  for _ in $(seq 1 "$attempts"); do
    if "$@" >/dev/null 2>&1; then
      echo " ok"
      return 0
    fi
    printf '.'
    sleep "$interval"
  done
  echo " timed out"
  return 1
}

cleanup_down() {
  local resolved_provider
  if [ "$PROVIDER" = "auto" ]; then
    if command -v k3d >/dev/null 2>&1 && k3d cluster list --no-headers 2>/dev/null | awk '{print $1}' | grep -qx "$CLUSTER_NAME"; then
      resolved_provider="k3d"
    elif command -v kind >/dev/null 2>&1 && kind get clusters 2>/dev/null | grep -qx "$CLUSTER_NAME"; then
      resolved_provider="kind"
    else
      resolved_provider="$(detect_provider)"
    fi
  else
    resolved_provider="$(detect_provider)"
  fi

  if [ "$resolved_provider" = "k3d" ]; then
    if k3d cluster list --no-headers 2>/dev/null | awk '{print $1}' | grep -qx "$CLUSTER_NAME"; then
      log "Deleting k3d cluster '${CLUSTER_NAME}'"
      k3d cluster delete "$CLUSTER_NAME"
    else
      log "k3d cluster '${CLUSTER_NAME}' does not exist"
    fi
    if docker inspect "k3d-${REGISTRY_NAME}" >/dev/null 2>&1; then
      log "Removing k3d registry container 'k3d-${REGISTRY_NAME}'"
      docker rm -f "k3d-${REGISTRY_NAME}" >/dev/null
    fi
  else
    if kind get clusters 2>/dev/null | grep -qx "$CLUSTER_NAME"; then
      log "Deleting kind cluster '${CLUSTER_NAME}'"
      kind delete cluster --name "$CLUSTER_NAME"
    else
      log "kind cluster '${CLUSTER_NAME}' does not exist"
    fi
    if docker inspect "$REGISTRY_NAME" >/dev/null 2>&1; then
      log "Removing local registry container '${REGISTRY_NAME}'"
      docker rm -f "$REGISTRY_NAME" >/dev/null
    fi
  fi

  log "Cleanup complete."
}

if [ "$ACTION" = "down" ]; then
  require_cmd docker "Start Docker Desktop or install Docker Engine."
  cleanup_down
  exit 0
fi

# --- Pre-flight checks ---
require_cmd docker "Start Docker Desktop or install Docker Engine."
require_cmd kubectl "Install from https://kubernetes.io/docs/tasks/tools/"
require_cmd helm "Install from https://helm.sh/docs/intro/install/"
require_cmd curl
require_cmd python3

docker info >/dev/null 2>&1 || die "Docker daemon is not reachable. Please start Docker first."

RESOLVED_PROVIDER="$(detect_provider)"
PREV_CONTEXT="$(kubectl config current-context 2>/dev/null || true)"

restore_context() {
  if [ -n "$PREV_CONTEXT" ]; then
    kubectl config use-context "$PREV_CONTEXT" >/dev/null 2>&1 || true
  fi
}
trap restore_context EXIT

if [ "$RESOLVED_PROVIDER" = "k3d" ]; then
  KUBE_CONTEXT="k3d-${CLUSTER_NAME}"
  REGISTRY_HOST="k3d-${REGISTRY_NAME}:5000"

  if k3d cluster list --no-headers 2>/dev/null | awk '{print $1}' | grep -qx "$CLUSTER_NAME"; then
    log "Reusing existing k3d cluster '${CLUSTER_NAME}'"
  else
    log "Creating k3d cluster '${CLUSTER_NAME}' (UI port ${OOPS_PORT}, bundled Traefik + local registry)"
    k3d cluster create "$CLUSTER_NAME" \
      --kubeconfig-switch-context=false \
      -p "${OOPS_PORT}:${NODE_PORT}@server:0" \
      --registry-create "k3d-${REGISTRY_NAME}:5000"
  fi
else
  KUBE_CONTEXT="kind-${CLUSTER_NAME}"
  REGISTRY_HOST="${REGISTRY_NAME}:5000"

  if ! docker inspect "$REGISTRY_NAME" >/dev/null 2>&1; then
    log "Starting local OCI registry '${REGISTRY_NAME}'"
    docker run -d --restart=always --name "$REGISTRY_NAME" registry:2 >/dev/null
  elif [ "$(docker inspect -f '{{.State.Running}}' "$REGISTRY_NAME")" != "true" ]; then
    log "Starting stopped local OCI registry '${REGISTRY_NAME}'"
    docker start "$REGISTRY_NAME" >/dev/null
  fi

  if kind get clusters 2>/dev/null | grep -qx "$CLUSTER_NAME"; then
    log "Reusing existing kind cluster '${CLUSTER_NAME}'"
  else
    log "Creating kind cluster '${CLUSTER_NAME}' (UI port ${OOPS_PORT})"
    KIND_CFG="$(mktemp)"
    cat > "$KIND_CFG" <<EOF
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
containerdConfigPatches:
- |-
  [plugins."io.containerd.grpc.v1.cri".registry]
    config_path = "/etc/containerd/certs.d"
nodes:
- role: control-plane
  extraPortMappings:
  - containerPort: ${NODE_PORT}
    hostPort: ${OOPS_PORT}
    protocol: TCP
EOF
    kind create cluster --name "$CLUSTER_NAME" --config "$KIND_CFG"
    rm -f "$KIND_CFG"
  fi

  if [ "$(docker inspect -f='{{json .NetworkSettings.Networks.kind}}' "$REGISTRY_NAME" 2>/dev/null || echo null)" = "null" ]; then
    log "Connecting '${REGISTRY_NAME}' to the 'kind' Docker network"
    docker network connect kind "$REGISTRY_NAME"
  fi

  log "Configuring containerd HTTP registry mirror for '${REGISTRY_HOST}' on kind nodes"
  for node in $(kind get nodes --name "$CLUSTER_NAME"); do
    docker exec "$node" sh -c "
      mkdir -p '/etc/containerd/certs.d/${REGISTRY_HOST}'
      cat > '/etc/containerd/certs.d/${REGISTRY_HOST}/hosts.toml' <<'TOML'
[host.\"http://${REGISTRY_HOST}\"]
  capabilities = [\"pull\", \"resolve\", \"push\"]
  skip_verify = true
TOML
    "
  done
fi

wait_for "Kubernetes API (${KUBE_CONTEXT})" 60 2 kubectl --context "$KUBE_CONTEXT" get --raw /readyz \
  || die "Kubernetes API did not become ready."

# --- Install OOPS via Helm ---
log "Installing OOPS into namespace '${NAMESPACE}' via Helm"
HELM_ARGS=(
  --kube-context "$KUBE_CONTEXT"
  --namespace "$NAMESPACE"
  --create-namespace
  --set "proxy.service.type=NodePort"
  --set "proxy.service.nodePort=${NODE_PORT}"
  --set "config.admin.password=${ADMIN_PASSWORD}"
  --set "mysql.persistence.enabled=false"
  --wait
  --timeout 5m
)
if [ -n "$IMAGE_TAG" ]; then
  HELM_ARGS+=(
    --set "backend.image.tag=${IMAGE_TAG}"
    --set "frontend.image.tag=${IMAGE_TAG}"
  )
fi

helm upgrade --install oops "$CHART_PATH" "${HELM_ARGS[@]}"

# --- Provision ServiceAccount token for the local environment ---
log "Provisioning work namespace '${WORK_NAMESPACE}' and ServiceAccount for OOPS"
kubectl --context "$KUBE_CONTEXT" create namespace "$WORK_NAMESPACE" --dry-run=client -o yaml \
  | kubectl --context "$KUBE_CONTEXT" apply -f - >/dev/null

kubectl --context "$KUBE_CONTEXT" create serviceaccount oops -n "$WORK_NAMESPACE" --dry-run=client -o yaml \
  | kubectl --context "$KUBE_CONTEXT" apply -f - >/dev/null

kubectl --context "$KUBE_CONTEXT" create clusterrolebinding oops-demo-admin \
  --clusterrole=cluster-admin \
  --serviceaccount="${WORK_NAMESPACE}:oops" \
  --dry-run=client -o yaml \
  | kubectl --context "$KUBE_CONTEXT" apply -f - >/dev/null

kubectl --context "$KUBE_CONTEXT" apply -f - >/dev/null <<EOF
apiVersion: v1
kind: Secret
metadata:
  name: oops-token
  namespace: ${WORK_NAMESPACE}
  annotations:
    kubernetes.io/service-account.name: oops
type: kubernetes.io/service-account-token
EOF

token_ready() {
  [ -n "$(kubectl --context "$KUBE_CONTEXT" get secret oops-token -n "$WORK_NAMESPACE" -o jsonpath='{.data.token}' 2>/dev/null)" ]
}
wait_for "ServiceAccount token" 30 2 token_ready || die "ServiceAccount token was not populated."
SA_TOKEN="$(kubectl --context "$KUBE_CONTEXT" get secret oops-token -n "$WORK_NAMESPACE" -o jsonpath='{.data.token}' | base64 --decode)"

# --- Wait for OOPS HTTP endpoint and register the local environment ---
OOPS_URL="http://localhost:${OOPS_PORT}"
wait_for "OOPS HTTP endpoint (${OOPS_URL}/api/health)" 60 2 curl -fsS "${OOPS_URL}/api/health" \
  || die "OOPS did not become reachable at ${OOPS_URL}/api/health."

log "Registering local Kubernetes cluster as environment '${ENV_NAME}'"
OOPS_URL="$OOPS_URL" \
ADMIN_PASSWORD="$ADMIN_PASSWORD" \
ENV_NAME="$ENV_NAME" \
WORK_NAMESPACE="$WORK_NAMESPACE" \
REGISTRY_HOST="$REGISTRY_HOST" \
SA_TOKEN="$SA_TOKEN" \
python3 - <<'PY'
import json
import os
import sys
import urllib.error
import urllib.request

base = os.environ["OOPS_URL"].rstrip("/")


def req(method, path, body=None, token=None):
    data = None if body is None else json.dumps(body).encode("utf-8")
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    r = urllib.request.Request(f"{base}{path}", data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(r, timeout=20) as resp:
            payload = json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as e:
        raw = e.read().decode("utf-8", errors="replace")
        sys.stderr.write(f"HTTP {e.code} on {method} {path}: {raw}\n")
        sys.exit(1)
    if not payload.get("success", False):
        sys.stderr.write(f"API error on {method} {path}: {payload}\n")
        sys.exit(1)
    return payload.get("data")


login = req("POST", "/api/auth/login", {
    "username": "admin",
    "password": os.environ["ADMIN_PASSWORD"],
})
jwt_token = login["token"]

envs = req("GET", "/api/environments", token=jwt_token) or []
env_name = os.environ["ENV_NAME"]
if any(e.get("name") == env_name for e in envs):
    print(f"Environment '{env_name}' is already registered.")
    sys.exit(0)

created = req("POST", "/api/environments", {
    "name": env_name,
    "kubernetesApiServer": {
        "url": "https://kubernetes.default.svc",
        "token": os.environ["SA_TOKEN"],
    },
    "workNamespace": os.environ["WORK_NAMESPACE"],
    "imageRepository": {
        "url": os.environ["REGISTRY_HOST"],
        "username": "oops",
        "password": "oops",
    },
}, token=jwt_token)
print(f"Registered environment '{env_name}' (id={created.get('id')}).")
PY

cat <<EOF

====================================================================
OOPS local demo is ready!

  Web UI:       ${OOPS_URL}
  Username:     admin
  Password:     ${ADMIN_PASSWORD}
  Environment:  ${ENV_NAME} (cluster: ${KUBE_CONTEXT}, registry: ${REGISTRY_HOST})

Connect AI Agents (MCP):
  1. Generate a Personal Access Token in Settings -> Profile
  2. Run:
     claude mcp add --transport http oops ${OOPS_URL}/mcp \\
       --header "Authorization: Bearer \$OOPS_TOKEN"

Tear down when finished:
  ./scripts/try-local.sh down --name ${CLUSTER_NAME}
====================================================================
EOF
