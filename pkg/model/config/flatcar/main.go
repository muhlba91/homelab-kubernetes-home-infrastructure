package flatcar

const (
	// defaultRootSizeGiB is the size of the ROOT partition if none is configured.
	defaultRootSizeGiB = 64
	// mibPerGiB converts GiB to MiB.
	mibPerGiB = 1024
	// defaultChannel is the release channel if none is configured.
	defaultChannel = "stable"
	// defaultTerminatedPodGCThreshold is the number of finished pods kept if none is configured.
	defaultTerminatedPodGCThreshold = 100
	// defaultRebootWindowStart is the daily start of the reboot window if none is configured.
	defaultRebootWindowStart = "00:00"
	// defaultRebootWindowLength is the length of the reboot window if none is configured.
	defaultRebootWindowLength = "1h"
)

// Config defines configuration data for the Flatcar node and its k3s cluster.
type Config struct {
	// Channel is the Flatcar release channel to install from and update in. Defaults to "stable".
	Channel string `yaml:"channel,omitempty"`
	// AutoReset applies a changed node configuration by resetting the node with the new Ignition.
	AutoReset bool `yaml:"autoReset,omitempty"`
	// RebootWindow is when locksmithd may reboot the node into a downloaded update.
	RebootWindow *RebootWindowConfig `yaml:"rebootWindow,omitempty"`
	// Machine is the machine configuration for the Flatcar node.
	Machine *MachineConfig `yaml:"machine,omitempty"`
	// Cluster is the k3s cluster configuration.
	Cluster *ClusterConfig `yaml:"cluster,omitempty"`
}

// ReleaseChannel returns the Flatcar release channel.
func (c *Config) ReleaseChannel() string {
	if c.Channel == "" {
		return defaultChannel
	}
	return c.Channel
}

// RebootWindowConfig defines when locksmithd may reboot the node, in the node's time zone (UTC).
type RebootWindowConfig struct {
	// Start is the start of the window, daily ("00:00") or weekly ("Sun 00:00"). Defaults to "00:00".
	Start string `yaml:"start,omitempty"`
	// Length is the length of the window as a Go duration ("1h"). Defaults to "1h".
	Length string `yaml:"length,omitempty"`
}

// RebootWindowStart returns the start of the reboot window.
func (c *Config) RebootWindowStart() string {
	if c.RebootWindow == nil || c.RebootWindow.Start == "" {
		return defaultRebootWindowStart
	}
	return c.RebootWindow.Start
}

// RebootWindowLength returns the length of the reboot window.
func (c *Config) RebootWindowLength() string {
	if c.RebootWindow == nil || c.RebootWindow.Length == "" {
		return defaultRebootWindowLength
	}
	return c.RebootWindow.Length
}

// MachineConfig defines configuration data for the Flatcar node.
type MachineConfig struct {
	// Hostname is the hostname of the machine.
	Hostname string `yaml:"hostname,omitempty"`
	// Network is the network configuration for the machine.
	Network *MachineNetworkConfig `yaml:"network,omitempty"`
	// Storage is the disk layout of the machine.
	Storage *MachineStorageConfig `yaml:"storage,omitempty"`
}

// MachineStorageConfig defines the disk layout of the Flatcar node: ROOT and a DATA partition mounted at /var.
type MachineStorageConfig struct {
	// Disk is the install disk; the same device is passed to flatcar-install.
	Disk string `yaml:"disk,omitempty"`
	// RootSizeGiB is the size of the ROOT partition in GiB; the DATA partition takes the rest of the disk. Defaults to 64.
	RootSizeGiB int `yaml:"rootSizeGiB,omitempty"`
	// LocalPersistentVolume is the volume group for Kubernetes local persistent volumes.
	LocalPersistentVolume *LocalPersistentVolumeConfig `yaml:"localPersistentVolume,omitempty"`
}

// LocalPersistentVolumeConfig defines the file-backed LVM volume group on the DATA partition.
type LocalPersistentVolumeConfig struct {
	// Enabled creates and activates the volume group. Defaults to false.
	Enabled bool `yaml:"enabled,omitempty"`
	// Size is the size of the backing file in GiB; required if enabled.
	Size int `yaml:"size,omitempty"`
	// Discard lets the volumes free blocks of the backing file, which gives up its reserved space. Defaults to false.
	Discard bool `yaml:"discard,omitempty"`
}

// LocalPersistentVolumeEnabled reports whether the volume group for local persistent volumes is enabled.
func (s *MachineStorageConfig) LocalPersistentVolumeEnabled() bool {
	return s.LocalPersistentVolume != nil && s.LocalPersistentVolume.Enabled
}

// RootSizeMiB returns the size of the ROOT partition in MiB.
func (s *MachineStorageConfig) RootSizeMiB() int {
	size := s.RootSizeGiB
	if size == 0 {
		size = defaultRootSizeGiB
	}
	return size * mibPerGiB
}

// MachineNetworkConfig defines configuration data for the network of the Flatcar node.
type MachineNetworkConfig struct {
	// IPv4 is the static IPv4 address of the machine; the API server, etcd and SSH use it.
	IPv4 string `yaml:"ipv4,omitempty"`
	// IPv6 is the static IPv6 address of the machine, used only as the second k3s node IP of a dual-stack cluster.
	IPv6 string `yaml:"ipv6,omitempty"`
	// MAC is the MAC address of the machine's network interface.
	MAC string `yaml:"mac,omitempty"`
}

// ClusterConfig defines configuration data for the k3s cluster.
type ClusterConfig struct {
	// Network is the network configuration for the cluster.
	Network *ClusterNetworkConfig `yaml:"network,omitempty"`
	// TerminatedPodGCThreshold is the number of finished pods kept before the oldest are deleted. Defaults to 100.
	TerminatedPodGCThreshold int `yaml:"terminatedPodGCThreshold,omitempty"`
}

// PodGCThreshold returns the number of finished pods kept before the oldest are deleted.
func (c *ClusterConfig) PodGCThreshold() int {
	if c.TerminatedPodGCThreshold == 0 {
		return defaultTerminatedPodGCThreshold
	}
	return c.TerminatedPodGCThreshold
}

// ClusterNetworkConfig defines configuration data for the cluster network.
type ClusterNetworkConfig struct {
	// PodSubnets is the IP address configuration for pod subnets.
	PodSubnets *IPAddressConfig `yaml:"podSubnets,omitempty"`
	// ServiceSubnets is the IP address configuration for service subnets.
	ServiceSubnets *IPAddressConfig `yaml:"serviceSubnets,omitempty"`
}

// IPAddressConfig defines configuration data for IP addresses.
type IPAddressConfig struct {
	// V4 is the IPv4 address configuration.
	V4 string `yaml:"v4,omitempty"`
	// V6 is the IPv6 address configuration.
	V6 string `yaml:"v6,omitempty"`
}
