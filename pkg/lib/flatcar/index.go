package flatcar

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/muhlba91/pulumi-shared-library/pkg/lib/random"
	"github.com/muhlba91/pulumi-shared-library/pkg/lib/tls"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/cilium"
	clusterModel "github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/cluster"
	cilModel "github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/cilium"
	flatcarModel "github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/flatcar"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/gates"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/network"
)

const (
	// k3sTokenLength is the length of the generated k3s token.
	k3sTokenLength = 48
	// day and week are the periods of a daily and a weekly reboot window.
	day  = 24 * time.Hour
	week = 7 * day
	// minCIDRMask rejects 0 (unset) as a CIDR prefix length.
	minCIDRMask = 1
	// maxIPv4CIDRMask is the largest valid IPv4 CIDR prefix length.
	maxIPv4CIDRMask = 32
	// maxIPv6CIDRMask is the largest valid IPv6 CIDR prefix length.
	maxIPv6CIDRMask = 128
)

// channels are the Flatcar release channels that flatcar-install and update_engine accept.
var channels = []string{"lts", "stable", "beta", "alpha"} //nolint:gochecknoglobals // Go has no constant slices

// rebootWindowStart matches the window starts locksmithd accepts: an optional weekday and a time of day.
var rebootWindowStart = regexp.MustCompile(
	`^((?i:mon|tue|wed|thu|fri|sat|sun) )?([01]?[0-9]|2[0-3]):[0-5][0-9]$`,
)

// CreateCluster renders the node's Ignition config, waits for k3s, fetches the kubeconfig and installs Cilium.
// ctx: Pulumi context.
// gatesConfig: configuration for gates.
// flatcarConfig: configuration for flatcar.
// networkConfig: configuration for network.
// ciliumConfig: configuration for cilium.
func CreateCluster(
	ctx *pulumi.Context,
	gatesConfig *gates.Config,
	flatcarConfig *flatcarModel.Config,
	networkConfig *network.Config,
	ciliumConfig *cilModel.Config,
) (*clusterModel.Data, error) {
	if errConfig := validateConfig(flatcarConfig, networkConfig, ciliumConfig); errConfig != nil {
		log.Error().Err(errConfig).Msg("[flatcar] failed to validate config")
		return nil, errConfig
	}

	k3s, errK3s := readK3sRelease()
	if errK3s != nil {
		return nil, errK3s
	}

	sshKey, errKey := tls.Create(ctx, "flatcar-core", &tls.CreateOptions{Algorithm: tls.AlgorithmED25519})
	if errKey != nil {
		log.Error().Err(errKey).Msg("[flatcar] failed to create ssh key")
		return nil, errKey
	}
	hostKey, errHostKey := tls.Create(ctx, "flatcar-ssh-host", &tls.CreateOptions{Algorithm: tls.AlgorithmED25519})
	if errHostKey != nil {
		log.Error().Err(errHostKey).Msg("[flatcar] failed to create ssh host key")
		return nil, errHostKey
	}
	token, errToken := random.CreatePassword(ctx, "k3s-token", &random.PasswordOptions{Length: k3sTokenLength})
	if errToken != nil {
		log.Error().Err(errToken).Msg("[flatcar] failed to create k3s token")
		return nil, errToken
	}

	ignition, configHash, errIgnition := renderIgnition(
		ctx,
		gatesConfig,
		flatcarConfig,
		networkConfig,
		k3s,
		sshKey.PublicKeyOpenssh,
		hostKey,
		token.Password,
	)
	if errIgnition != nil {
		return nil, errIgnition
	}

	var dependsOn []pulumi.Resource
	if flatcarConfig.AutoReset {
		resetCmd, errReset := resetNode(
			ctx,
			flatcarConfig.Machine.Network.IPv4,
			sshKey.PrivateKeyOpenssh,
			ignition,
			configHash,
		)
		if errReset != nil {
			return nil, errReset
		}
		dependsOn = append(dependsOn, resetCmd)
	}

	provider, kubeconfig, kubeconfigCmd, errKubeconfig := fetchKubeconfig(
		ctx,
		flatcarConfig.Machine.Network.IPv4,
		sshKey.PrivateKeyOpenssh,
		ignition,
		dependsOn,
	)
	if errKubeconfig != nil {
		return nil, errKubeconfig
	}
	if errCilium := cilium.DeployCilium(
		ctx,
		ciliumConfig,
		pulumi.DependsOn([]pulumi.Resource{kubeconfigCmd}),
	); errCilium != nil {
		return nil, errCilium
	}

	ctx.Export("k3s", pulumi.Map{
		"version": pulumi.String(k3s.Version),
		"token":   token.Password,
	})
	ctx.Export("ssh", pulumi.Map{
		"user":          pulumi.String(sshUser),
		"privateKey":    sshKey.PrivateKeyOpenssh,
		"publicKey":     sshKey.PublicKeyOpenssh,
		"hostPublicKey": hostKey.PublicKeyOpenssh,
	})

	return &clusterModel.Data{
		Kubeconfig: kubeconfig,
		Provider:   provider,
	}, nil
}

