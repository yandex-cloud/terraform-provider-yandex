package pluginsdk_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	svc_iam "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/pluginsdk"
)

func TestAPIKeyScopePlan(t *testing.T) {
	r := svc_iam.ResourceYandexIAMServiceAccountAPIKey()
	const scope = "yc.postbox.send"
	const other = "yc.ydb.topics.manage"
	for _, tt := range []struct {
		name    string
		config  map[string]interface{}
		changed string
	}{
		{"legacy scope", map[string]interface{}{"scope": scope}, ""},
		{"single scope after refresh or migration", map[string]interface{}{"scopes": []interface{}{scope}}, ""},
		{"replace scope", map[string]interface{}{"scopes": []interface{}{other}}, "scopes.0"},
		{"add scope", map[string]interface{}{"scopes": []interface{}{scope, other}}, "scopes.1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// IAM returns both attributes for a single scope, regardless of the original config.
			state := &terraform.InstanceState{
				ID: "key",
				Attributes: map[string]string{
					"service_account_id": "sa",
					"scope":              scope,
					"scopes.#":           "1",
					"scopes.0":           scope,
				},
			}
			tt.config["service_account_id"] = "sa"
			diff, err := r.Diff(context.Background(), state, terraform.NewResourceConfigRaw(tt.config), nil)
			if err != nil {
				t.Fatal(err)
			}
			if tt.changed == "" {
				if diff != nil && !diff.Empty() {
					t.Fatalf("expected empty plan, got %v", diff.Attributes)
				}
				return
			}
			if diff == nil || diff.RequiresNew() || diff.Attributes["scope"] != nil {
				t.Fatalf("expected in-place scopes change without legacy scope diff, got %#v", diff)
			}
			if change := diff.Attributes[tt.changed]; change == nil || change.New != other {
				t.Fatalf("expected %s to change to %q, got %+v", tt.changed, other, change)
			}
		})
	}
}

func TestPreserveStringSliceOrder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		preferred []string
		actual    []string
		want      []string
	}{
		{
			name:      "same values in different order",
			preferred: []string{"yc.ydb.topics.manage", "yc.ydb.tables.manage", "yc.postbox.send"},
			actual:    []string{"yc.postbox.send", "yc.ydb.tables.manage", "yc.ydb.topics.manage"},
			want:      []string{"yc.ydb.topics.manage", "yc.ydb.tables.manage", "yc.postbox.send"},
		},
		{
			name:      "API values changed",
			preferred: []string{"first", "second"},
			actual:    []string{"first", "third"},
			want:      []string{"first", "third"},
		},
		{
			name:      "duplicate counts differ",
			preferred: []string{"first", "first"},
			actual:    []string{"first", "second"},
			want:      []string{"first", "second"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := svc_iam.PreserveStringSliceOrder(tt.preferred, tt.actual); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("preserveStringSliceOrder() = %v, want %v", got, tt.want)
			}
		})
	}
}
