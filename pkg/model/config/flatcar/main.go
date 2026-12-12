package flatcar

// Config defines configuration data for the Flatcar node and its k3s cluster.
type Config struct {
	// Machine is the machine configuration for the Flatcar node.
	Machine *MachineConfig `yaml:"machine,omitempty"`
	// Cluster is the k3s cluster configuration.
	Cluster *ClusterConfig `yaml:"cluster,omitempty"`
}

// MachineConfig defines configuration data for the Flatcar node.
type MachineConfig struct {
	// Hostname is the hostname of the machine.
	Hostname string `yaml:"hostname,omitempty"`
	// Network is the network configuration for the machine.
	Network *MachineNetworkConfig `yaml:"network,omitempty"`
}

// MachineNetworkConfig defines configuration data for the network of the Flatcar node.
type MachineNetworkConfig struct {
	// IPv4 is the static IPv4 address of the machine; IPv6 comes from router advertisements.
	IPv4 string `yaml:"ipv4,omitempty"`
	// MAC is the MAC address of the machine's network interface.
	MAC string `yaml:"mac,omitempty"`
}

// ClusterConfig defines configuration data for the k3s cluster.
type ClusterConfig struct {
	// Network is the network configuration for the cluster.
	Network *ClusterNetworkConfig `yaml:"network,omitempty"`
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
