#!/usr/bin/env bash
# Follow the README as a new user would, on a cluster that already runs the
# provider: apply the example provider config and the example Check, then read
# the ping URL and delete the check again.
#
# The examples are applied as they are. Only the placeholder key and the address
# are replaced, so that the provider talks to the tests' fake Healthchecks, which
# runs in the same cluster. No account is needed and nothing leaves the cluster.
#
# Usage: make first-use, after make local-deploy.

set -euo pipefail

: "${KIND:=kind}" "${KUBECTL:=kubectl}" "${KIND_CLUSTER_NAME:=local-dev}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMAGE=fake-api:first-use
API_KEY=fake-read-write-key-placeholder00
BASE_URL=http://fake-api.default.svc:8000

# Never touch another cluster than the disposable one.
kubectl() { command "${KUBECTL}" --context "kind-${KIND_CLUSTER_NAME}" "$@"; }

work="$(mktemp -d)"
show_state() {
	status=$?
	rm -rf "${work}"
	if ((status != 0)); then
		kubectl get checks.healthchecks.m.crossplane.io -A -o yaml || true
		kubectl -n crossplane-system logs -l pkg.crossplane.io/provider=provider-healthchecks --tail=50 || true
	fi
}
trap show_state EXIT

echo "==> Starting the fake Healthchecks"
(cd "${ROOT}" && CGO_ENABLED=0 GOOS=linux go build -o "${work}/fake-api" ./hack/fake-api)
printf 'FROM scratch\nCOPY fake-api /fake-api\nUSER 65532\nENTRYPOINT ["/fake-api"]\n' >"${work}/Dockerfile"
docker build --quiet --tag "${IMAGE}" "${work}"
"${KIND}" load docker-image "${IMAGE}" --name "${KIND_CLUSTER_NAME}"
# A fake of an earlier run could be an older build.
kubectl -n default delete deployment,service fake-api --ignore-not-found
kubectl -n default create deployment fake-api --image="${IMAGE}" --port=8000
kubectl -n default expose deployment fake-api --port=8000
kubectl -n default rollout status deployment/fake-api --timeout=2m

echo "==> Configuring the provider with the examples"
sed -e "s|REPLACE_WITH_READ_WRITE_API_KEY|${API_KEY}|" -e "s|https://healthchecks.io|${BASE_URL}|" \
	"${ROOT}/examples/providerconfig/secret.yaml" >"${work}/secret.yaml"
grep -q "\"${API_KEY}\"" "${work}/secret.yaml"
grep -q "\"${BASE_URL}\"" "${work}/secret.yaml"
kubectl apply -f "${work}/secret.yaml"
kubectl apply -f "${ROOT}/examples/providerconfig/clusterproviderconfig.yaml"

echo "==> Creating the example Check"
kubectl apply -f "${ROOT}/examples/check.yaml"
kubectl wait -f "${ROOT}/examples/check.yaml" --for=condition=Ready --timeout=2m
kubectl wait -f "${ROOT}/examples/check.yaml" --for=condition=Synced --timeout=1m

ping_url="$(kubectl -n default get secret prod-heartbeat-ping -o jsonpath='{.data.pingURL}' | base64 --decode)"
[[ "${ping_url}" == https://hc-ping.com/* ]] || {
	echo "ERROR: the Secret prod-heartbeat-ping holds no ping URL" >&2
	exit 1
}

echo "==> Deleting it"
kubectl delete -f "${ROOT}/examples/check.yaml" --timeout=1m

echo "The examples work: the provider created the check, wrote its ping URL to the Secret and deleted it."
