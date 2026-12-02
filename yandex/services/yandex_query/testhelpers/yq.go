package testhelpers

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	yqprovider "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/yandex_query/providerconfig"
	"github.com/ydb-platform/ydb-go-genproto/draft/protos/Ydb_FederatedQuery"
)

func testGetYQConnectionByID(config *config.Config, connectionId string) (*Ydb_FederatedQuery.DescribeConnectionResult, error) {
	req := &Ydb_FederatedQuery.DescribeConnectionRequest{
		ConnectionId: connectionId,
	}

	return yqprovider.FrameworkSDK(config).Client().DescribeConnection(context.Background(), req)
}

func TestAccYQConnectionExists(getConfig func() config.Config, connectionName string, connectionResourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		prs, ok := s.RootModule().Resources[connectionResourceName]
		if !ok {
			return fmt.Errorf("not found: %s, r: %v", connectionResourceName, s.RootModule().Resources)
		}
		if prs.Primary.ID == "" {
			return fmt.Errorf("no ID for connection is set")
		}

		config := getConfig()
		response, err := testGetYQConnectionByID(&config, prs.Primary.ID)
		if err != nil {
			return err
		}

		actualConnectionName := response.Connection.Content.Name
		if actualConnectionName != connectionName {
			return fmt.Errorf("invalid connection name %s, expected %s", actualConnectionName, connectionName)
		}

		return nil
	}
}

func TestYandexYQAllConnectionsDestroyed(getConfig func() config.Config, s *terraform.State, resourceType string) error {
	config := getConfig()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != resourceType {
			continue
		}

		response, err := testGetYQConnectionByID(&config, rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("connection with id %s still exists, resource type %s, details: %v", rs.Primary.ID, resourceType, response)
		}
	}

	return nil
}

func testGetYQBindingByID(config *config.Config, bindingId string) (*Ydb_FederatedQuery.DescribeBindingResult, error) {
	req := &Ydb_FederatedQuery.DescribeBindingRequest{
		BindingId: bindingId,
	}

	return yqprovider.FrameworkSDK(config).Client().DescribeBinding(context.Background(), req)
}

func TestAccYQBindingExists(getConfig func() config.Config, bindingName string, bindingResourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		prs, ok := s.RootModule().Resources[bindingResourceName]
		if !ok {
			return fmt.Errorf("not found: %s, r: %v", bindingResourceName, s.RootModule().Resources)
		}
		if prs.Primary.ID == "" {
			return fmt.Errorf("no ID for binding is set")
		}

		config := getConfig()
		response, err := testGetYQBindingByID(&config, prs.Primary.ID)
		if err != nil {
			return err
		}

		actualBindingName := response.Binding.Content.Name
		if actualBindingName != bindingName {
			return fmt.Errorf("invalid binding name %s, expected %s", actualBindingName, bindingName)
		}

		return nil
	}
}

func TestYandexYQAllBindingsDestroyed(getConfig func() config.Config, s *terraform.State, resourceType string) error {
	config := getConfig()
	for _, rs := range s.RootModule().Resources {
		if rs.Type != resourceType {
			continue
		}

		response, err := testGetYQBindingByID(&config, rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("binding with id %s still exists, resource type %s, details: %v", rs.Primary.ID, resourceType, response)
		}
	}

	return nil
}

func SweepAllConnections(conf *config.Config, t Ydb_FederatedQuery.ConnectionSetting_ConnectionType) error {
	if yqprovider.FrameworkSDK(conf) == nil {
		return fmt.Errorf("YQ SDK is not initialized")
	}

	protoReq := &Ydb_FederatedQuery.ListConnectionsRequest{
		Filter: &Ydb_FederatedQuery.ListConnectionsRequest_Filter{
			ConnectionType: t,
		},
		Limit: 100,
	}

	ctx := context.Background()

	for {
		resp, err := yqprovider.FrameworkSDK(conf).Client().ListConnections(ctx, protoReq)
		if err != nil {
			return fmt.Errorf("error getting connections: %w", err)
		}

		for _, c := range resp.Connection {
			id := c.Meta.Id
			err := yqprovider.FrameworkSDK(conf).Client().DeleteConnection(ctx, &Ydb_FederatedQuery.DeleteConnectionRequest{
				ConnectionId: id,
			})

			if err != nil {
				return err
			}
		}
		if len(resp.NextPageToken) == 0 {
			break
		}

		protoReq.PageToken = resp.NextPageToken
	}

	return nil
}

func SweepAllBindings(conf *config.Config, t Ydb_FederatedQuery.BindingSetting_BindingType) error {
	if yqprovider.FrameworkSDK(conf) == nil {
		return fmt.Errorf("YQ SDK is not initialized")
	}

	protoReq := &Ydb_FederatedQuery.ListBindingsRequest{
		Limit: 100,
	}

	ctx := context.Background()

	for {
		resp, err := yqprovider.FrameworkSDK(conf).Client().ListBindings(ctx, protoReq)
		if err != nil {
			return fmt.Errorf("error getting bindings: %w", err)
		}

		for _, c := range resp.Binding {
			if c.Type != t {
				continue
			}

			id := c.Meta.Id
			err := yqprovider.FrameworkSDK(conf).Client().DeleteBinding(ctx, &Ydb_FederatedQuery.DeleteBindingRequest{
				BindingId: id,
			})

			if err != nil {
				return err
			}
		}
		if len(resp.NextPageToken) == 0 {
			break
		}

		protoReq.PageToken = resp.NextPageToken
	}

	return nil
}
