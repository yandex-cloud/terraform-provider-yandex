package mdbcommon

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	ycsdk "github.com/yandex-cloud/go-sdk/v2"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
)

type Host = service.Host

type HostWithShard = service.HostWithShard

type ProtoHost = service.ProtoHost

type ProtoHostWithShard = service.ProtoHostWithShard

type HostApiService[ProtoHost any, ProtoHostSpec any, UpdateSpec any, Options any] = service.HostApiService[ProtoHost, ProtoHostSpec, UpdateSpec, Options]

type BatchShardsOperations[ProtoHostSpec any, Options any] = service.BatchShardsOperations[ProtoHostSpec, Options]

type HostApiServiceWithShards[ProtoHost any, ProtoHostSpec any, UpdateSpec any, Options any] = service.HostApiServiceWithShards[ProtoHost, ProtoHostSpec, UpdateSpec, Options]

type CmpHostService[T Host, ProtoHost any, ProtoHostSpec any, UpdateSpec any] = service.CmpHostService[T, ProtoHost, ProtoHostSpec, UpdateSpec]

func CreateClusterHosts[T Host, H any, HS any, U any](ctx context.Context,
	utilsHostService CmpHostService[T, H, HS, U],
	hostSpecs basetypes.MapValue) ([]HS, diag.Diagnostics) {
	return service.CreateClusterHosts[T, H, HS, U](ctx, utilsHostService, hostSpecs)
}

func UpdateClusterHostsWithShards[T HostWithShard, H any, HS ProtoHostWithShard, U any, O any](
	ctx context.Context,
	sdk *ycsdk.SDK,
	diagnostics *diag.Diagnostics,
	utilsHostService CmpHostService[T, H, HS, U],
	hostsApiService HostApiServiceWithShards[H, HS, U, O],
	cid string,
	opts O,
	plan, state types.Map,
) {
	service.UpdateClusterHostsWithShards[T, H, HS, U, O](ctx, sdk, diagnostics, utilsHostService, hostsApiService, cid, opts, plan, state)
}

func UpdateClusterHosts[T Host, H any, HS any, U any, O any](
	ctx context.Context,
	sdk *ycsdk.SDK,
	diagnostics *diag.Diagnostics,
	utilsHostService CmpHostService[T, H, HS, U],
	hostsApiService HostApiService[H, HS, U, O],
	cid string,
	opts O,
	plan, state types.Map,
) {
	service.UpdateClusterHosts[T, H, HS, U, O](ctx, sdk, diagnostics, utilsHostService, hostsApiService, cid, opts, plan, state)
}

func HostsDiff[T Host, H any, HS any, U any](
	hostService CmpHostService[T, H, HS, U],
	planHosts map[string]T,
	stateHosts map[string]T,
) ([]HS, []*U, []string, diag.Diagnostics) {
	return service.HostsDiff[T, H, HS, U](hostService, planHosts, stateHosts)
}

func ModifyStateDependsPlan[T Host, H any, HS any, U any](
	hostService CmpHostService[T, H, HS, U],
	plan map[string]T,
	state map[string]T,
) map[string]T {
	return service.ModifyStateDependsPlan[T, H, HS, U](hostService, plan, state)
}

func ReadHosts[T Host, H ProtoHost, HS any, U any, O any](
	ctx context.Context,
	sdk *ycsdk.SDK,
	diags *diag.Diagnostics,
	utilsHostService CmpHostService[T, H, HS, U],
	hostsApiService HostApiService[H, HS, U, O],
	stateHosts basetypes.MapValue,
	cid string,
) map[string]T {
	return service.ReadHosts[T, H, HS, U, O](ctx, sdk, diags, utilsHostService, hostsApiService, stateHosts, cid)
}
