package serviceaccount

import (
	gmodel "github.com/muhlba91/pulumi-shared-library/pkg/model/google/native/iam/serviceaccount"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"

	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/google"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/secretstores"
)

// Create creates the Google service account resources.
// ctx: Pulumi context.
// googleConfig: Configuration for Google Cloud.
// secretStoresConfig: Configuration for secret stores (Vault).
func Create(
	ctx *pulumi.Context,
	googleConfig *google.Config,
	secretStoresConfig *secretstores.Config,
) (map[string]*gmodel.User, error) {
	users := make(map[string]*gmodel.User)

	for _, name := range googleConfig.ServiceAccounts {
		user, errAccount := createAccount(ctx, name, googleConfig, secretStoresConfig)
		if errAccount != nil {
			return nil, errAccount
		}
		users[name] = user
	}

	return users, nil
}
