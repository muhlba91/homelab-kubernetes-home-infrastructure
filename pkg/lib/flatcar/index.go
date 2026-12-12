package flatcar

import (
	"os"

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
	// secretFileMode is the mode of written files that hold secrets.
	secretFileMode os.FileMode = 0o600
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
	k3s, errK3s := readK3sRelease()
	if errK3s != nil {
		return nil, errK3s
	}

	sshKey, errKey := tls.Create(ctx, "flatcar-core", &tls.CreateOptions{Algorithm: tls.AlgorithmED25519})
	if errKey != nil {
		log.Error().Err(errKey).Msg("[flatcar] failed to create ssh key")
		return nil, errKey
	}
	token, errToken := random.CreatePassword(ctx, "k3s-token", &random.PasswordOptions{Length: k3sTokenLength})
	if errToken != nil {
		log.Error().Err(errToken).Msg("[flatcar] failed to create k3s token")
		return nil, errToken
	}

	ignition, errIgnition := renderIgnition(
		ctx,
		gatesConfig,
		flatcarConfig,
		networkConfig,
		k3s,
		sshKey.PublicKeyOpenssh,
		token.Password,
	)
	if errIgnition != nil {
		return nil, errIgnition
	}

	provider, kubeconfig, kubeconfigCmd, errKubeconfig := fetchKubeconfig(
		ctx,
		flatcarConfig.Machine.Network.IPv4,
		sshKey.PrivateKeyOpenssh,
		ignition,
	)
	if errKubeconfig != nil {
		return nil, errKubeconfig
	}
	cilium.DeployCilium(ctx, ciliumConfig, pulumi.DependsOn([]pulumi.Resource{kubeconfigCmd}))

	ctx.Export("k3sVersion", pulumi.String(k3s.Version))
	ctx.Export("sshPrivateKey", sshKey.PrivateKeyOpenssh)
	ctx.Export("k3sToken", token.Password)

	return &clusterModel.Data{
		Kubeconfig: kubeconfig,
		Provider:   provider,
	}, nil
}
