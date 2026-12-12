package flatcar

import (
	"crypto/sha256"
	"encoding/hex"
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

const (
	// sshKeysDir holds additional public keys for the core user, one key per *.pub file.
	sshKeysDir = "./assets/ssh"
	// unversionedK3sURL and unversionedK3sSHA256 replace the k3s release when hashing the node configuration.
	unversionedK3sURL    = "https://k3s.invalid/k3s"
	unversionedK3sSHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
)

// renderIgnition renders the Butane template, translates it to Ignition and writes it to ignition.json.
// It returns the Ignition and the hash of the node configuration without the k3s release, which the Ignition
// also writes to the node.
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
) (pulumi.StringOutput, pulumi.StringOutput, error) {
	sshKeys, errKeys := readSSHKeys()
	if errKeys != nil {
		return pulumi.StringOutput{}, pulumi.StringOutput{}, errKeys
	}

	rendered, _ := pulumi.All(
		publicKey,
		token,
		hostKey.PrivateKeyOpenssh,
		hostKey.PublicKeyOpenssh,
	).ApplyT(func(args []any) ([]string, error) {
		generatedKey, _ := args[0].(string)
		k3sToken, _ := args[1].(string)
		hostPrivateKey, _ := args[2].(string)
		hostPublicKey, _ := args[3].(string)
		data := map[string]any{
			"configHash": "",
			"flatcar":    flatcarConfig,
			"network":    networkConfig,
			"gates":      gatesConfig,
			"sshKeys":    append([]string{strings.TrimSpace(generatedKey)}, sshKeys...),
			"sshHostKey": map[string]string{
				"Private": hostPrivateKey,
				"Public":  strings.TrimSpace(hostPublicKey),
			},
			"k3s": map[string]string{
				"URL":    unversionedK3sURL,
				"SHA256": unversionedK3sSHA256,
				"Token":  k3sToken,
			},
		}

		// the hash leaves out the k3s release: the system-upgrade-controller owns it, so a new release resets nothing
		unversioned, errHash := translateIgnition(data)
		if errHash != nil {
			return nil, errHash
		}
		sum := sha256.Sum256([]byte(unversioned))
		configHash := hex.EncodeToString(sum[:])

		data["configHash"] = configHash
		data["k3s"] = map[string]string{
			"URL":    k3s.URL,
			"SHA256": k3s.SHA256,
			"Token":  k3sToken,
		}
		ignition, errIgnition := translateIgnition(data)
		if errIgnition != nil {
			return nil, errIgnition
		}

		return []string{ignition, configHash}, nil
	}).(pulumi.StringArrayOutput)
	ignition := rendered.Index(pulumi.Int(0))
	configHash := rendered.Index(pulumi.Int(1))

	secretIgnition, _ := pulumi.ToSecret(ignition).(pulumi.StringOutput)
	_ = file.WriteAndUpload(ctx, "ignition.json", secretIgnition, secretFileMode)

	return secretIgnition, configHash, nil
}

// translateIgnition renders the Butane template with the given data and translates it to Ignition.
// data: the template data.
func translateIgnition(data map[string]any) (string, error) {
	rendered, errRender := template.Render("./assets/flatcar/butane.yml.j2", data)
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
