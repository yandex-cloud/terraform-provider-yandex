package mdb_postgresql_cluster_v2

import (
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon"
)

type Cluster struct {
	Id                  types.String   `tfsdk:"id"`
	FolderId            types.String   `tfsdk:"folder_id"`
	NetworkId           types.String   `tfsdk:"network_id"`
	Name                types.String   `tfsdk:"name"`
	Description         types.String   `tfsdk:"description"`
	Environment         types.String   `tfsdk:"environment"`
	Labels              types.Map      `tfsdk:"labels"`
	Config              types.Object   `tfsdk:"config"`
	HostSpecs           types.Map      `tfsdk:"hosts"`
	MaintenanceWindows  types.Object   `tfsdk:"maintenance_windows"`
	MaintenanceWindow   types.Object   `tfsdk:"maintenance_window"`
	DeletionProtection  types.Bool     `tfsdk:"deletion_protection"`
	SecurityGroupIds    types.Set      `tfsdk:"security_group_ids"`
	DiskEncryptionKeyId types.String   `tfsdk:"disk_encryption_key_id"`
	Restore             types.Object   `tfsdk:"restore"`
	Timeouts            timeouts.Value `tfsdk:"timeouts"`
}

type Host struct {
	Zone                  types.String `tfsdk:"zone"`
	SubnetId              types.String `tfsdk:"subnet_id"`
	AssignPublicIp        types.Bool   `tfsdk:"assign_public_ip"`
	FQDN                  types.String `tfsdk:"fqdn"`
	ReplicationSource     types.String `tfsdk:"replication_source"`
	ReplicationSourceName types.String `tfsdk:"replication_source_name"`
	Priority              types.Int64  `tfsdk:"priority"`
	BackupPriority        types.Int64  `tfsdk:"backup_priority"`
}

var hostType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"zone":                    types.StringType,
		"subnet_id":               types.StringType,
		"assign_public_ip":        types.BoolType,
		"fqdn":                    types.StringType,
		"replication_source":      types.StringType,
		"replication_source_name": types.StringType,
		"priority":                types.Int64Type,
		"backup_priority":         types.Int64Type,
	},
}

type Config struct {
	Version                types.String               `tfsdk:"version"`
	Resources              types.Object               `tfsdk:"resources"`
	Access                 types.Object               `tfsdk:"access"`
	PerformanceDiagnostics types.Object               `tfsdk:"performance_diagnostics"`
	BackupRetainPeriodDays types.Int64                `tfsdk:"backup_retain_period_days"`
	BackupWindowStart      types.Object               `tfsdk:"backup_window_start"`
	PostgtgreSQLConfig     mdbcommon.SettingsMapValue `tfsdk:"postgresql_config"`
	PoolerConfig           types.Object               `tfsdk:"pooler_config"`
	DiskSizeAutoscaling    types.Object               `tfsdk:"disk_size_autoscaling"`
	ConnectionManager      types.Object               `tfsdk:"connection_manager"`
	BalancerConfig         types.Object               `tfsdk:"balancer_config"`
	ManagedRepack          types.Object               `tfsdk:"managed_repack"`
	ClientTLSMode          types.String               `tfsdk:"client_tls_mode"`
}

type PoolerConfig struct {
	PoolDiscard types.Bool   `tfsdk:"pool_discard"`
	PoolingMode types.String `tfsdk:"pooling_mode"`
}

var PoolerConfigAttrTypes = map[string]attr.Type{
	"pooling_mode": types.StringType,
	"pool_discard": types.BoolType,
}

var ConfigAttrTypes = map[string]attr.Type{
	"version":                   types.StringType,
	"resources":                 types.ObjectType{AttrTypes: ResourcesAttrTypes},
	"access":                    types.ObjectType{AttrTypes: accessAttrTypes},
	"performance_diagnostics":   types.ObjectType{AttrTypes: PerformanceDiagnosticsAttrTypes},
	"backup_retain_period_days": types.Int64Type,
	"backup_window_start":       types.ObjectType{AttrTypes: BackupWindowStartAttrTypes},
	"postgresql_config":         mdbcommon.NewSettingsMapType(pgAttrProvider),
	"pooler_config":             types.ObjectType{AttrTypes: PoolerConfigAttrTypes},
	"disk_size_autoscaling":     types.ObjectType{AttrTypes: DiskSizeAutoscalingAttrTypes},
	"connection_manager":        types.ObjectType{AttrTypes: mdbcommon.ClusterConnectionManagerAttrTypes},
	"balancer_config":           balancerConfigType,
	"managed_repack":            types.ObjectType{AttrTypes: ManagedRepackAttrTypes},
	"client_tls_mode":           types.StringType,
}

var accessAttrTypes = mdbcommon.AccessAttrTypes(true, true, true, true, true)

type PerformanceDiagnostics struct {
	Enabled                    types.Bool  `tfsdk:"enabled"`
	AdvancedMode               types.Bool  `tfsdk:"advanced_mode"`
	SessionsSamplingInterval   types.Int64 `tfsdk:"sessions_sampling_interval"`
	StatementsSamplingInterval types.Int64 `tfsdk:"statements_sampling_interval"`
}

var PerformanceDiagnosticsAttrTypes = map[string]attr.Type{
	"enabled":                      types.BoolType,
	"advanced_mode":                types.BoolType,
	"sessions_sampling_interval":   types.Int64Type,
	"statements_sampling_interval": types.Int64Type,
}

type ManagedRepack struct {
	Enabled types.Bool `tfsdk:"enabled"`
}

var ManagedRepackAttrTypes = map[string]attr.Type{
	"enabled": types.BoolType,
}

type Resources struct {
	ResourcePresetID types.String `tfsdk:"resource_preset_id"`
	DiskSize         types.Int64  `tfsdk:"disk_size"`
	DiskTypeID       types.String `tfsdk:"disk_type_id"`
}

var ResourcesAttrTypes = map[string]attr.Type{
	"resource_preset_id": types.StringType,
	"disk_size":          types.Int64Type,
	"disk_type_id":       types.StringType,
}

type BackupWindowStart struct {
	Hours   types.Int64 `tfsdk:"hours"`
	Minutes types.Int64 `tfsdk:"minutes"`
}

var BackupWindowStartAttrTypes = map[string]attr.Type{
	"hours":   types.Int64Type,
	"minutes": types.Int64Type,
}

type DiskSizeAutoscaling struct {
	DiskSizeLimit           types.Int64 `tfsdk:"disk_size_limit"`
	PlannedUsageThreshold   types.Int64 `tfsdk:"planned_usage_threshold"`
	EmergencyUsageThreshold types.Int64 `tfsdk:"emergency_usage_threshold"`
}

var DiskSizeAutoscalingAttrTypes = map[string]attr.Type{
	"disk_size_limit":           types.Int64Type,
	"planned_usage_threshold":   types.Int64Type,
	"emergency_usage_threshold": types.Int64Type,
}

type Restore struct {
	BackupId      types.String `tfsdk:"backup_id"`
	TimeInclusive types.Bool   `tfsdk:"time_inclusive"`
	Time          types.String `tfsdk:"time"`
}

type Access struct {
	DataLens     bool `tfsdk:"data_lens"`
	YandexQuery  bool `tfsdk:"yandex_query"`
	WebSQL       bool `tfsdk:"web_sql"`
	DataTransfer bool `tfsdk:"data_transfer"`
	Serverless   bool `tfsdk:"serverless"`
}
