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
			_ = dir.Create(fmt.Sprintf("outputs/%s", config.Environment))
		}

		// resources
		iam := serviceaccount.Create(ctx, googleConfig, secretStoresConfig)
		buckets.CreateBuckets(ctx, scalewayConfig, bucketsConfig, secretStoresConfig)
		if errPasswords := passwords.Create(ctx, passwordsConfig, secretStoresConfig); errPasswords != nil {
			return errPasswords
		}
		homeassistant.CreateResources(ctx, gatesConfig, googleConfig, secretStoresConfig, iam["home-assistant"])
		externaldns.CreateResources(ctx, gatesConfig, googleConfig, secretStoresConfig)
		certmanager.CreateResources(ctx, gatesConfig, googleConfig, secretStoresConfig)

		// flatcar cluster
		var clusterData *cluster.Data
		if gatesConfig.Cluster {
			clusterData, err = flatcar.CreateCluster(ctx, gatesConfig, flatcarConfig, networkConfig, ciliumConfig)
			if err != nil {
				return err
			}
		}
		provider, err := kubernetes.RetrieveProvider(ctx, clusterData, clusterIntegrationConfig)
		if err != nil {
			return err
		}

		// flux
		flux.CreateResources(ctx, gatesConfig, googleConfig, provider)

		return nil
	})
}
