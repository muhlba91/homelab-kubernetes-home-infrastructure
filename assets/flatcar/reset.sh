#!/bin/sh
# stores the Ignition from stdin as the node configuration and resets the node if CONFIG_HASH differs
# pulumi runs it on the node over SSH when the Ignition changes; a reset keeps /var and the node identity

set -eu

tmp=$(mktemp)
trap 'rm -f "${tmp}"' EXIT
cat >"${tmp}"
sudo install -m 0600 "${tmp}" /oem/config.ign

if [ "$(cat /etc/flatcar/config-hash 2>/dev/null)" = "${CONFIG_HASH}" ]; then
  echo "node configuration unchanged, no reset" >&2
  exit 0
fi

sudo flatcar-reset --keep-machine-id --keep-paths /etc/rancher/node

# the reset installs the k3s release of the Ignition; without the done-labels the system-upgrade-controller
# applies its plans again, so the node ends up on the pinned release
# with the API unreachable no label is removed and the reset proceeds
node=$(hostname)
k3s_kubectl() { sudo /opt/bin/k3s kubectl --request-timeout=10s "$@"; }
# shellcheck disable=SC2016 # a go-template, not a shell expansion
labels=$(k3s_kubectl get node "${node}" -o go-template='{{range $k, $v := .metadata.labels}}{{$k}}{{"\n"}}{{end}}' |
  grep '^plan.upgrade.cattle.io/' || true)
for label in ${labels}; do
  k3s_kubectl label node "${node}" "${label}-" >/dev/null || echo "warning: could not remove ${label}" >&2
done

sudo systemd-run --on-active=5 systemctl reboot
# no new SSH connection until the node is back, so the next command waits for the reset node
sudo systemctl stop sshd.socket
echo "node reset, rebooting" >&2
