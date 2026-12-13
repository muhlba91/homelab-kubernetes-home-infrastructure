package scaleway

import (
	"fmt"

	sbucket "github.com/muhlba91/pulumi-shared-library/pkg/lib/scaleway/storage/bucket"
	smodel "github.com/muhlba91/pulumi-shared-library/pkg/model/scaleway/iam/application"
	"github.com/muhlba91/pulumi-shared-library/pkg/util/defaults"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/lib/config"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/bucket"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/scaleway"
	"github.com/muhlba91/homelab-kubernetes-home-infrastructure/pkg/model/config/secretstores"
)

// CreateBuckets creates the Scaleway bucket resources.
// ctx: Pulumi context.
// scalewayConfig: Configuration for Scaleway.
// bucketsConfig: Configuration for buckets.
// secretStoresConfig: Configuration for secret stores (Vault).
func CreateBuckets(
	ctx *pulumi.Context,
	scalewayConfig *scaleway.Config,
	bucketsConfig *bucket.Config,
	secretStoresConfig *secretstores.Config,
) (map[string]*smodel.Application, error) {
	apps := make(map[string]*smodel.Application)

	for name, bucketConfig := range bucketsConfig.Scaleway {
		if bucketConfig == nil {
			bucketConfig = &bucket.BucketConfig{}
		}
		vaultPath := defaults.GetOrDefault(bucketConfig.VaultPath, name)

		bucketID, errBucket := resolveBucketID(ctx, name, bucketConfig)
		if errBucket != nil {
			return nil, errBucket
		}

		app, errApp := createApplication(ctx, name, vaultPath, bucketID, scalewayConfig, secretStoresConfig)
		if errApp != nil {
			return nil, errApp
		}
		apps[name] = app
	}

	return apps, nil
}

// resolveBucketID resolves the bucket ID for the given bucket configuration, creating a default bucket if requested.
// ctx: Pulumi context.
// name: The name of the bucket.
// bucketConfig: Configuration for the bucket.
func resolveBucketID(
	ctx *pulumi.Context,
	name string,
	bucketConfig *bucket.BucketConfig,
) (pulumi.StringOutput, error) {
	isDefault := defaults.GetOrDefault(bucketConfig.DefaultBucket, false)
	isMain := defaults.GetOrDefault(bucketConfig.MainBucket, false)
	isBackup := defaults.GetOrDefault(bucketConfig.BackupBucket, false)

	selected := 0
	for _, flag := range []bool{isDefault, isMain, isBackup} {
		if flag {
			selected++
		}
	}
	if selected > 1 {
		errFlags := fmt.Errorf("bucket %q sets more than one of defaultBucket, mainBucket and backupBucket", name)
		log.Error().Err(errFlags).Msg("[buckets][scaleway] invalid bucket configuration")
		return pulumi.StringOutput{}, errFlags
	}

	switch {
	case isDefault:
		return createDefaultBucket(ctx, name, bucketConfig)
	case isMain:
		return pulumi.String(config.BucketID).ToStringOutput(), nil
	case isBackup:
		return pulumi.String(config.BackupBucketID).ToStringOutput(), nil
	default:
		return pulumi.String(name).ToStringOutput(), nil
	}
}

// createDefaultBucket creates a default Scaleway bucket.
// ctx: Pulumi context.
// name: The name of the bucket.
// bucketConfig: Configuration for the bucket.
func createDefaultBucket(
	ctx *pulumi.Context,
	name string,
	bucketConfig *bucket.BucketConfig,
) (pulumi.StringOutput, error) {
	bucketName := fmt.Sprintf(
		"%s-cluster-%s-%s",
		config.GlobalName,
		config.Environment,
		defaults.GetOrDefault(bucketConfig.DefaultName, name),
	)

	var cors *sbucket.CreateCorsOptions
	if bucketConfig.CORS != nil {
		cors = &sbucket.CreateCorsOptions{
			MaxAgeSeconds:  bucketConfig.CORS.MaxAgeSeconds,
			Method:         bucketConfig.CORS.Method,
			Origin:         bucketConfig.CORS.Origin,
			ResponseHeader: bucketConfig.CORS.ResponseHeader,
		}
	}

	b, err := sbucket.Create(ctx, bucketName, &sbucket.CreateOptions{
		Location: pulumi.String(config.ScalewayDefaultRegion),
		CORS:     cors,
		Labels:   config.CommonLabels(),
	})
	if err != nil {
		log.Error().Err(err).Msgf("[buckets][scaleway] failed to create bucket for %s", bucketName)
		return pulumi.StringOutput{}, err
	}

	return b.Name, nil
}
