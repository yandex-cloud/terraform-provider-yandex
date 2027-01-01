package kubernetes_marketplace_helm_release

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
	marketplace "github.com/yandex-cloud/go-genproto/yandex/cloud/k8s/marketplace/v1"
)

func TestUserValuesFromPlan(t *testing.T) {
	tests := map[string]struct {
		plan   helmReleaseResourceModel
		values []*marketplace.ValueWithKey
	}{
		"as keys": {
			plan: helmReleaseResourceModel{
				Name:      types.StringValue("app-a"),
				Namespace: types.StringValue("ns-a"),
			},
			values: []*marketplace.ValueWithKey{
				{
					Key: nameValue,
					Value: &marketplace.Value{
						Value: &marketplace.Value_TypedValue{
							TypedValue: "app-a",
						},
					},
				},
				{
					Key: namespaceValue,
					Value: &marketplace.Value{
						Value: &marketplace.Value_TypedValue{
							TypedValue: "ns-a",
						},
					},
				},
			},
		},
		"as values": {
			plan: helmReleaseResourceModel{
				UserValues: types.MapValueMust(
					types.StringType,
					map[string]attr.Value{
						"applicationName": types.StringValue("app-b"),
						"namespace":       types.StringValue("ns-b"),
					},
				),
			},
			values: []*marketplace.ValueWithKey{
				{
					Key: nameValue,
					Value: &marketplace.Value{
						Value: &marketplace.Value_TypedValue{
							TypedValue: "app-b",
						},
					},
				},
				{
					Key: namespaceValue,
					Value: &marketplace.Value{
						Value: &marketplace.Value_TypedValue{
							TypedValue: "ns-b",
						},
					},
				},
			},
		},
		"override": {
			plan: helmReleaseResourceModel{
				Name:      types.StringValue("app-a"),
				Namespace: types.StringValue("ns-a"),
				UserValues: types.MapValueMust(
					types.StringType,
					map[string]attr.Value{
						"applicationName": types.StringValue("app-b"),
					},
				),
			},
			values: []*marketplace.ValueWithKey{
				{
					Key: nameValue,
					Value: &marketplace.Value{
						Value: &marketplace.Value_TypedValue{
							TypedValue: "app-b",
						},
					},
				},
				{
					Key: namespaceValue,
					Value: &marketplace.Value{
						Value: &marketplace.Value_TypedValue{
							TypedValue: "ns-a",
						},
					},
				},
			},
		},
	}

	ctx := context.Background()

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			values, diags := userValuesFromPlan(ctx, tc.plan)
			require.Empty(t, diags)
			require.Equal(t, tc.values, values)
		})
	}
}

func TestUserValuesFromPlanInvalidValueDiagnostic(t *testing.T) {
	plan := helmReleaseResourceModel{
		UserValues: types.MapValueMust(types.StringType, map[string]attr.Value{
			"example-key": types.StringNull(),
		}),
	}
	values, diags := userValuesFromPlan(context.Background(), plan)
	want := diag.NewAttributeErrorDiagnostic(
		path.Root("user_values"),
		"Invalid Helm values",
		"Each user_values entry must contain a known, non-null string.",
	)
	if values != nil || len(diags) != 1 || !want.Equal(diags[0]) {
		t.Fatalf("expected only an attribute-level diagnostic, got values %v and diagnostics %v", values, diags)
	}
}
