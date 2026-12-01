package spark_cluster

import (
	"context"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/type/dayofweek"
	"google.golang.org/protobuf/proto"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon/maintenance"
)

func TestMaintenanceWindowsRequests(t *testing.T) {
	ctx := context.Background()
	state, plan := testClusterModel(ctx, false), testClusterModel(ctx, false)
	slot := types.ObjectValueMust(maintenance.SlotAttrTypes, map[string]attr.Value{
		"day": types.StringValue("SUN"), "start_time": types.StringValue("23:30:00"),
		"duration": types.StringValue("90m"), "allow_temporary_unavailability": types.BoolValue(true),
	})
	plan.MaintenanceWindows = types.ObjectValueMust(maintenance.AttrTypes, map[string]attr.Value{
		"type": types.StringValue("WEEKLY"),
		"slot": types.SetValueMust(types.ObjectType{AttrTypes: maintenance.SlotAttrTypes}, []attr.Value{slot}),
	})
	create, diags := BuildCreateClusterRequest(ctx, plan, &config.State{FolderID: types.StringValue("folder")})
	require.False(t, diags.HasError(), "%v", diags)
	require.Nil(t, create.GetMaintenanceWindow())
	slots := create.GetMaintenanceWindows().GetWeeklyMaintenanceSchedule().GetSlots()
	require.Len(t, slots, 1)
	require.Equal(t, int32(30), slots[0].GetStartTime().GetMinutes())
	update, diags := BuildUpdateClusterRequest(ctx, state, plan)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, []string{"maintenance_windows"}, update.GetUpdateMask().GetPaths())
	require.True(t, proto.Equal(create.GetMaintenanceWindows(), update.GetMaintenanceWindows()))
}

func TestLegacyMaintenanceWindowRequests(t *testing.T) {
	ctx := context.Background()
	state, plan := testClusterModel(ctx, false), testClusterModel(ctx, false)
	plan.MaintenanceWindow = NewMaintenanceWindowValueMust(MaintenanceWindowValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"type": types.StringValue("WEEKLY"), "day": types.StringValue("SUN"), "hour": types.Int64Value(24),
	})
	create, diags := BuildCreateClusterRequest(ctx, plan, &config.State{FolderID: types.StringValue("folder")})
	require.False(t, diags.HasError(), "%v", diags)
	require.Nil(t, create.GetMaintenanceWindow())
	slots := create.GetMaintenanceWindows().GetWeeklyMaintenanceSchedule().GetSlots()
	require.Len(t, slots, 1)
	require.Equal(t, dayofweek.DayOfWeek_SUNDAY, slots[0].GetDay())
	require.Equal(t, int32(23), slots[0].GetStartTime().GetHours())
	require.Equal(t, time.Hour, slots[0].GetDuration().AsDuration())
	require.True(t, slots[0].GetAllowTemporaryUnavailability())
	update, diags := BuildUpdateClusterRequest(ctx, state, plan)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, []string{"maintenance_windows"}, update.GetUpdateMask().GetPaths())
	require.Nil(t, update.GetMaintenanceWindow())
	require.True(t, proto.Equal(create.GetMaintenanceWindows(), update.GetMaintenanceWindows()))
}
