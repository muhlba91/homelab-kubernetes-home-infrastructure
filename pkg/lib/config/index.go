package config

import (
	"errors"
	"fmt"

	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
	"github.com/rs/zerolog/log"

	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/bucket"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/cilium"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/clusterintegration"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/flatcar"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/gates"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/google"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/network"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/password"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/scaleway"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/secretstores"
)

//nolint:gochecknoglobals // global configuration is acceptable here
var (
	// Environment holds the current deployment environment (e.g., dev, staging, prod).
	Environment string
	// GlobalName is a constant name used across resources.
	GlobalName = "home"
	// ScalewayDefaultRegion is the default Scaleway region for deployments.
	ScalewayDefaultRegion = "fr-par"
	// BucketPath is the path within the buckets for this project.
	BucketPath string
	// BucketID is the ID of the main storage bucket.
	BucketID string
	// BackupBucketID is the ID of the backup storage bucket.
	BackupBucketID string
)

// LoadConfig loads the configuration for the given Pulumi context.
// ctx: The Pulumi context.
func LoadConfig(
	ctx *pulumi.Context,
) (
	*gates.Config,
	*google.Config,
	*scaleway.Config,
	*flatcar.Config,
	*cilium.Config,
	*clusterintegration.Config,
	*network.Config,
	*secretstores.Config,
	*bucket.Config,
	*password.Config,
	error,
) {
	Environment = ctx.Stack()

	cfg := config.New(ctx, "")

	BucketID = cfg.Require("bucketId")
	BackupBucketID = cfg.Require("backupBucketId")
	BucketPath = fmt.Sprintf("cluster/%s", Environment)

	var gatesConfig gates.Config
	cfg.RequireObject("gates", &gatesConfig)

	var googleConfig google.Config
	cfg.RequireObject("google", &googleConfig)

	var scalewayConfig scaleway.Config
	cfg.RequireObject("scaleway", &scalewayConfig)

	var flatcarConfig flatcar.Config
	cfg.RequireObject("flatcar", &flatcarConfig)

	var ciliumConfig cilium.Config
	cfg.RequireObject("cilium", &ciliumConfig)

	var clusterIntegrationConfig clusterintegration.Config
	if errCI := cfg.GetObject("clusterIntegration", &clusterIntegrationConfig); errCI != nil {
		log.Error().Err(errCI).Msg("[config] failed to get optional clusterIntegration config")
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, errCI
	}

	var networkConfig network.Config
	cfg.RequireObject("network", &networkConfig)

	var secretStoresConfig secretstores.Config
	cfg.RequireObject("secretStores", &secretStoresConfig)
	if secretStoresConfig.Vault && secretStoresConfig.VaultMount == "" {
		errVault := errors.New("secretStores.vaultMount is required when secretStores.vault is true")
		log.Error().Err(errVault).Msg("[config] invalid secretStores config")
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, errVault
	}

	var bucketsConfig bucket.Config
	if errBuckets := cfg.GetObject("buckets", &bucketsConfig); errBuckets != nil {
		log.Error().Err(errBuckets).Msg("[config] failed to get optional buckets config")
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, errBuckets
	}

	var passwordsConfig password.Config
	if errPasswords := cfg.GetObject("passwords", &passwordsConfig); errPasswords != nil {
		log.Error().Err(errPasswords).Msg("[config] failed to get optional passwords config")
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, errPasswords
	}

	return &gatesConfig,
		&googleConfig,
		&scalewayConfig,
		&flatcarConfig,
		&ciliumConfig,
		&clusterIntegrationConfig,
		&networkConfig,
		&secretStoresConfig,
		&bucketsConfig,
		&passwordsConfig,
		nil
}

// CommonLabels returns a map of common labels to be used across resources.
func CommonLabels() map[string]string {
	return map[string]string{
		"environment": Environment,
		"cluster":     GlobalName,
	}
}
