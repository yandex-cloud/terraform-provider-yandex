package acceptance

import (
	"context"
	"fmt"
	"math/rand"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"

	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
	postgresqlsdk "github.com/yandex-cloud/go-sdk/v2/services/mdb/postgresql/v1"
	iam "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/testhelpers"
)

const (
	pgIAMBindingResourceType = pgResourceType + "_iam_binding"
	pgIAMBindingResourceFoo  = pgIAMBindingResourceType + ".foo"
	pgIAMBindingResourceBar  = pgIAMBindingResourceType + ".bar"

	pgIAMClusterName = "tf-postgresql-cluster-access-bindings"
	pgIAMClusterDesc = "PostgreSQL Cluster Terraform Test AccessBindings"

	pgIAMRoleViewer = "managed-postgresql.viewer"
	pgIAMRoleEditor = "managed-postgresql.editor"
)

func TestAccMDBPostgreSQLClusterIamBinding_basic(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()
	var (
		cluster     postgresql.Cluster
		clusterDesc = pgIAMClusterDesc + " Basic"
		clusterName = acctest.RandomWithPrefix(pgIAMClusterName)
		ctx         = context.Background()
		environment = "PRESTABLE"
		version     = postgresql_versions[rand.Intn(len(postgresql_versions))]

		role   = pgIAMRoleViewer
		userID = "system:allAuthenticatedUsers"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccMDBPostgreSQLClusterIamBindingConfig(
					role, userID, clusterName, clusterDesc, environment, version, 10, false,
				),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(pgResourceFoo, &cluster, 1),
					iam.TestAccCheckIamBindingEqualsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return postgresqlsdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, role, []string{userID}),
				),
			},
			iam.IAMBindingImportTestStep(pgIAMBindingResourceFoo, &cluster, role, "cluster_id"),
		},
	})
}

func TestAccMDBPostgreSQLClusterIamBinding_multiple(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()
	var (
		cluster     postgresql.Cluster
		clusterDesc = pgIAMClusterDesc + " AddAndRemove"
		clusterName = acctest.RandomWithPrefix(pgIAMClusterName)
		ctx         = context.Background()
		environment = "PRESTABLE"
		version     = postgresql_versions[rand.Intn(len(postgresql_versions))]

		roleFoo = pgIAMRoleViewer
		roleBar = pgIAMRoleEditor
		userID  = "system:allAuthenticatedUsers"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			// Prepare data source
			{
				Config: testAccMDBPGClusterConfigMain(
					clusterName, clusterDesc, environment, version, 10, false,
				),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBPGClusterExists(pgResourceFoo, &cluster, 1),
					iam.TestAccCheckIamBindingEmpty(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return postgresqlsdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, roleFoo),
				),
			},
			// Apply One IAM binding
			{
				Config: testAccMDBPostgreSQLClusterIamBindingConfig(
					roleFoo, userID, clusterName, clusterDesc, environment, version, 10, false,
				),
				Check: resource.ComposeTestCheckFunc(
					iam.TestAccCheckIamBindingEqualsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return postgresqlsdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, roleFoo, []string{userID}),
				),
			},
			iam.IAMBindingImportTestStep(pgIAMBindingResourceFoo, &cluster, roleFoo, "cluster_id"),
			// Apply Two IAM bindings
			{
				Config: testAccMDBPostgreSQLClusterIamBindingMultipleConfig(
					roleFoo, roleBar, userID, clusterName, clusterDesc, environment, version, 10, false,
				),
				Check: resource.ComposeTestCheckFunc(
					iam.TestAccCheckIamBindingEqualsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return postgresqlsdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, roleFoo, []string{userID}),
					iam.TestAccCheckIamBindingEqualsMembers(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return postgresqlsdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, roleBar, []string{userID}),
				),
			},
			iam.IAMBindingImportTestStep(pgIAMBindingResourceFoo, &cluster, roleFoo, "cluster_id"),
			iam.IAMBindingImportTestStep(pgIAMBindingResourceBar, &cluster, roleBar, "cluster_id"),
			// Remove all IAM bindings
			{
				Config: testAccMDBPGClusterConfigMain(
					clusterName, clusterDesc, environment, version, 10, false,
				),
				Check: resource.ComposeTestCheckFunc(
					iam.TestAccCheckIamBindingEmpty(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return postgresqlsdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, roleFoo),
					iam.TestAccCheckIamBindingEmpty(ctx, func() (iam.BindingsGetter, error) {
						cfg, configErr := acceptance.PluginSDKConfig(t)
						if configErr != nil {
							return nil, configErr
						}

						return postgresqlsdk.NewClusterClient(cfg.SDK), nil
					}, &cluster, roleBar),
				),
			},
		},
	})
}

func testAccMDBPostgreSQLClusterIamBindingConfig(role, userID, name, desc, environment, version string, diskSize int32, deletionProtection bool) string {
	mainConfig := testAccMDBPGClusterConfigMain(
		name, desc, environment, version, diskSize, deletionProtection,
	)
	return fmt.Sprintf(`
resource "%s" "foo" {
  cluster_id = %s.id
  role        = "%s"
  members     = ["%s"]
}
`, pgIAMBindingResourceType, pgResourceFoo, role, userID) + mainConfig
}

func testAccMDBPostgreSQLClusterIamBindingMultipleConfig(roleFoo, roleBar, userID, name, desc, environment, version string, diskSize int32, deletionProtection bool) string {
	mainConfig := testAccMDBPGClusterConfigMain(
		name, desc, environment, version, diskSize, deletionProtection,
	)
	return fmt.Sprintf(`
resource "%s" "foo" {
  cluster_id = %s.id
  role        = "%s"
  members     = ["%s"]
}

resource "%s" "bar" {
  cluster_id = %s.id
  role        = "%s"
  members     = ["%s"]
}
`,
		pgIAMBindingResourceType, pgResourceFoo, roleFoo, userID,
		pgIAMBindingResourceType, pgResourceFoo, roleBar, userID,
	) + mainConfig
}
