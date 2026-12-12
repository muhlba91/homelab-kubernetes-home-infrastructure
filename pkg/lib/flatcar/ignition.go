package flatcar

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	butane "github.com/coreos/butane/config"
	"github.com/coreos/butane/config/common"
	"github.com/muhlba91/pulumi-shared-library/pkg/util/template"
	"github.com/pulumi/pulumi-tls/sdk/v5/go/tls"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	flatcarModel "github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/flatcar"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/gates"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/network"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/util/file"
)

// sshKeysDir holds additional public keys for the core user, one key per *.pub file.
const sshKeysDir = "./assets/ssh"

// renderIgnition renders the Butane template, translates it to Ignition and writes it to ignition.json.
// ctx: Pulumi context.
// gatesConfig: configuration for gates.
// flatcarConfig: configuration for flatcar.
// networkConfig: configuration for network.
// k3s: the k3s release to install.
// publicKey: the generated public SSH key in OpenSSH format.
// hostKey: the SSH host key of the node.
// token: the k3s token.
func renderIgnition(
	ctx *pulumi.Context,
	gatesConfig *gates.Config,
	flatcarConfig *flatcarModel.Config,
	networkConfig *network.Config,
	k3s *k3sRelease,
	publicKey pulumi.StringOutput,
	hostKey *tls.PrivateKey,
	token pulumi.StringOutput,
) (pulumi.StringOutput, error) {
	sshKeys, errKeys := readSSHKeys()
	if errKeys != nil {
		return pulumi.StringOutput{}, errKeys
	}

	ignition, _ := pulumi.All(
		publicKey,
		token,
		hostKey.PrivateKeyOpenssh,
		hostKey.PublicKeyOpenssh,
	).ApplyT(func(args []any) (string, error) {
		generatedKey, _ := args[0].(string)
		k3sToken, _ := args[1].(string)
		hostPrivateKey, _ := args[2].(string)
		hostPublicKey, _ := args[3].(string)

		rendered, errRender := template.Render("./assets/flatcar/butane.yml.j2", map[string]any{
			"flatcar": flatcarConfig,
			"network": networkConfig,
			"gates":   gatesConfig,
			"sshKeys": append([]string{strings.TrimSpace(generatedKey)}, sshKeys...),
			"sshHostKey": map[string]string{
				"Private": hostPrivateKey,
				"Public":  strings.TrimSpace(hostPublicKey),
			},
			"k3s": map[string]string{
				"URL":    k3s.URL,
				"SHA256": k3s.SHA256,
				"Token":  k3sToken,
			},
		})
		if errRender != nil {
			log.Error().Err(errRender).Msg("[flatcar][ignition] failed to render butane template")
			return "", errRender
		}

		out, report, errTranslate := butane.TranslateBytes([]byte(rendered), common.TranslateBytesOptions{
			Raw:    true,
			Pretty: true,
		})
		if errTranslate != nil {
			log.Error().Err(errTranslate).Msgf("[flatcar][ignition] failed to translate butane config: %s", report.String())
			return "", errTranslate
		}
		if len(report.Entries) > 0 {
			log.Warn().Msgf("[flatcar][ignition] butane translation produced warnings: %s", report.String())
		}

		return string(out), nil
	}).(pulumi.StringOutput)

	secretIgnition, _ := pulumi.ToSecret(ignition).(pulumi.StringOutput)
	_ = file.WriteAndUpload(ctx, "ignition.json", secretIgnition, secretFileMode)

	return secretIgnition, nil
}

// readSSHKeys reads every *.pub file in sshKeysDir.
func readSSHKeys() ([]string, error) {
	paths, errGlob := filepath.Glob(filepath.Join(sshKeysDir, "*.pub"))
	if errGlob != nil {
		log.Error().Err(errGlob).Msgf("[flatcar][ignition] failed to list %q", sshKeysDir)
		return nil, errGlob
	}

	keys := make([]string, 0, len(paths))
	for _, path := range paths {
		content, errRead := os.ReadFile(path)
		if errRead != nil {
			log.Error().Err(errRead).Msgf("[flatcar][ignition] failed to read %q", path)
			return nil, errRead
		}
		key := strings.TrimSpace(string(content))
		if key == "" || strings.Contains(key, "\n") {
			errKey := fmt.Errorf("%q must hold exactly one public key", path)
			log.Error().Err(errKey).Msg("[flatcar][ignition] invalid ssh key file")
			return nil, errKey
		}
		keys = append(keys, key)
	}

	return keys, nil
}
