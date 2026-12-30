package acceptance

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/kafka/v1"
	kafkasdk "github.com/yandex-cloud/go-sdk/v2/services/mdb/kafka/v1"
	iam "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/testhelpers"
)

const (
	kafkaIAMBindingResourceType = kfResourceType + "_iam_binding"
	kafkaIAMBindingResourceFoo  = kafkaIAMBindingResourceType + ".foo"
	kafkaIAMBindingResourceBar  = kafkaIAMBindingResourceType + ".bar"

	kafkaIAMClusterName = "tf-kafka-cluster-access-bindings"
	kafkaIAMClusterDesc = "Kafka Cluster Terraform Test AccessBindings"

	kafkaIAMRoleViewer = "managed-kafka.viewer"
	kafkaIAMRoleEditor = "managed-kafka.editor"
)

func TestAccMDBKafkaClusterIamBinding_basic(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var (
		cluster     kafka.Cluster
		clusterName = acctest.RandomWithPrefix(kafkaIAMClusterName)
		clusterDesc = kafkaIAMClusterDesc + " Basic"
		environment = "PRESTABLE"
		ctx         = context.Background()

		role   = kafkaIAMRoleViewer
		userID = "system:allAuthenticatedUsers"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccMDBKafkaClusterIamBindingConfig(role, userID, clusterName, clusterDesc, environment),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBKafkaClusterExists(kfResourceFoo, &cluster, 1),
					iam.TestAccCheckIamBindingEqualsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return kafkasdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, role, []string{userID}),
				),
			},
			iam.IAMBindingImportTestStep(kafkaIAMBindingResourceFoo, &cluster, role, "cluster_id"),
		},
	})
}

func TestAccMDBKafkaClusterIamBinding_multiple(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var (
		cluster     kafka.Cluster
		clusterName = acctest.RandomWithPrefix(kafkaIAMClusterName)
		clusterDesc = kafkaIAMClusterDesc + " AddAndRemove"
		environment = "PRESTABLE"
		ctx         = context.Background()

		roleFoo = kafkaIAMRoleViewer
		roleBar = kafkaIAMRoleEditor
		userID  = "system:allAuthenticatedUsers"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			// Prepare cluster without IAM
			{
				Config: testAccMDBKafkaClusterConfigMain(clusterName, clusterDesc, environment),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBKafkaClusterExists(kfResourceFoo, &cluster, 1),
					iam.TestAccCheckIamBindingEmpty(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return kafkasdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, roleFoo),
				),
			},
			// Apply one IAM binding
			{
				Config: testAccMDBKafkaClusterIamBindingConfig(roleFoo, userID, clusterName, clusterDesc, environment),
				Check: resource.ComposeTestCheckFunc(
					iam.TestAccCheckIamBindingEqualsMembers(
						ctx,
						func() (iam.BindingsGetter, error) {
							cfg, configErr := acceptance.PluginSDKConfig(t)
							if configErr != nil {
								return nil, configErr
							}

							return kafkasdk.NewClusterClient(cfg.SDK), nil
						},
						&cluster,
						roleFoo,
						[]string{userID},
					),
				),
			},
			iam.IAMBindingImportTestStep(kafkaIAMBindingResourceFoo, &cluster, roleFoo, "cluster_id"),
			// Apply two IAM bindings
			{
				Config: testAccMDBKafkaClusterIamBindingMultipleConfig(roleFoo, roleBar, userID, clusterName, clusterDesc, environment),
				Check: resource.ComposeTestCheckFunc(
					iam.TestAccCheckIamBindingEqualsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return kafkasdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, roleFoo, []string{userID}),
					iam.TestAccCheckIamBindingEqualsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return kafkasdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, roleBar, []string{userID}),
				),
			},
			iam.IAMBindingImportTestStep(kafkaIAMBindingResourceFoo, &cluster, roleFoo, "cluster_id"),
			iam.IAMBindingImportTestStep(kafkaIAMBindingResourceBar, &cluster, roleBar, "cluster_id"),
			// Remove all IAM bindings
			{
				Config: testAccMDBKafkaClusterConfigMain(clusterName, clusterDesc, environment),
				Check: resource.ComposeTestCheckFunc(
					iam.TestAccCheckIamBindingEmpty(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return kafkasdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, roleFoo),
					iam.TestAccCheckIamBindingEmpty(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return kafkasdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, roleBar),
				),
			},
		},
	})
}

func testAccMDBKafkaClusterIamBindingConfig(role, userID, name, desc, environment string) string {
	mainConfig := testAccMDBKafkaClusterConfigMain(name, desc, environment)

	return fmt.Sprintf(`
resource "%s" "foo" {
  cluster_id = %s.id
  role       = "%s"
  members    = ["%s"]
}
`, kafkaIAMBindingResourceType, kfResourceFoo, role, userID) + mainConfig
}

func testAccMDBKafkaClusterIamBindingMultipleConfig(roleFoo, roleBar, userID, name, desc, environment string) string {
	mainConfig := testAccMDBKafkaClusterConfigMain(name, desc, environment)

	return fmt.Sprintf(`
resource "%s" "foo" {
  cluster_id = %s.id
  role       = "%s"
  members    = ["%s"]
}

resource "%s" "bar" {
  cluster_id = %s.id
  role       = "%s"
  members    = ["%s"]
}
`,
		kafkaIAMBindingResourceType, kfResourceFoo, roleFoo, userID,
		kafkaIAMBindingResourceType, kfResourceFoo, roleBar, userID,
	) + mainConfig
}
