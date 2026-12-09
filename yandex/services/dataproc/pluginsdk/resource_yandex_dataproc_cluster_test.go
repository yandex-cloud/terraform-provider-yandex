package pluginsdk

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/dataproc/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

func TestDataprocClusterLegacyLogGroupSchema(t *testing.T) {
	resourceField := ResourceYandexDataprocCluster().Schema["log_group_id"]
	require.NotEmpty(t, resourceField.Deprecated)
	require.True(t, resourceField.Optional)
	require.False(t, resourceField.Computed)
	dataSourceField := DataSourceYandexDataprocCluster().Schema["log_group_id"]
	require.NotEmpty(t, dataSourceField.Deprecated)
	require.True(t, dataSourceField.Computed)
	require.False(t, dataSourceField.Optional)
}

func TestDataprocClusterLoggingUpdate(t *testing.T) {
	resource := ResourceYandexDataprocCluster()
	config := func(group string, properties map[string]string) map[string]interface{} {
		hadoop := map[string]interface{}{}
		if properties != nil {
			values := make(map[string]interface{}, len(properties))
			for key, value := range properties {
				values[key] = value
			}
			hadoop["properties"] = values
		}
		return map[string]interface{}{
			"log_group_id": group,
			"cluster_config": []interface{}{map[string]interface{}{
				"hadoop": []interface{}{hadoop},
			}},
		}
	}

	unrelated := map[string]string{"hdfs:dfs.replication": "2"}
	disabled := map[string]string{"hdfs:dfs.replication": "2", "dataproc:disable_logging": "true"}
	for _, tc := range []struct {
		name     string
		previous map[string]string
		next     map[string]string
		noUpdate bool
	}{
		{"change only legacy log group", unrelated, unrelated, true},
		{"disable delivery", unrelated, disabled, false},
		{"remove override, preserve other settings", disabled, unrelated, false},
		{"clear last override", map[string]string{"dataproc:logging_min_level": "WARN"}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := schema.TestResourceDataRaw(t, resource.Schema, config("old-group", tc.previous))
			before.SetId("cluster-id")
			state := before.State()
			next := terraform.NewResourceConfigRaw(config("new-group", tc.next))
			diff, err := resource.Diff(t.Context(), state, next, nil)
			require.NoError(t, err)
			data, err := schema.InternalMap(resource.Schema).Data(state, diff)
			require.NoError(t, err)

			req, err := getDataprocClusterUpdateRequest(data)
			require.NoError(t, err)
			if tc.noUpdate {
				require.Nil(t, req)
				return
			}
			want := &dataproc.UpdateClusterRequest{
				ClusterId:  "cluster-id",
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"config_spec.hadoop.properties"}},
				ConfigSpec: &dataproc.UpdateClusterConfigSpec{
					Hadoop: &dataproc.HadoopConfig{Properties: tc.next},
				},
			}
			require.Truef(t, proto.Equal(want, req), "want %v, got %v", want, req)
		})
	}
}
