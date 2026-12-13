package main

import (
	"fmt"

	"github.com/muhlba91/pulumi-shared-library/pkg/util/dir"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"

	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/buckets"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/certmanager"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/config"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/externaldns"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/flatcar"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/flux"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/google/serviceaccount"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/homeassistant"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/kubernetes"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/passwords"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/cluster"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/bucket"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/cilium"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/clusterintegration"
	flatcarModel "github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/flatcar"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/gates"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/google"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/network"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/password"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/scaleway"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/secretstores"
)

func main() {
	pulumi.Run(func(ctx *pulumi.Context) error {
		// configuration
		gatesConfig, googleConfig, scalewayConfig, flatcarConfig, ciliumConfig, clusterIntegrationConfig, networkConfig, secretStoresConfig, bucketsConfig, passwordsConfig, err := config.LoadConfig(
			ctx,
		)
		if err != nil {
			return err
		}
		// a preview keeps the files: it cannot rewrite the kubeconfig while the k3s-kubeconfig command is pending
		if !ctx.DryRun() {
			if errDir := dir.Create(fmt.Sprintf("outputs/%s", config.Environment)); errDir != nil {
				return errDir
			}
		}

		if errRes := createCloudResources(
			ctx,
			gatesConfig,
			googleConfig,
			scalewayConfig,
			secretStoresConfig,
			bucketsConfig,
			passwordsConfig,
		); errRes != nil {
			return errRes
		}

		return createClusterResources(
			ctx,
			gatesConfig,
			googleConfig,
			flatcarConfig,
			networkConfig,
			ciliumConfig,
			clusterIntegrationConfig,
		)
	})
}

func createCloudResources(
	ctx *pulumi.Context,
	gatesConfig *gates.Config,
	googleConfig *google.Config,
	scalewayConfig *scaleway.Config,
	secretStoresConfig *secretstores.Config,
	bucketsConfig *bucket.Config,
	passwordsConfig *password.Config,
) error {
	iam, errIAM := serviceaccount.Create(ctx, googleConfig, secretStoresConfig)
	if errIAM != nil {
		return errIAM
	}
	errBuckets := buckets.CreateBuckets(ctx, scalewayConfig, bucketsConfig, secretStoresConfig)
	if errBuckets != nil {
		return errBuckets
	}
	if errPasswords := passwords.Create(ctx, passwordsConfig, secretStoresConfig); errPasswords != nil {
		return errPasswords
	}
	errHA := homeassistant.CreateResources(
		ctx,
		gatesConfig,
		googleConfig,
		secretStoresConfig,
		iam["home-assistant"],
	)
	if errHA != nil {
		return errHA
	}
	if errDNS := externaldns.CreateResources(ctx, gatesConfig, googleConfig, secretStoresConfig); errDNS != nil {
		return errDNS
	}
	return certmanager.CreateResources(ctx, gatesConfig, googleConfig, secretStoresConfig)
}

func createClusterResources(
	ctx *pulumi.Context,
	gatesConfig *gates.Config,
	googleConfig *google.Config,
	flatcarConfig *flatcarModel.Config,
	networkConfig *network.Config,
	ciliumConfig *cilium.Config,
	clusterIntegrationConfig *clusterintegration.Config,
) error {
	var clusterData *cluster.Data
	if gatesConfig.Cluster {
		var errCluster error
		clusterData, errCluster = flatcar.CreateCluster(
			ctx,
			gatesConfig,
			flatcarConfig,
			networkConfig,
			ciliumConfig,
		)
		if errCluster != nil {
			return errCluster
		}
	}

	if !gatesConfig.Flux {
		return nil
	}

	provider, errProvider := kubernetes.RetrieveProvider(ctx, clusterData, clusterIntegrationConfig)
	if errProvider != nil {
		return errProvider
	}
	return flux.CreateResources(ctx, gatesConfig, googleConfig, provider)
}
