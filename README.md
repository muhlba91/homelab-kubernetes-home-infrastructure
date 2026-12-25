# Homelab: Kubernetes Home Cluster - Infrastructure

[![Build status](https://img.shields.io/github/actions/workflow/status/muhlba91/homelab-kubernetes-home-infrastructure/pipeline.yml?style=for-the-badge)](https://github.com/muhlba91/homelab-kubernetes-home-infrastructure/actions/workflows/pipeline.yml)
[![License](https://img.shields.io/github/license/muhlba91/homelab-kubernetes-home-infrastructure?style=for-the-badge)](LICENSE.md)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/muhlba91/homelab-kubernetes-home-infrastructure/badge?style=for-the-badge)](https://scorecard.dev/viewer/?uri=github.com/muhlba91/homelab-kubernetes-home-infrastructure)

This repository contains the infrastructure as code (IaC) for the `home-cluster` using [Pulumi](https://www.pulumi.com).

---

## Requirements

- [mise](https://mise.jdx.dev)

## Creating the Infrastructure

To create the infrastructure and deploy the cluster, a [Pulumi Stack](https://www.pulumi.com/docs/concepts/stack/) with the correct configuration needs to exist.

### Installing the Node

The node runs [Flatcar Container Linux](https://www.flatcar.org) with [k3s](https://k3s.io). Pulumi renders the Butane template `assets/flatcar/butane.yml.j2` to Ignition and writes it to `outputs/<stack>/ignition.json`, which is also uploaded to the assets bucket like the other output files. On a new site, run `pulumi up` (see [Deploying the Stack](#deploying-the-stack)): the Ignition is written first, then Pulumi waits up to 60 minutes for k3s on the node. Install the node from that Ignition (`outputs/<stack>/ignition.json` or the assets bucket) meanwhile:

- bare metal: boot the Flatcar live ISO and install to `flatcar.machine.storage.disk` from `flatcar.channel`:

  ```bash
  # install Flatcar with the rendered Ignition
  flatcar-install -d <disk> -C <channel> -i ignition.json
  ```

- virtual machine: pass the Ignition via `fw_cfg`

Before reinstalling a node, wipe the install disk (never the Ceph disks) from the live system: `flatcar-install` leaves the rest of the disk, including the old `DATA` filesystem, and Ignition would reuse it.

```bash
# wipe the install disk before flatcar-install
blkdiscard -f <disk>

# if discard is not supported
blkdiscard -z -f <disk>
```

On first boot, Ignition partitions the disk into `ROOT` and `DATA`. `DATA` is mounted at `/var` and holds the k3s data (etcd, images), the kubelet and the Rook mon store.

Every node trims its filesystems weekly (`fstrim.timer`); on a node installed without it, run `sudo systemctl enable --now fstrim.timer`.

Extra SSH public keys for the `core` user can be added to `assets/ssh/`, one key per `*.pub` file.

The node of the stack `hochschule-burgenland` (`hochschule-burgenland-cluster-001`) is a libvirt VM on the bare-metal NixOS router and hypervisor host of the site `hetzner-fra-router-001`. `libvirt/hochschule-burgenland-cluster-001.yml` still describes the previous Talos VM; passing the Ignition needs `fw_cfg` support in the router tool.

The console is a VNC display on `127.0.0.1` of the host only. Query its display number and tunnel the port over SSH to the host:

```bash
# print the VNC display of the VM
./router virsh hetzner-fra-router-001 vncdisplay hochschule-burgenland-cluster-001
```

```bash
# forward the VNC port (5900 plus the display number) to the workstation, then connect a VNC client to localhost:5900
ssh -N -L 5900:127.0.0.1:<5900 + display number> deploy@<management address of hetzner-fra-router-001>
```

### Deploying the Stack

The stack can be deployed via:

```bash
pulumi up
```

The program waits for k3s on the node over SSH (as `core`, with a key generated per stack), writes `outputs/<stack>/admin.conf` and installs Cilium. The kubeconfig is fetched again when the Ignition changes and in every new month, because its client certificate is valid for 365 days and k3s renews it on the node only, when k3s starts (upgrades, reboots). The fetch waits for the node, up to 60 minutes. The stack outputs `ssh` (user, key pair and the node's host key, also generated per stack) and `k3s` (version and token) hold the secrets; they are not stored in Vault:

```bash
# the private key of core, and the host key to add to known_hosts
pulumi stack output ssh --show-secrets --json | jq -r .privateKey
pulumi stack output ssh --show-secrets --json | jq -r .hostPublicKey
```

Flux is not installed by Pulumi: the CI pipeline runs `flux bootstrap github` for `cluster-bootstrap/<stack>/` after `pulumi up`.

The k3s version is pinned once for all sites in `cluster-bootstrap/common/upgrades/versions.env` (`K3S_VERSION`). Pulumi uses it on day 0 (binary download with checksum) and the system-upgrade-controller plan applies it afterwards via Flux substitution (Kustomization `upgrades`, depends on `infrastructure`). Renovate bumps the pin; minor and major updates are not merged automatically. Flatcar is not pinned: it installs the current release of `flatcar.channel` (default: stable) and updates itself within that channel (`update_engine`). locksmithd reboots into a downloaded update inside `flatcar.rebootWindow` (default: daily at 00:00 for 1h, node time UTC); `k3s-drain` drains the node first, as on every shutdown. A change of `flatcar.channel` is applied with a reset (see below); a switch to a more stable channel takes effect once that channel's version is newer than the installed one, since `update_engine` does not downgrade.

### Changing the Node Configuration

Configuration changes are applied by running Ignition again on a reset node. A reset deletes everything on the `ROOT` partition except the kept paths; the `DATA` partition (`/var`) is not touched and Ignition reuses it. Use an Ignition rendered from the current state of the repository: it installs the pinned k3s version. Removing the node's `plan.upgrade.cattle.io/*` labels before the reset makes the system-upgrade-controller apply its plans again afterwards, which corrects an older k3s version.

```bash
# render the Ignition (this also deploys the stack), then copy outputs/<stack>/ignition.json to the node
pulumi up

# on the node: replace the Ignition, clear the upgrade label of the only plan, reset and reboot
sudo install -m 0600 ignition.json /oem/config.ign
rm -f ignition.json
sudo /opt/bin/k3s kubectl label node "$(hostname)" plan.upgrade.cattle.io/k3s-server-
sudo flatcar-reset --keep-machine-id --keep-paths /etc/rancher/node
sudo systemctl reboot
```

With `flatcar.autoReset` enabled, `pulumi up` does this itself: it stores every changed Ignition on the node and, if the configuration differs from `/etc/flatcar/config-hash`, resets the node, clears the upgrade labels and reboots it. That hash leaves out the k3s release, so a new k3s version never resets the node; the system-upgrade-controller applies it. Any other change to the rendered Ignition resets it, including an update of the Butane library or a new key in `assets/ssh/`. A reset wipes `ROOT` and reboots the node, and `k3s-kubeconfig` waits until k3s is back; a node installed without that file is reset on the first `pulumi up` with the flag.

### Local Persistent Volumes

With `flatcar.machine.storage.localPersistentVolume.enabled`, `local-pv-volume-group.service` provides the LVM volume group `local-pv` (for [OpenEBS LVM LocalPV](https://github.com/openebs/lvm-localpv)) on a loop device over `/var/lib/local-pv/volume-group.img`. The file and the volume group are created only if the file does not exist. The file takes its size from `DATA`, which k3s and etcd share; a reset keeps it, wiping the install disk destroys it with all local volumes. k3s starts even if the unit fails. On shutdown, `k3s-drain` waits for the volumes to be unmounted before the unit deactivates the group; otherwise the unit cannot be stopped while volumes are in use.

A failed step, including activating a volume, does not necessarily fail the unit: check `journalctl -u local-pv-volume-group` after a boot, and the output of the script after running it by hand.

With `flatcar.autoReset`, `pulumi up` applies every change below by resetting and rebooting the node. Without it, a running node is changed by hand:

- enable: set `enabled` and `size`, run `pulumi up`, then copy the script, the unit and the new `/opt/bin/k3s-drain` from the rendered Ignition to the node, run `systemctl daemon-reload`, enable and start the unit, and restart `k3s-drain.service`.
- grow or switch `discard`: see below.

To grow the volume group, raise `size` and run `pulumi up`. Without `flatcar.autoReset`, a running node keeps its old script, so set `size_gib` in it and run it again; volumes stay in use. Shrinking is not supported.

```bash
# on the node: apply the new size in GiB
size=200
sudo sed -i "s/^size_gib=.*/size_gib=${size}/" /opt/bin/local-pv-volume-group
sudo /opt/bin/local-pv-volume-group start
```

Unless `discard` is set, discards are turned off on the loop device, so the file keeps its space and `fstrim` in a volume has no effect. To switch it, set `discard` and run `pulumi up`. A running node cannot turn discards back on for its loop device, so a change applies from the next boot:

```bash
# on the node: set the new value (true or false), then reboot
discard=true
sudo sed -i "s/^discard=.*/discard=${discard}/" /opt/bin/local-pv-volume-group
sudo systemctl reboot
```

### Recreating the Node

If the node is reinstalled with new disks for the same stack, install it again from the Ignition. `k3s-kubeconfig` and `helm-cilium` are create-only Pulumi commands, so they need to be replaced (`k3s-kubeconfig` also re-runs when the Ignition changes or a new month starts). `helm-cilium` re-runs neither when the Cilium values nor when the kubeconfig changes; the latter is on purpose, because a rotated client certificate must not install Cilium again.

If the new cluster has a new CA, first remove the objects of the old cluster from the state, because Pulumi would delete them through the old credentials and fail: the `flux-system` namespace and the `gcp-credentials` secret in it, and the Kubernetes provider `home-cluster`.

```bash
# list the resource URNs
pulumi stack --show-urns

# remove the objects of the old cluster from the state
pulumi state delete <URN of the gcp-credentials secret> --yes
pulumi state delete <URN of the flux-system namespace> --yes
pulumi state delete <URN of the home-cluster provider> --yes

# replace the create-only commands
pulumi up --replace <URN of k3s-kubeconfig> --replace <URN of helm-cilium>

# sync the state, then apply the rest
pulumi refresh
pulumi up
```

## Destroying the Infrastructure

The Pulumi resources can be destroyed via:

```bash
pulumi destroy
```

The node is not managed by Pulumi and stays in place.

## Environment Variables

The program needs Google Cloud credentials (secrets encryption: Cloud KMS; Google Cloud resources), the Scaleway variables (`SCW_*`), a Vault token (`VAULT_ADDR`, `VAULT_TOKEN`) and a Pulumi token. They come from Vault through [fnox](https://fnox.jdx.dev) (`fnox.toml`, installed by mise), in CI and locally:

- **CI** (`FNOX_PROFILE=ci`): `hashicorp/vault-action` only logs in (GitHub OIDC, `exportToken`; Pulumi's Vault provider uses that token); fnox reads the values listed in `fnox.toml`, plus the runner's Tailscale login and Flux's GitHub token (`GH_PAT_TOKEN`). Pulumi logs in through OIDC (`pulumi/auth-actions`).
- **Locally** (`FNOX_PROFILE=dev`, set on the Mac by the dotfiles and on the dev VMs by NixOS): the Pulumi token, Google Cloud credentials impersonating the CI service account (built from the machine's own key, `GCP_SOURCE_CREDENTIALS` in the global fnox config), and a short-lived `VAULT_TOKEN` with this repository's CI policy, minted with the machine's Vault token through the token role `dev-infrastructure-repo-tokens` (the `vault` lease; reused for up to an hour).

```bash
fnox exec -- pulumi preview --stack vie
```

`fnox.local.toml` (git-ignored) can override values for experiments.

---

## Stacks

The following stacks are available:

- `vie`: identifies the cluster in Vienna
- `hochschule-burgenland`: identifies the Kubernetes cluster on a bare-metal router in Hetzner (Frankfurt)

---

## Configuration

The following section describes the configuration which must be set in the Pulumi Stack.

***Attention:*** do use [Secrets Encryption](https://www.pulumi.com/docs/concepts/secrets/#:~:text=Pulumi%20never%20sends%20authentication%20secrets,“secrets”%20for%20extra%20protection.) provided by Pulumi for secret values!

### Gates

```yaml
gates:
  homeAssistant: enables the Home Assistant integration
  externalDns: enables the External DNS integration
  certManager: enables the Cert Manager integration
  flux: enables the Flux integration
  nvidia: enables the Flatcar NVIDIA driver sysext
  cluster: enables the cluster creation integration
```

### Bucket Identifiers

```yaml
bucketId: the bucket identifier to upload assets to
backupBucketId: the bucket identifier to configure backups to
```

### Secret Stores

```yaml
secretStores:
  vault: enables storing secrets to Vault
  vaultMount: the Vault KV mount path (required when vault is true)
```

### S3 Buckets

```yaml
buckets:
  scaleway: # map of bucket names to their configuration
    <name>:
      vaultPath: the Vault path to store the credentials at (optional)
      defaultName: the default name to create the bucket with (optional)
      defaultBucket: creates a new bucket with the same name (optional)
      mainBucket: uses the main bucket (optional)
      backupBucket: uses the backup bucket (optional)
      cors: # CORS configuration for a created default bucket (optional)
        maxAgeSeconds: maximum age of the preflight request in seconds (optional)
        method: list of allowed HTTP methods (optional)
        origin: list of allowed origins (optional)
        responseHeader: list of allowed response headers (optional)
```

### Passwords

```yaml
passwords:
  data: # map of Vault paths to the password entries stored at that path
    <vaultPath>:
      <vaultKey>: # map of keys to store within the secret at vaultPath
        length: the length of the password (optional, default: 16)
        special: whether to include special characters (optional, default: true)
        prefix: literal prefix prepended to a generated password (optional)
        password: literal password value instead of generating one; cannot be combined with length, special or prefix (optional)
```

Multiple `<vaultKey>` entries under the same `<vaultPath>` are merged into a single Vault secret object, e.g. setting `example-path.token.length: 16` and `example-path.credential.length: 32` writes one Vault secret at `example-path` containing both a `token` and a `credential` key.

### Google Cloud

Flux deployed applications can reference secrets encrypted with [sops](https://github.com/mozilla/sops). Access to the encryption key in [Google KMS](https://cloud.google.com/security-key-management) is configured below.

```yaml
google:
  project: the GCP project to create resources in
  dnsProject: the GCP project holding Cloud DNS zones
  serviceAccounts: list of extra GCP service account names to create (optional)
  encryptionKey: # references the sops encryption key
    cryptoKeyId: the CryptoKey identifier
    keyringId: the KeyRing identifier
    location: the location of the key
```

### Scaleway

```yaml
scaleway:
  organizationId: the Scaleway organization ID
  project: the Scaleway project ID
```

### Cilium

```yaml
cilium:
  podSubnets:
    v4: the IPv4 pod subnet
    v6: the IPv6 pod subnet
```

### Network

```yaml
network:
  domain: the internal DNS domain
  ipv4:
    cidrMask: the CIDR mask of the internal network
    enabled: enables IPv4 networking
    gateway: the IPv4 gateway
  ipv6:
    cidrMask: the CIDR mask of the internal network, also the prefix length of the node IPv6
    enabled: enables IPv6 networking
  nameservers: a list of all nameservers to set (IPv4, IPv6)
```

### Flatcar

The node runs Flatcar Container Linux with k3s; [Cilium](https://cilium.io) is installed as the CNI.

```yaml
flatcar:
  channel: the Flatcar release channel to install from and update in, one of lts, stable, beta, alpha (optional, default: stable)
  autoReset: resets the node with a changed configuration on pulumi up (optional, default: false)
  rebootWindow: # when locksmithd may reboot into a downloaded update, in UTC (optional)
    start: daily or weekly start (optional, default: 00:00) (e.g. "Sun 00:00")
    length: window length as a Go duration (optional, default: 1h)
  cluster:
    network:
      podSubnets:
        v4: the IPv4 pod subnet
        v6: the IPv6 pod subnet
      serviceSubnets:
        v4: the IPv4 service subnet
        v6: the IPv6 service subnet
    terminatedPodGCThreshold: the number of finished pods kept before the oldest are deleted (optional, default: 100)
  machine:
    hostname: the hostname to set
    network:
      ipv4: the static IPv4 address to set; the API server, etcd and SSH use it
      ipv6: the static IPv6 address to set, only the second k3s node IP of the dual-stack cluster
      mac: the MAC address of the network interface
    storage:
      disk: the install disk as a stable /dev/disk/by-id path, also passed to flatcar-install; Ignition partitions it again on every reset
      rootSizeGiB: the size of the ROOT partition in GiB; DATA takes the rest of the disk (optional, default: 64)
      localPersistentVolume: # volume group for Kubernetes local persistent volumes (optional)
        enabled: creates and activates the volume group (optional, default: false)
        size: the size of the backing file in GiB (required when enabled)
        discard: lets the volumes free blocks of the file, which gives up its reserved space (optional, default: false)
```

### Cluster Integration

```yaml
clusterIntegration:
  kubeconfig: the kubeconfig to use for the cluster integration
```

---

## Continuous Integration and Automations

- [GitHub Actions](https://docs.github.com/en/actions) lints, verifies, previews and deploys the Pulumi stacks, and runs Flux bootstrap on pushes to `main`.
- [Renovate Bot](https://github.com/renovatebot/renovate) updates Go modules, GitHub Actions, pre-commit hooks, mise tools, the pinned k3s version and the system-upgrade-controller manifests.

## Development

Tool versions (Go, golangci-lint, Pulumi, helm, flux, fnox, vault, jq, actionlint, shellcheck, rumdl) are managed with mise: run `mise trust` and `mise install` once, then use the usual commands (`make ...`, `go test ./...`).
