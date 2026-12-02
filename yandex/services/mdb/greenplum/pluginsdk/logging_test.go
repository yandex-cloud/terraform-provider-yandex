package pluginsdk

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/greenplum/v1"
	"google.golang.org/protobuf/proto"
)

func TestGreenplumLoggingFolderRoundTrip(t *testing.T) {
	logging := &greenplum.LoggingConfig{
		Enabled:              true,
		Destination:          &greenplum.LoggingConfig_FolderId{FolderId: "folder-id"},
		CommandCenterEnabled: true,
		GreenplumEnabled:     true,
		PoolerEnabled:        true,
	}
	flattened := flattenGreenplumLogging(logging)
	for _, r := range []*schema.Resource{ResourceYandexMDBGreenplumCluster(), DataSourceYandexMDBGreenplumCluster()} {
		d := schema.TestResourceDataRaw(t, r.Schema, nil)
		require.NoError(t, d.Set("logging", flattened))
		require.True(t, proto.Equal(logging, expandGreenplumLogging(d)))
	}
}
