package externaldns

import (
	"encoding/json"
	"fmt"

	"github.com/muhlba91/pulumi-shared-library/pkg/lib/google/iam/role"
	"github.com/muhlba91/pulumi-shared-library/pkg/lib/vault/secret"
	slServiceAccount "github.com/muhlba91/pulumi-shared-library/pkg/util/google/native/iam/serviceaccount"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/config"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/google/serviceaccount"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/gates"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/google"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/secretstores"
)

// CreateResources creates the external-dns resources.
// ctx: Pulumi context.
// gatesConfig: Configuration for gates.
// googleConfig: Configuration for Google Cloud.
// secretStoresConfig: Configuration for secret stores (Vault).
func CreateResources(
	ctx *pulumi.Context,
	gatesConfig *gates.Config,
	googleConfig *google.Config,
	secretStoresConfig *secretstores.Config,
) error {
	if !gatesConfig.ExternalDNS {
		return nil
	}

	name := fmt.Sprintf("external-dns-%s-%s", config.GlobalName, config.Environment)
	truncatedName := name
	if len(name) > serviceaccount.MaxServiceAccountNameLength {
		truncatedName = name[:serviceaccount.MaxServiceAccountNameLength]
		log.Warn().
			Msgf("[externaldns] service account name '%s' is longer than %d characters, truncating to '%s'", name, serviceaccount.MaxServiceAccountNameLength, truncatedName)
	}

	roles := []string{"roles/dns.admin"}
	iam, err := slServiceAccount.CreateServiceAccountUser(ctx, &slServiceAccount.CreateOptions{
		Name:    truncatedName,
		Project: pulumi.String(googleConfig.Project),
	})
	if err != nil {
		log.Error().Err(err).Msg("[externaldns] failed to create service account user")
		return err
	}

	_, errMember := role.CreateMember(ctx, truncatedName, &role.MemberOptions{
		Member:  pulumi.Sprintf("serviceAccount:%s", iam.ServiceAccount.Email),
		Roles:   roles,
		Project: pulumi.String(googleConfig.DNSProject),
	})
	if errMember != nil {
		log.Error().Err(errMember).Msg("[externaldns] failed to create role member")
		return errMember
	}

	if !secretStoresConfig.Vault {
		return nil
	}

	vaultValue, _ := iam.Key.PrivateKey.ApplyT(func(key string) (string, error) {
		data, errMarshal := json.Marshal(map[string]string{
			"credentials": key,
		})
		if errMarshal != nil {
			log.Error().Err(errMarshal).Msg("[externaldns][vault] failed to marshal credentials")
			return "", errMarshal
		}
		return string(data), nil
	}).(pulumi.StringOutput)

	_, errVault := secret.Create(ctx, &secret.CreateOptions{
		Key:   "external-dns-google-cloud",
		Value: vaultValue,
		Path:  secretStoresConfig.VaultMount,
	})
	if errVault != nil {
		log.Error().Err(errVault).Msg("[externaldns][vault] failed to create secret")
		return errVault
	}

	return nil
}
