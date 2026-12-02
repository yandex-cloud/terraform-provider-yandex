package testhelpers

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	yandex_framework "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/yandex_query/testhelpers"
	"github.com/ydb-platform/ydb-go-genproto/draft/protos/Ydb_FederatedQuery"
)

func yqConfig() config.Config {
	c := AccProvider.(*yandex_framework.Provider).GetConfig()
	return *c.CoreConfig()
}

// Deprecated: use yandex/services/yandex_query/testhelpers.TestAccYQConnectionExists.
func TestAccYQConnectionExists(connectionName, connectionResourceName string) resource.TestCheckFunc {
	return service.TestAccYQConnectionExists(yqConfig, connectionName, connectionResourceName)
}

// Deprecated: use yandex/services/yandex_query/testhelpers.TestYandexYQAllConnectionsDestroyed.
func TestYandexYQAllConnectionsDestroyed(s *terraform.State, resourceType string) error {
	return service.TestYandexYQAllConnectionsDestroyed(yqConfig, s, resourceType)
}

// Deprecated: use yandex/services/yandex_query/testhelpers.TestAccYQBindingExists.
func TestAccYQBindingExists(bindingName, bindingResourceName string) resource.TestCheckFunc {
	return service.TestAccYQBindingExists(yqConfig, bindingName, bindingResourceName)
}

// Deprecated: use yandex/services/yandex_query/testhelpers.TestYandexYQAllBindingsDestroyed.
func TestYandexYQAllBindingsDestroyed(s *terraform.State, resourceType string) error {
	return service.TestYandexYQAllBindingsDestroyed(yqConfig, s, resourceType)
}

// Deprecated: use yandex/services/yandex_query/testhelpers.SweepAllConnections.
func SweepAllConnections(t Ydb_FederatedQuery.ConnectionSetting_ConnectionType) error {
	conf, err := ConfigForSweepers()
	if err != nil {
		return fmt.Errorf("error getting client: %w", err)
	}
	return service.SweepAllConnections(conf.CoreConfig(), t)
}

// Deprecated: use yandex/services/yandex_query/testhelpers.SweepAllBindings.
func SweepAllBindings(t Ydb_FederatedQuery.BindingSetting_BindingType) error {
	conf, err := ConfigForSweepers()
	if err != nil {
		return fmt.Errorf("error getting client: %w", err)
	}
	return service.SweepAllBindings(conf.CoreConfig(), t)
}
