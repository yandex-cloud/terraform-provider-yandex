package mdbcommon

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
)

func GetUserConfig(ctx context.Context, c interface{}, confAttrName string, diags *diag.Diagnostics) interface{} {
	return service.GetUserConfig(ctx, c, confAttrName, diags)
}

func IsAttrZeroValue(val attr.Value, diags *diag.Diagnostics) bool {
	return service.IsAttrZeroValue(val, diags)
}

func GetAttrNamesSetFromMap(o types.Map, diags *diag.Diagnostics) map[string]struct{} {
	return service.GetAttrNamesSetFromMap(o, diags)
}

func FixDiskSizeOnAutoscalingChanges(ctx context.Context, plan, state types.Object, autoscalingEnabled bool, diags *diag.Diagnostics) types.Object {
	return service.FixDiskSizeOnAutoscalingChangesWithAttributeTypes(ctx, plan, state, autoscalingEnabled, diags, ResourceType.AttrTypes)
}

func ParseStringToTime(s string) (t time.Time, err error) {
	return service.ParseStringToTime(s)
}
