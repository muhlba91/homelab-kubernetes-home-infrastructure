package passwords

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/muhlba91/pulumi-shared-library/pkg/lib/random"
	"github.com/muhlba91/pulumi-shared-library/pkg/lib/vault/secret"
	"github.com/muhlba91/pulumi-shared-library/pkg/util/defaults"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/password"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/secretstores"
)

const (
	defaultPasswordLength  = 16
	defaultPasswordSpecial = true
)

// Create creates the password resources.
// ctx: Pulumi context.
// passwordsConfig: Configuration for passwords.
// secretStoresConfig: Configuration for secret stores (Vault).
func Create(
	ctx *pulumi.Context,
	passwordsConfig *password.Config,
	secretStoresConfig *secretstores.Config,
) error {
	if err := validate(passwordsConfig); err != nil {
		return err
	}

	if !secretStoresConfig.Vault {
		return nil
	}

	for vaultPath, entries := range passwordsConfig.Data {
		if errSecret := createVaultSecret(ctx, vaultPath, entries, secretStoresConfig); errSecret != nil {
			return errSecret
		}
	}

	return nil
}

// createVaultSecret generates passwords for a Vault path and stores them as a single JSON secret.
// ctx: Pulumi context.
// vaultPath: Vault path the passwords will be stored at.
// entries: Password configurations keyed by Vault secret key.
// secretStoresConfig: Configuration for secret stores (Vault).
func createVaultSecret(
	ctx *pulumi.Context,
	vaultPath string,
	entries map[string]*password.PasswordConfig,
	secretStoresConfig *secretstores.Config,
) error {
	keys := slices.Sorted(maps.Keys(entries))

	values := make([]any, 0, len(keys))
	for _, vaultKey := range keys {
		val, errVal := createPasswordValue(ctx, vaultPath, vaultKey, entries[vaultKey])
		if errVal != nil {
			return errVal
		}
		values = append(values, val)
	}

	vaultValue, _ := pulumi.All(values...).ApplyT(func(args []any) (string, error) {
		data := make(map[string]string, len(keys))
		for i, vaultKey := range keys {
			passwd, ok := args[i].(string)
			if !ok {
				errCast := fmt.Errorf("failed to cast password for %q", vaultPath+"/"+vaultKey)
				log.Error().Err(errCast).Msg("[passwords][vault] invalid password output")
				return "", errCast
			}
			data[vaultKey] = passwd
		}

		marshaled, errMarshal := json.Marshal(data)
		if errMarshal != nil {
			log.Error().Err(errMarshal).Msgf("[passwords][vault] failed to marshal passwords for %s", vaultPath)
			return "", errMarshal
		}
		return string(marshaled), nil
	}).(pulumi.StringOutput)

	_, errVault := secret.Create(ctx, &secret.CreateOptions{
		Key:   vaultPath,
		Value: vaultValue,
		Path:  secretStoresConfig.VaultMount,
	})
	if errVault != nil {
		log.Error().Err(errVault).Msgf("[passwords][vault] failed to create secret for %s", vaultPath)
		return errVault
	}

	return nil
}

// validate checks that no entry mixes a provided password with generation options.
// passwordsConfig: Configuration for passwords.
func validate(passwordsConfig *password.Config) error {
	var errs []error
	for vaultPath, entries := range passwordsConfig.Data {
		for vaultKey, config := range entries {
			if config == nil || config.Password == nil || *config.Password == "" {
				continue
			}
			if config.Length != nil || config.Special != nil || config.Prefix != nil {
				errs = append(errs, fmt.Errorf(
					"[passwords] %s/%s: 'password' cannot be combined with 'length', 'special' or 'prefix'",
					vaultPath,
					vaultKey,
				))
			}
		}
	}
	return errors.Join(errs...)
}

// createPasswordValue returns the password value for a single Vault path/key entry.
// ctx: Pulumi context.
// vaultPath: Vault path the password will be stored at.
// vaultKey: key within the Vault path the password will be stored at.
// config: Configuration for the password.
func createPasswordValue(
	ctx *pulumi.Context,
	vaultPath string,
	vaultKey string,
	config *password.PasswordConfig,
) (pulumi.StringOutput, error) {
	if config == nil {
		config = &password.PasswordConfig{}
	}
	if config.Password != nil && *config.Password != "" {
		log.Info().Msgf("[passwords] using provided password for %s/%s", vaultPath, vaultKey)
		return pulumi.String(*config.Password).ToStringOutput(), nil
	}

	opts := &random.PasswordOptions{
		Length:  defaults.GetOrDefault(config.Length, defaultPasswordLength),
		Special: defaults.GetOrDefault(config.Special, defaultPasswordSpecial),
	}

	pw, err := random.CreatePassword(ctx, fmt.Sprintf("password-%s-%s", vaultPath, vaultKey), opts)
	if err != nil {
		log.Error().Err(err).Msgf("[passwords] failed to create password for %s/%s", vaultPath, vaultKey)
		return pulumi.StringOutput{}, err
	}
	if config.Prefix != nil && *config.Prefix != "" {
		return pulumi.Sprintf("%s%s", *config.Prefix, pw.Password), nil
	}
	return pw.Password, nil
}
