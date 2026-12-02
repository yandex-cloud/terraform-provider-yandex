package registration_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	testresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	provider "github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/cic/framework/yandex_cic_private_connection"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/cic/framework/yandex_cic_public_connection"
)

func TestMain(m *testing.M) {
	testresource.TestMain(m)
}

func TestCICResourceRegistration(t *testing.T) {
	ctx := context.Background()
	original := []func() resource.Resource{yandex_cic_private_connection.NewResource}
	registered := (&provider.Provider{}).Resources(ctx)
	actual := registered
	changed := 0
	for _, actualFactory := range actual {

		var metadata resource.MetadataResponse
		actualFactory().Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "yandex"}, &metadata)
		if metadata.TypeName != "yandex_cic_private_connection" {
			continue
		}
		factory := original[0]
		changed++
		if reflect.ValueOf(actualFactory).Pointer() != reflect.ValueOf(yandex_cic_private_connection.NewResourceWithMaskedLogging).Pointer() {
			t.Fatal("CIC resource is not using masked logging")
		}
		r := actualFactory()
		if _, ok := r.(resource.ResourceWithConfigure); !ok {
			t.Error("CIC resource lost Configure")
		}
		if _, ok := r.(resource.ResourceWithImportState); !ok {
			t.Error("CIC resource lost ImportState")
		}
		if _, ok := r.(resource.ResourceWithModifyPlan); !ok {
			t.Error("CIC resource lost ModifyPlan")
		}
		var before, after resource.SchemaResponse
		factory().Schema(ctx, resource.SchemaRequest{}, &before)
		r.Schema(ctx, resource.SchemaRequest{}, &after)
		if !reflect.DeepEqual(before, after) {
			t.Error("CIC resource schema changed")
		}
	}
	if changed != 1 {
		t.Fatalf("CIC resources = %d, want 1", changed)
	}
}

func TestCICDataSourceRegistration(t *testing.T) {
	ctx := context.Background()
	original := []func() datasource.DataSource{yandex_cic_private_connection.NewDataSource, yandex_cic_public_connection.NewDataSource}
	registered := (&provider.Provider{}).DataSources(ctx)
	actual := registered
	expected := map[string]func() datasource.DataSource{
		"yandex_cic_private_connection": yandex_cic_private_connection.NewDataSourceWithMaskedLogging,
		"yandex_cic_public_connection":  yandex_cic_public_connection.NewDataSourceWithMaskedLogging,
	}
	changed := 0
	for _, actualFactory := range actual {

		var metadata datasource.MetadataResponse
		actualFactory().Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "yandex"}, &metadata)
		masked, ok := expected[metadata.TypeName]
		if !ok {
			continue
		}
		var factory func() datasource.DataSource
		for _, candidate := range original {
			var baseline datasource.MetadataResponse
			candidate().Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "yandex"}, &baseline)
			if baseline.TypeName == metadata.TypeName {
				factory = candidate
				break
			}
		}
		changed++
		if reflect.ValueOf(actualFactory).Pointer() != reflect.ValueOf(masked).Pointer() {
			t.Fatalf("%s is not using masked logging", metadata.TypeName)
		}
		if _, ok := actualFactory().(datasource.DataSourceWithConfigure); !ok {
			t.Errorf("%s lost Configure", metadata.TypeName)
		}
		var before, after datasource.SchemaResponse
		factory().Schema(ctx, datasource.SchemaRequest{}, &before)
		actualFactory().Schema(ctx, datasource.SchemaRequest{}, &after)
		if !reflect.DeepEqual(before, after) {
			t.Errorf("%s schema changed", metadata.TypeName)
		}
	}
	if changed != len(expected) {
		t.Fatalf("masked data sources = %d, want %d", changed, len(expected))
	}
}
