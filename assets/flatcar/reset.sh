#!/bin/sh
# stores the Ignition from stdin as the node configuration and resets the node if CONFIG_HASH differs
# pulumi runs it on the node over SSH when the Ignition changes; a reset keeps /var and the node identity

set -eu

tmp=$(mktemp)
cat >"${tmp}"
sudo install -m 0600 "${tmp}" /oem/config.ign
rm -f "${tmp}"

if [ "$(cat /etc/flatcar/config-hash 2>/dev/null)" = "${CONFIG_HASH}" ]; then
  echo "node configuration unchanged, no reset" >&2
  exit 0
fi

sudo flatcar-reset --keep-machine-id --keep-paths /etc/rancher/node
sudo systemd-run --on-active=5 systemctl reboot
# no new SSH connection until the node is back, so the next command waits for the reset node
sudo systemctl stop sshd.socket
echo "node reset, rebooting" >&2