// validateConfig checks that the configuration has every value the Ignition template uses.
// flatcarConfig: configuration for flatcar.
// networkConfig: configuration for network.
// ciliumConfig: configuration for cilium.
func validateConfig(
	flatcarConfig *flatcarModel.Config,
	networkConfig *network.Config,
	ciliumConfig *cilModel.Config,
) error {
	if !slices.Contains(channels, flatcarConfig.ReleaseChannel()) {
		return fmt.Errorf("flatcar.channel must be one of %v", channels)
	}

	if errWindow := validateRebootWindow(flatcarConfig); errWindow != nil {
		return errWindow
	}

	machine := flatcarConfig.Machine
	if machine == nil || machine.Hostname == "" || machine.Storage == nil || machine.Storage.Disk == "" {
		return errors.New("flatcar.machine.hostname and storage.disk are required")
	}
	if machine.Storage.RootSizeGiB < 0 {
		return errors.New("flatcar.machine.storage.rootSizeGiB must not be negative")
	}
	if machine.Storage.LocalPersistentVolumeEnabled() && machine.Storage.LocalPersistentVolume.Size <= 0 {
		return errors.New("flatcar.machine.storage.localPersistentVolume.size must be positive")
	}
	// the cluster is dual-stack, and k3s needs a node IP of each family
	if machine.Network == nil || machine.Network.MAC == "" || machine.Network.IPv4 == "" ||
		machine.Network.IPv6 == "" {
		return errors.New("flatcar.machine.network.mac, ipv4 and ipv6 are required")
	}
	if errNet := validateNetworkConfig(networkConfig); errNet != nil {
		return errNet
	}

	cluster := flatcarConfig.Cluster
	if cluster == nil || cluster.Network == nil || !dualStack(cluster.Network.PodSubnets) ||
		!dualStack(cluster.Network.ServiceSubnets) {
		return errors.New("flatcar.cluster.network.podSubnets and serviceSubnets need v4 and v6")
	}
	if cluster.TerminatedPodGCThreshold < 0 {
		return errors.New("flatcar.cluster.terminatedPodGCThreshold must not be negative")
	}
	if ciliumConfig.PodSubnets == nil || ciliumConfig.PodSubnets.V4 == "" || ciliumConfig.PodSubnets.V6 == "" {
		return errors.New("cilium.podSubnets needs v4 and v6")
	}

	return nil
}

// validateNetworkConfig checks that the IPv4 and IPv6 network settings are present and in range.
// networkConfig: configuration for network.
func validateNetworkConfig(networkConfig *network.Config) error {
	ipv4, ipv6 := networkConfig.IPv4, networkConfig.IPv6
	if ipv4 == nil || ipv4.Gateway == "" || ipv6 == nil {
		return errors.New("network.ipv4, ipv4.gateway and network.ipv6 are required")
	}
	if ipv4.CIDRMask < minCIDRMask || ipv4.CIDRMask > maxIPv4CIDRMask {
		return errors.New("network.ipv4.cidrMask must be between 1 and 32")
	}
	if ipv6.CIDRMask < minCIDRMask || ipv6.CIDRMask > maxIPv6CIDRMask {
		return errors.New("network.ipv6.cidrMask must be between 1 and 128")
	}
	return nil
}

// dualStack reports whether the address configuration has an IPv4 and an IPv6 value.
// addresses: the address configuration.
func dualStack(addresses *flatcarModel.IPAddressConfig) bool {
	return addresses != nil && addresses.V4 != "" && addresses.V6 != ""
}

// validateRebootWindow checks the reboot window, since locksmithd stops at the first reboot with an invalid one.
// flatcarConfig: configuration for flatcar.
func validateRebootWindow(flatcarConfig *flatcarModel.Config) error {
	start := flatcarConfig.RebootWindowStart()
	if !rebootWindowStart.MatchString(start) {
		return fmt.Errorf("flatcar.rebootWindow.start %q must be \"HH:MM\" or \"Sun HH:MM\"", start)
	}

	length, errLength := time.ParseDuration(flatcarConfig.RebootWindowLength())
	period := day
	if strings.Contains(start, " ") {
		period = week
	}
	if errLength != nil || length <= 0 || length >= period {
		return fmt.Errorf("flatcar.rebootWindow.length must be a positive duration shorter than %s", period)
	}

	return nil
}
