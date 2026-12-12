package flatcar

import (
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/pulumi/pulumi-command/sdk/go/command/remote"
	k8sProvider "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/config"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/util/file"
)

const (
	// kubeconfigScript waits for k3s and prints its kubeconfig; it runs on the node.
	kubeconfigScript = "./assets/flatcar/kubeconfig.sh"
	// nodeTimeout covers the manual install, a reset and the first boot of the node.
	nodeTimeout = "60m"
	// dialTimeoutSeconds is the timeout of a single SSH connection attempt.
	dialTimeoutSeconds = 30
	// refreshLayout formats the monthly refresh trigger: the client certificate of the kubeconfig is valid for 365 days
	// and k3s renews it on the node only, when k3s starts.
	refreshLayout = "2006-01"
)

// fetchKubeconfig waits for k3s on the node, fetches its kubeconfig over SSH and creates a Kubernetes provider.
// It returns the provider, the kubeconfig and the command resource.
// ctx: Pulumi context.
// ipv4: the IPv4 address of the node.
// privateKey: the generated private SSH key in OpenSSH format.
// ignition: the Ignition config; a change fetches the kubeconfig again, as does a new month.
// dependsOn: resources to wait for, such as the reset of the node.
func fetchKubeconfig(
	ctx *pulumi.Context,
	ipv4 string,
	privateKey pulumi.StringOutput,
	ignition pulumi.StringOutput,
	dependsOn []pulumi.Resource,
) (*k8sProvider.Provider, pulumi.StringOutput, pulumi.Resource, error) {
	script, errRead := os.ReadFile(kubeconfigScript)
	if errRead != nil {
		log.Error().Err(errRead).Msgf("[flatcar][kubeconfig] failed to read %q", kubeconfigScript)
		return nil, pulumi.StringOutput{}, nil, errRead
	}

	cmd, errCmd := remote.NewCommand(ctx, "k3s-kubeconfig", &remote.CommandArgs{
		Connection: nodeConnection(ipv4, privateKey),
		Create:     pulumi.String("sh -s"),
		Stdin:      pulumi.String(string(script)),
		Logging:    remote.LoggingStderr,
		Triggers:   pulumi.Array{ignition, pulumi.String(time.Now().UTC().Format(refreshLayout))},
	},
		pulumi.AdditionalSecretOutputs([]string{"stdout"}),
		pulumi.DependsOn(dependsOn),
		pulumi.Timeouts(&pulumi.CustomTimeouts{Create: nodeTimeout, Update: nodeTimeout}),
	)
	if errCmd != nil {
		log.Error().Err(errCmd).Msg("[flatcar][kubeconfig] failed to create k3s-kubeconfig command")
		return nil, pulumi.StringOutput{}, nil, errCmd
	}

	kubeconfig, _ := cmd.Stdout.ApplyT(func(raw string) string {
		return strings.ReplaceAll(raw, "https://127.0.0.1:6443", "https://"+net.JoinHostPort(ipv4, "6443"))
	}).(pulumi.StringOutput)
	_ = file.WriteAndUpload(ctx, "admin.conf", kubeconfig, secretFileMode)

	provider, errProv := k8sProvider.NewProvider(
		ctx,
		fmt.Sprintf("%s-cluster", config.GlobalName),
		&k8sProvider.ProviderArgs{
			Kubeconfig: kubeconfig,
		},
	)
	if errProv != nil {
		log.Error().Err(errProv).Msg("[flatcar][kubeconfig] failed to create kubernetes provider")
		return nil, pulumi.StringOutput{}, nil, errProv
	}

	return provider, kubeconfig, cmd, nil
}

// nodeConnection returns the SSH connection to the node; it retries until the node is reachable.
// ipv4: the IPv4 address of the node.
// privateKey: the generated private SSH key in OpenSSH format.
func nodeConnection(ipv4 string, privateKey pulumi.StringOutput) remote.ConnectionArgs {
	return remote.ConnectionArgs{
		Host:           pulumi.String(ipv4),
		User:           pulumi.String(sshUser),
		PrivateKey:     privateKey,
		DialErrorLimit: pulumi.Int(-1),
		PerDialTimeout: pulumi.Int(dialTimeoutSeconds),
	}
}
