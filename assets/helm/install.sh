#!/bin/sh
# installs a Helm chart once the kubeconfig and values file are written by Pulumi

set -eu

wait_for_file() {
  path="$1"
  tries=0
  # bounded wait (5 min) for Pulumi's async file write to finish
  while [ ! -s "${path}" ]; do
    tries=$((tries + 1))
    if [ "${tries}" -gt 60 ]; then
      echo "timed out waiting for ${path}" >&2
      exit 1
    fi
    sleep 5
  done
}

kubeconfig="./outputs/${ENVIRONMENT}/admin.conf"
wait_for_file "${kubeconfig}"
wait_for_file "${VALUES_FILE}"

helm repo add --force-update "${DEPLOYMENT_ID}" "${HELM_REPO}" >/dev/null
helm repo update "${DEPLOYMENT_ID}" >/dev/null

# a deployed release is left alone: after bootstrap, Flux manages it
if [ -n "$(helm list --kubeconfig="${kubeconfig}" --namespace="${DEPLOYMENT_NAMESPACE}" --deployed --short --filter "^${DEPLOYMENT_ID}\$")" ]; then
  echo "${DEPLOYMENT_ID} already deployed; skipping"
else
  # no --wait: Flux takes over readiness; a failed release from an earlier attempt is upgraded in place
  echo "${DEPLOYMENT_ID} not deployed; installing"
  helm upgrade --install --kubeconfig="${kubeconfig}" --namespace="${DEPLOYMENT_NAMESPACE}" --create-namespace \
    "${DEPLOYMENT_ID}" "${DEPLOYMENT_ID}/${HELM_CHART_NAME}" --values "${VALUES_FILE}"
fi
