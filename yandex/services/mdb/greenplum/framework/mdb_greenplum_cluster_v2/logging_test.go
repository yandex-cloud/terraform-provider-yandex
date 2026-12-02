package mdb_greenplum_cluster_v2

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/greenplum/v1"
	"google.golang.org/protobuf/proto"
)

func TestGreenplumLoggingFolderRoundTrip(t *testing.T) {
	ctx := context.Background()
	logging := &greenplum.LoggingConfig{
		Enabled:              true,
		Destination:          &greenplum.LoggingConfig_FolderId{FolderId: "folder-id"},
		CommandCenterEnabled: true,
		GreenplumEnabled:     true,
		PoolerEnabled:        true,
	}
	var diags diag.Diagnostics
	flattened := flattenYandexMdbGreenplumClusterV2Logging(ctx, logging, &diags)
	require.False(t, diags.HasError(), "%v", diags)
	expanded := expandYandexMdbGreenplumClusterV2Logging(ctx, flattened, &diags)
	require.False(t, diags.HasError(), "%v", diags)
	require.True(t, proto.Equal(logging, expanded))
}
