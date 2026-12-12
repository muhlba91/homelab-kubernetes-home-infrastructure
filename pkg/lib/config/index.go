package config

import (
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
	// GCPDefaultRegion is the default GCP region for deployments.
	GCPDefaultRegion = "europe-west4"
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
	ciErr := cfg.GetObject("clusterIntegration", &clusterIntegrationConfig)
	if ciErr != nil {
		log.Error().Err(ciErr).Msg("[config] failed to get optional clusterIntegration config")
	}

	var networkConfig network.Config
	cfg.RequireObject("network", &networkConfig)

	var secretStoresConfig secretstores.Config
	cfg.RequireObject("secretStores", &secretStoresConfig)

	var bucketsConfig bucket.Config
	bErr := cfg.GetObject("buckets", &bucketsConfig)
	if bErr != nil {
		log.Error().Err(bErr).Msg("[config] failed to get optional buckets config")
	}

	var passwordsConfig password.Config
	pErr := cfg.GetObject("passwords", &passwordsConfig)
	if pErr != nil {
		log.Error().Err(pErr).Msg("[config] failed to get optional passwords config")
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
