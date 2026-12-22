package serviceaccount

import (
	"encoding/json"
	"fmt"

	"github.com/muhlba91/pulumi-shared-library/pkg/lib/vault/secret"
	gmodel "github.com/muhlba91/pulumi-shared-library/pkg/model/google/native/iam/serviceaccount"
	slServiceAccount "github.com/muhlba91/pulumi-shared-library/pkg/util/google/native/iam/serviceaccount"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/config"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/google"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/secretstores"
)

// createAccount creates a service account in GCP and stores the credentials in Vault.
// ctx: Pulumi context.
// name: The name of the service account.
// googleConfig: Configuration for Google Cloud.
// secretStoresConfig: Configuration for secret stores (Vault).
func createAccount(
	ctx *pulumi.Context,
	name string,
	googleConfig *google.Config,
	secretStoresConfig *secretstores.Config,
) (*gmodel.User, error) {
	fullName := fmt.Sprintf("%s-%s-%s", name, config.GlobalName, config.Environment)
	truncatedName := fullName
	if len(fullName) > MaxServiceAccountNameLength {
		truncatedName = fullName[:MaxServiceAccountNameLength]
		log.Warn().
			Msgf("[google][serviceaccount] name %s is longer than %d characters, truncating to %s", fullName, MaxServiceAccountNameLength, truncatedName)
	}

	iam, err := slServiceAccount.CreateServiceAccountUser(ctx, &slServiceAccount.CreateOptions{
		Name:    truncatedName,
		Project: pulumi.String(googleConfig.Project),
	})
	if err != nil {
		log.Error().Err(err).Msgf("[google][serviceaccount] failed to create service account user for %s", name)
		return nil, err
	}

	if !secretStoresConfig.Vault {
		return iam, nil
	}

	vaultValue, _ := iam.Key.PrivateKey.ApplyT(func(creds string) (string, error) {
		data, errMarshal := json.Marshal(map[string]string{
			"credentials": creds,
		})
		if errMarshal != nil {
			log.Error().Err(errMarshal).Msgf("[google][serviceaccount][vault] failed to marshal credentials for %s", name)
			return "", errMarshal
		}
		return string(data), nil
	}).(pulumi.StringOutput)

	_, errVault := secret.Create(ctx, &secret.CreateOptions{
		Key:   fmt.Sprintf("%s-google-cloud", name),
		Value: vaultValue,
		Path:  secretStoresConfig.VaultMount,
	})
	if errVault != nil {
		log.Error().Err(errVault).Msgf("[google][serviceaccount][vault] failed to create secret for %s", name)
		return nil, errVault
	}

	return iam, nil
}
