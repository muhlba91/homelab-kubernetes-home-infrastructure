#!/bin/sh
# waits until the k3s API server is ready and prints the admin kubeconfig
# pulumi runs it on the node over SSH; to debug: ssh core@<node IPv4> sh -s < assets/flatcar/kubeconfig.sh

set -eu

until sudo /opt/bin/k3s kubectl get --raw=/readyz >/dev/null 2>&1; do
  echo "waiting for the k3s API server..." >&2
  sleep 10
done

sudo cat /etc/rancher/k3s/k3s.yaml
