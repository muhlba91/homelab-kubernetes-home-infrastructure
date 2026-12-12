package flatcar

import (
	"os"

	"github.com/pulumi/pulumi-command/sdk/go/command/remote"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"
)

// resetScript stores the Ignition and resets the node if its configuration changed; it runs on the node.
const resetScript = "./assets/flatcar/reset.sh"

// resetNode applies a changed node configuration: it stores the Ignition on the node and resets the node with it.
// ctx: Pulumi context.
// ipv4: the IPv4 address of the node.
// privateKey: the generated private SSH key in OpenSSH format.
// ignition: the Ignition config.
// configHash: the hash of the node configuration without the k3s release.
func resetNode(
	ctx *pulumi.Context,
	ipv4 string,
	privateKey pulumi.StringOutput,
	ignition pulumi.StringOutput,
	configHash pulumi.StringOutput,
) (pulumi.Resource, error) {
	script, errRead := os.ReadFile(resetScript)
	if errRead != nil {
		log.Error().Err(errRead).Msgf("[flatcar][reset] failed to read %q", resetScript)
		return nil, errRead
	}

	// sshd accepts no environment variables, so the hash is set in the script itself
	command, _ := configHash.ApplyT(func(hash string) string {
		return "CONFIG_HASH=" + hash + "\n" + string(script)
	}).(pulumi.StringOutput)

	cmd, errCmd := remote.NewCommand(ctx, "flatcar-reset", &remote.CommandArgs{
		Connection: nodeConnection(ipv4, privateKey),
		Create:     command,
		Stdin:      ignition,
		Logging:    remote.LoggingStderr,
	}, pulumi.Timeouts(&pulumi.CustomTimeouts{Create: nodeTimeout, Update: nodeTimeout}))
	if errCmd != nil {
		log.Error().Err(errCmd).Msg("[flatcar][reset] failed to create flatcar-reset command")
		return nil, errCmd
	}

	return cmd, nil
}
