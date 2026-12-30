package acceptance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"
	"text/template"

	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	mdbsdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/sdkcommon"

	kmssdk "github.com/yandex-cloud/go-sdk/v2/services/kms/v1"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/mongodb/v1"
	kmsfixtures "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/kms/testfixtures"

	vpcfixtures "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/vpc/testfixtures"

	statecheck "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/statecheck"

	mongodbsdk "github.com/yandex-cloud/go-sdk/v2/services/mdb/mongodb/v1"

	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	"golang.org/x/exp/maps"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

const (
	mongodbRestoreBackupId          = "c9qvb4o0gnrh8ene82l7:mdb948pf5jgli93dbujp"
	mongodbRestoreBackupIdEncrypted = "c9q1omobes6h1t4bmm5b:mdbos8dlgnfe5nqvt5nl"

	mongodbResourceType = "yandex_mdb_mongodb_cluster"
	mongodbResourceFoo  = mongodbResourceType + ".foo"

	mongodbVPCDependencies = `
resource "yandex_vpc_network" "foo" {}

resource "yandex_vpc_subnet" "bar" {
  zone           = "ru-central1-d"
  network_id     = "${yandex_vpc_network.foo.id}"
  v4_cidr_blocks = ["10.2.0.0/24"]
}

resource "yandex_vpc_security_group" "sg-x" {
  network_id     = "${yandex_vpc_network.foo.id}"
  ingress {
    protocol          = "ANY"
    description       = "Allow incoming traffic from members of the same security group"
    from_port         = 0
    to_port           = 65535
    v4_cidr_blocks    = ["0.0.0.0/0"]
  }
  egress {
    protocol          = "ANY"
    description       = "Allow outgoing traffic to members of the same security group"
    from_port         = 0
    to_port           = 65535
    v4_cidr_blocks    = ["0.0.0.0/0"]
  }
}

resource "yandex_vpc_security_group" "sg-y" {
  network_id     = "${yandex_vpc_network.foo.id}"
  
  ingress {
    protocol          = "ANY"
    description       = "Allow incoming traffic from members of the same security group"
    from_port         = 0
    to_port           = 65535
    v4_cidr_blocks    = ["0.0.0.0/0"]
  }
  egress {
    protocol          = "ANY"
    description       = "Allow outgoing traffic to members of the same security group"
    from_port         = 0
    to_port           = 65535
    v4_cidr_blocks    = ["0.0.0.0/0"]
  }
}
`

	mongodbMultiZoneVPCDependencies = mongodbVPCDependencies + `
resource "yandex_vpc_subnet" "foo" {
  zone           = "ru-central1-a"
  network_id     = "${yandex_vpc_network.foo.id}"
  v4_cidr_blocks = ["10.1.0.0/24"]
}
`

	resourceYandexMdbMongodbClusterTemplateText = mongodbMultiZoneVPCDependencies + `
resource "yandex_mdb_mongodb_cluster" "foo" {
  name        = "{{.ClusterName}}"
{{- if .ClusterDescription}}
  description = "{{.ClusterDescription}}"
{{- end}}
  environment = "{{.Environment}}"
  network_id  = "${yandex_vpc_network.foo.id}"

{{if .Restore}}
  restore {
	backup_id = "{{.Restore.BackupId}}"
	{{if .Restore.Time}}
	time = "{{.Restore.Time}}"
	{{end}}
  }
{{end}}

{{if .Lables}}
  labels = {
{{- range $key, $value := .Lables}}
    {{ $key }} = "{{ $value }}"
{{- end}}
  }
{{end}}

  cluster_config {
    version = "{{.Version}}"
{{ if .CompatibilityVersion}}
    feature_compatibility_version = "{{.CompatibilityVersion}}"
{{end}}
{{if .Access}}
	access {
	{{- range $key, $value := .Access}}
		{{ $key }} = "{{ $value }}"
	{{- end}}
	} 
{{end}}
{{if .PerformanceDiagnostics}}
	performance_diagnostics {
		enabled = "{{.PerformanceDiagnostics.enabled}}"
	}
{{end}}
{{if .AutocompactConfig}}
	autocompact_config {
		enabled = {{.AutocompactConfig.enabled}}
	{{- if .AutocompactConfig.compaction_type}}
		compaction_type = "{{.AutocompactConfig.compaction_type}}"
	{{- end}}
	{{- if .AutocompactConfig.target_free_space}}
		target_free_space = {{.AutocompactConfig.target_free_space}}
	{{- end}}
	{{- if .AutocompactConfig.bloat_percent}}
		bloat_percent = {{.AutocompactConfig.bloat_percent}}
	{{- end}}
	}
{{end}}
{{if .BackupWindow}}
    backup_window_start {
      hours = {{.BackupWindow.hours}}
      minutes = {{.BackupWindow.minutes}}
    }
{{end}}
{{if .BackupRetainPeriodDays}}
    backup_retain_period_days = {{.BackupRetainPeriodDays}}
{{end}}
{{if .Mongod}}
    mongod {
{{if .Mongod.AuditLog}}
      audit_log {
        filter = "{{escapeQuotations .Mongod.AuditLog.Filter}}"
      }
{{end}}
{{if .Mongod.SetParameter}}
      set_parameter {
				{{if .Mongod.SetParameter.EnableFlowControl}}
					enable_flow_control = {{.Mongod.SetParameter.EnableFlowControl}}
				{{end}}
				{{if .Mongod.SetParameter.AuditAuthorizationSuccess}}
					audit_authorization_success = {{.Mongod.SetParameter.AuditAuthorizationSuccess}}
				{{end}}
				{{if .Mongod.SetParameter.MinSnapshotHistoryWindowInSeconds}}
				    min_snapshot_history_window_in_seconds = {{.Mongod.SetParameter.MinSnapshotHistoryWindowInSeconds}}
				{{end}}
				{{if .Mongod.SetParameter.FlowControlTargetLagSeconds}}
				    flow_control_target_lag_seconds = {{.Mongod.SetParameter.FlowControlTargetLagSeconds}}
				{{end}}
				{{if .Mongod.SetParameter.FlowControlWarnThresholdSeconds}}
				    flow_control_warn_threshold_seconds = {{.Mongod.SetParameter.FlowControlWarnThresholdSeconds}}
				{{end}}
				{{if .Mongod.SetParameter.MigrateCloneInsertionBatchDelayMs}}
				    migrate_clone_insertion_batch_delay_ms = {{.Mongod.SetParameter.MigrateCloneInsertionBatchDelayMs}}
				{{end}}
				{{if .Mongod.SetParameter.MigrateCloneInsertionBatchSize}}
				    migrate_clone_insertion_batch_size = {{.Mongod.SetParameter.MigrateCloneInsertionBatchSize}}
				{{end}}
				{{if .Mongod.SetParameter.OrphanCleanupDelaySecs}}
				    orphan_cleanup_delay_secs = {{.Mongod.SetParameter.OrphanCleanupDelaySecs}}
				{{end}}
				{{if .Mongod.SetParameter.PersistedChunkCacheUpdateMaxBatchSize}}
				    persisted_chunk_cache_update_max_batch_size = {{.Mongod.SetParameter.PersistedChunkCacheUpdateMaxBatchSize}}
				{{end}}
				{{if .Mongod.SetParameter.RangeDeleterBatchDelayMs}}
				    range_deleter_batch_delay_ms = {{.Mongod.SetParameter.RangeDeleterBatchDelayMs}}
				{{end}}
				{{if .Mongod.SetParameter.RangeDeleterBatchSize}}
				    range_deleter_batch_size = {{.Mongod.SetParameter.RangeDeleterBatchSize}}
				{{end}}
				{{if .Mongod.SetParameter.MirrorReads}}
				  mirror_reads {
						{{if .Mongod.SetParameter.MirrorReads.SamplingRate}}
							sampling_rate = {{.Mongod.SetParameter.MirrorReads.SamplingRate}}
						{{end}}
						{{if .Mongod.SetParameter.MirrorReads.MaxTimeMs}}
							max_time_ms = {{.Mongod.SetParameter.MirrorReads.MaxTimeMs}}
						{{end}}
					}
				{{end}}
			}
{{end}}
{{if .Mongod.Net}}
      net {
        max_incoming_connections = "{{.Mongod.Net.MaxConnections}}"
      {{if .Mongod.Net.Compressors}}
				compressors = {{.Mongod.Net.Compressors}}
      {{end}}
      }
{{end}}
{{if .Mongod.Storage}}
	storage {
	{{if .Mongod.Storage.Journal}}
      journal {
        commit_interval = "{{.Mongod.Storage.Journal.CommitInterval}}"
      }
	{{end}}
	{{if .Mongod.Storage.WiredTiger}}
      wired_tiger {
        block_compressor = "{{.Mongod.Storage.WiredTiger.Compressor}}"
    	prefix_compression = "{{.Mongod.Storage.WiredTiger.PrefixCompression}}"
        {{if .Mongod.Storage.WiredTiger.CacheSizeGb}}
        	cache_size_gb = "{{.Mongod.Storage.WiredTiger.CacheSizeGb}}"
        {{end}}
        {{if .Mongod.Storage.WiredTiger.CacheSize}}
        	cache_size = "{{.Mongod.Storage.WiredTiger.CacheSize}}"
        {{end}}
      }
	{{end}}
	}
{{end}}
{{if .Mongod.OperationProfiling}}
	operation_profiling {
				{{if .Mongod.OperationProfiling.Mode}}
        		mode = "{{.Mongod.OperationProfiling.Mode}}"
				{{end}}
        slow_op_threshold = "{{.Mongod.OperationProfiling.OpThreshold}}"
				slow_op_sample_rate = "{{.Mongod.OperationProfiling.OpSampleRate}}"
	}
{{end}}
{{if .Mongod.Oplog}}
  oplog {
    {{if .Mongod.Oplog.MaxSizePercent}}max_size_percent = "{{.Mongod.Oplog.MaxSizePercent}}"{{end}}
    {{if .Mongod.Oplog.MinRetentionHours}}min_retention_hours = "{{.Mongod.Oplog.MinRetentionHours}}"{{end}}
  }
{{end}}
{{if .Mongod.ChainingAllowed}}
  chaining_allowed = "{{.Mongod.ChainingAllowed}}"
{{end}}
    }
{{end}}

{{if .Mongos}}
    mongos {
{{if .Mongos.Net}}
      net {
        max_incoming_connections = "{{.Mongos.Net.MaxConnections}}"
				{{if .Mongos.Net.Compressors}}
					compressors = {{.Mongos.Net.Compressors}}
      	{{end}}
      }
{{end}}
{{if .Mongos.AuditLog}}
      audit_log {
        filter = "{{escapeQuotations .Mongos.AuditLog.Filter}}"
      }
{{end}}
{{if .Mongos.ChunkSize}}
      chunk_size = "{{.Mongos.ChunkSize}}"
{{end}}
{{if .Mongos.SetParameter}}
      set_parameter {
        {{if .Mongos.SetParameter.AuditAuthorizationSuccess}}audit_authorization_success = {{.Mongos.SetParameter.AuditAuthorizationSuccess}}{{end}}
        {{if .Mongos.SetParameter.ReadHedgingMode}}read_hedging_mode = "{{.Mongos.SetParameter.ReadHedgingMode}}"{{end}}
        {{if .Mongos.SetParameter.ShardingTaskExecutorPoolMaxSize}}sharding_task_executor_pool_max_size = {{.Mongos.SetParameter.ShardingTaskExecutorPoolMaxSize}}{{end}}
        {{if .Mongos.SetParameter.ShardingTaskExecutorPoolMaxConnecting}}sharding_task_executor_pool_max_connecting = {{.Mongos.SetParameter.ShardingTaskExecutorPoolMaxConnecting}}{{end}}
        {{if .Mongos.SetParameter.ShardingTaskExecutorPoolMinSize}}sharding_task_executor_pool_min_size = {{.Mongos.SetParameter.ShardingTaskExecutorPoolMinSize}}{{end}}
        {{if .Mongos.SetParameter.ShardingTaskExecutorPoolReplicaSetMatching}}sharding_task_executor_pool_replica_set_matching = "{{.Mongos.SetParameter.ShardingTaskExecutorPoolReplicaSetMatching}}"{{end}}
        {{if .Mongos.SetParameter.ShardingTaskExecutorPoolHostTimeoutMs}}sharding_task_executor_pool_host_timeout_ms = {{.Mongos.SetParameter.ShardingTaskExecutorPoolHostTimeoutMs}}{{end}}
        {{if .Mongos.SetParameter.ShardingTaskExecutorPoolRefreshRequirementMs}}sharding_task_executor_pool_refresh_requirement_ms = {{.Mongos.SetParameter.ShardingTaskExecutorPoolRefreshRequirementMs}}{{end}}
        {{if .Mongos.SetParameter.ShardingTaskExecutorPoolRefreshTimeoutMs}}sharding_task_executor_pool_refresh_timeout_ms = {{.Mongos.SetParameter.ShardingTaskExecutorPoolRefreshTimeoutMs}}{{end}}
        {{if .Mongos.SetParameter.ShardingTaskExecutorPoolMaxSizeForConfigServers}}sharding_task_executor_pool_max_size_for_config_servers = {{.Mongos.SetParameter.ShardingTaskExecutorPoolMaxSizeForConfigServers}}{{end}}
        {{if .Mongos.SetParameter.ShardingTaskExecutorPoolMinSizeForConfigServers}}sharding_task_executor_pool_min_size_for_config_servers = {{.Mongos.SetParameter.ShardingTaskExecutorPoolMinSizeForConfigServers}}{{end}}
        {{if .Mongos.SetParameter.WarmMinConnectionsInShardingTaskExecutorPoolOnStartup}}warm_min_connections_in_sharding_task_executor_pool_on_startup = {{.Mongos.SetParameter.WarmMinConnectionsInShardingTaskExecutorPoolOnStartup}}{{end}}
        {{if .Mongos.SetParameter.WarmMinConnectionsInShardingTaskExecutorPoolOnStartupWaitMs}}warm_min_connections_in_sharding_task_executor_pool_on_startup_wait_ms = {{.Mongos.SetParameter.WarmMinConnectionsInShardingTaskExecutorPoolOnStartupWaitMs}}{{end}}
      }
{{end}}
{{if .Mongos.OperationProfiling}}
      operation_profiling {
        slow_op_threshold = "{{.Mongos.OperationProfiling.OpThreshold}}"
        slow_op_sample_rate = "{{.Mongos.OperationProfiling.OpSampleRate}}"
      }
{{end}}
    }
{{end}}

{{if .MongoCfg}}
    mongocfg {
{{if .MongoCfg.Net}}
      net {
        max_incoming_connections = "{{.MongoCfg.Net.MaxConnections}}"
      }
{{end}}
{{if .MongoCfg.OperationProfiling}}
      operation_profiling {
        {{if .MongoCfg.OperationProfiling.Mode}}
        		mode = "{{.MongoCfg.OperationProfiling.Mode}}"
				{{end}}
        slow_op_threshold = "{{.MongoCfg.OperationProfiling.OpThreshold}}"
      }
{{end}}
{{if .MongoCfg.SetParameter}}
      set_parameter {
        {{if .MongoCfg.SetParameter.EnableFlowControl}}enable_flow_control = {{.MongoCfg.SetParameter.EnableFlowControl}}{{end}}
        {{if .MongoCfg.SetParameter.AuditAuthorizationSuccess}}audit_authorization_success = {{.MongoCfg.SetParameter.AuditAuthorizationSuccess}}{{end}}
      }
{{end}}
{{if .MongoCfg.AuditLog}}
      audit_log {
        filter = "{{escapeQuotations .MongoCfg.AuditLog.Filter}}"
      }
{{end}}
{{if .MongoCfg.Oplog}}
      oplog {
        {{if .MongoCfg.Oplog.MaxSizePercent}}max_size_percent = "{{.MongoCfg.Oplog.MaxSizePercent}}"{{end}}
        {{if .MongoCfg.Oplog.MinRetentionHours}}min_retention_hours = "{{.MongoCfg.Oplog.MinRetentionHours}}"{{end}}
      }
{{end}}
{{if .MongoCfg.ChainingAllowed}}
      chaining_allowed = "{{.MongoCfg.ChainingAllowed}}"
{{end}}
    }
{{end}}
  }

{{range $i, $r := .Databases}}
  database {
    name = "{{.}}"
  }
{{- end}}

{{range $i, $r := .Users}}
  user {
    name     = "{{$r.Name}}"
    password = "{{$r.Password}}"
{{range $ii, $rr := $r.Permissions}}
    permission {
      database_name = "{{$rr.DatabaseName}}"
      {{if $rr.Roles -}}
      roles = [{{range $iii, $rrr := $rr.Roles}}{{if $iii}}, {{end}}"{{.}}"{{end}}]
      {{- end}}
    }
{{- end}}
  }
{{- end}}

{{if .Resources}}
  resources {
    resource_preset_id = "{{.Resources.ResourcePresetId}}"
    disk_size          = {{.Resources.DiskSize}}
    disk_type_id       = "{{.Resources.DiskTypeId}}"
  }
{{end}}

{{if .ResourcesMongod}}
  resources_mongod {
    resource_preset_id = "{{.ResourcesMongod.ResourcePresetId}}"
    disk_size          = {{.ResourcesMongod.DiskSize}}
    disk_type_id       = "{{.ResourcesMongod.DiskTypeId}}"
  }
{{end}}

{{if .ResourcesMongoCfg}}
  resources_mongocfg {
    resource_preset_id = "{{.ResourcesMongoCfg.ResourcePresetId}}"
    disk_size          = {{.ResourcesMongoCfg.DiskSize}}
    disk_type_id       = "{{.ResourcesMongoCfg.DiskTypeId}}"
  }
{{end}}

{{if .ResourcesMongos}}
  resources_mongos {
    resource_preset_id = "{{.ResourcesMongos.ResourcePresetId}}"
    disk_size          = {{.ResourcesMongos.DiskSize}}
    disk_type_id       = "{{.ResourcesMongos.DiskTypeId}}"
  }
{{end}}

{{if .ResourcesMongoInfra}}
  resources_mongoinfra {
    resource_preset_id = "{{.ResourcesMongoInfra.ResourcePresetId}}"
    disk_size          = {{.ResourcesMongoInfra.DiskSize}}
    disk_type_id       = "{{.ResourcesMongoInfra.DiskTypeId}}"
  }
{{end}}

{{if .DiskSizeAutoscalingMongod}}
  disk_size_autoscaling_mongod {
    disk_size_limit           = {{.DiskSizeAutoscalingMongod.DiskSizeLimit.Value}}
	{{if .DiskSizeAutoscalingMongod.PlannedUsageThreshold}}
    planned_usage_threshold   = {{.DiskSizeAutoscalingMongod.PlannedUsageThreshold.Value}}
	{{end}}
    emergency_usage_threshold = {{.DiskSizeAutoscalingMongod.EmergencyUsageThreshold.Value}}
  }

{{end}}
{{if .DiskSizeAutoscalingMongoCfg}}
  disk_size_autoscaling_mongocfg {
    disk_size_limit           = {{.DiskSizeAutoscalingMongoCfg.DiskSizeLimit.Value}}
	{{if .DiskSizeAutoscalingMongoCfg.PlannedUsageThreshold}}
    planned_usage_threshold   = {{.DiskSizeAutoscalingMongoCfg.PlannedUsageThreshold.Value}}
	{{end}}
    emergency_usage_threshold = {{.DiskSizeAutoscalingMongoCfg.EmergencyUsageThreshold.Value}}
  }
{{end}}

{{if .DiskSizeAutoscalingMongos}}
  disk_size_autoscaling_mongos {
    disk_size_limit           = {{.DiskSizeAutoscalingMongos.DiskSizeLimit.Value}}
	{{if .DiskSizeAutoscalingMongos.PlannedUsageThreshold}}
    planned_usage_threshold   = {{.DiskSizeAutoscalingMongos.PlannedUsageThreshold.Value}}
	{{end}}
    emergency_usage_threshold = {{.DiskSizeAutoscalingMongos.EmergencyUsageThreshold.Value}}
  }
{{end}}

{{if .DiskSizeAutoscalingMongoInfra}}
  disk_size_autoscaling_mongoinfra {
    disk_size_limit           = {{.DiskSizeAutoscalingMongoInfra.DiskSizeLimit.Value}}
	{{if .DiskSizeAutoscalingMongoInfra.PlannedUsageThreshold}}
    planned_usage_threshold   = {{.DiskSizeAutoscalingMongoInfra.PlannedUsageThreshold.Value}}
	{{end}}
    emergency_usage_threshold = {{.DiskSizeAutoscalingMongoInfra.EmergencyUsageThreshold.Value}}
  }
{{end}}

{{range $i, $r := .Hosts}}
  host {
    zone_id   = "{{$r.ZoneId}}"
    subnet_id = "{{$r.SubnetId}}"
{{if $r.Type}}
	type 	  = "{{$r.Type}}"
{{end}}
{{if $r.ShardName}}
	shard_name 	  = "{{$r.ShardName}}"
{{end}}
{{if $r.AssignPublicIp}}
	assign_public_ip = "{{$r.AssignPublicIp}}"
{{end}}
{{if $r.HostParameters}}
	host_parameters {
{{if hasKey $r.HostParameters "Hidden"}}
		hidden = "{{$r.HostParameters.Hidden}}"
{{end}}
{{if hasKey $r.HostParameters "Priority"}}
		priority = "{{$r.HostParameters.Priority}}"
{{end}}
{{if hasKey $r.HostParameters "Votes"}}
		votes = "{{$r.HostParameters.Votes}}"
{{end}}
{{if hasKey $r.HostParameters "SecondaryDelaySecs"}}
		secondary_delay_secs = "{{$r.HostParameters.SecondaryDelaySecs}}"
{{end}}
{{if $r.HostParameters.Tags}}
		tags = {
			{{- range $k, $v := $r.HostParameters.Tags}}
				{{$k}} = "{{$v}}"
			{{- end}}
		}
{{end}}
	}
{{end}}

  }
{{end}}

  security_group_ids = [{{range $i, $r := .SecurityGroupIds}}{{if $i}}, {{end}}"{{.}}"{{end}}]


  maintenance_window {
    type = "{{.MaintenanceWindow.Type}}"
    {{with .MaintenanceWindow.Day}}day  = "{{.}}"{{end}}
    {{with .MaintenanceWindow.Hour}}hour = {{.}}{{end}}
  }

  {{if isNotNil .DeletionProtection}}deletion_protection = {{.DeletionProtection}}{{end}}
}
`
)

func makeConfigFromTemplateText(t *testing.T, templateText string, data *map[string]interface{}, patch *map[string]interface{}) string {
	if patch != nil {
		for k, v := range *patch {
			if v != nil {
				(*data)[k] = v
			} else {
				delete(*data, k)
			}
		}
	}

	tmpl, err := template.New("config").Funcs(template.FuncMap{
		"isNotNil":         func(v interface{}) bool { return v != nil },
		"escapeQuotations": func(v string) string { return strings.Replace(v, "\"", "\\\"", -1) },
		"dropSuffix": func(v string, suffix string) string {
			if strings.HasSuffix(v, suffix) {
				return v[0 : len(v)-len(suffix)]
			}
			return v
		},
		"hasKey": func(m map[string]interface{}, key string) bool {
			_, ok := m[key]
			return ok
		},
	}).Parse(templateText)
	if err != nil {
		t.Fatal(err)
		return ""
	}
	buf := &bytes.Buffer{}
	err = tmpl.Execute(buf, data)
	if err != nil {
		t.Fatal(err)
		return ""
	}
	result := buf.String()
	return result
}

func makeConfig(t *testing.T, data *map[string]interface{}, patch *map[string]interface{}) string {
	return makeConfigFromTemplateText(t, resourceYandexMdbMongodbClusterTemplateText, data, patch)
}

var s2Micro16hdd = mongodb.Resources{
	ResourcePresetId: "s2.micro",
	DiskSize:         sdkcommon.ToBytes(16),
	DiskTypeId:       "network-hdd",
}

var s2Small26hdd = mongodb.Resources{
	ResourcePresetId: "s2.small",
	DiskSize:         sdkcommon.ToBytes(26),
	DiskTypeId:       "network-hdd",
}

var mongoHosts = []mongodb.Host{
	{
		ZoneId:         "ru-central1-a",
		SubnetId:       "${yandex_vpc_subnet.foo.id}",
		AssignPublicIp: false,
	},
	{
		ZoneId:         "ru-central1-d",
		SubnetId:       "${yandex_vpc_subnet.bar.id}",
		AssignPublicIp: true,
	},
}

var shardedMongoInfraHosts = []mongodb.Host{
	{
		ZoneId:   "ru-central1-a",
		SubnetId: "${yandex_vpc_subnet.foo.id}",
		Type:     mongodb.Host_MONGOD,
	},
	{
		ZoneId:   "ru-central1-d",
		SubnetId: "${yandex_vpc_subnet.bar.id}",
		Type:     mongodb.Host_MONGOD,
	},
	{
		ZoneId:   "ru-central1-a",
		SubnetId: "${yandex_vpc_subnet.foo.id}",
		Type:     mongodb.Host_MONGOINFRA,
	},
	{
		ZoneId:   "ru-central1-d",
		SubnetId: "${yandex_vpc_subnet.bar.id}",
		Type:     mongodb.Host_MONGOINFRA,
	},
	{
		ZoneId:   "ru-central1-a",
		SubnetId: "${yandex_vpc_subnet.foo.id}",
		Type:     mongodb.Host_MONGOINFRA,
	},
}

var shardedMongoCfgHosts = []mongodb.Host{
	{
		ZoneId:   "ru-central1-a",
		SubnetId: "${yandex_vpc_subnet.foo.id}",
		Type:     mongodb.Host_MONGOD,
	},
	{
		ZoneId:   "ru-central1-d",
		SubnetId: "${yandex_vpc_subnet.bar.id}",
		Type:     mongodb.Host_MONGOD,
	},
	{
		ZoneId:   "ru-central1-a",
		SubnetId: "${yandex_vpc_subnet.foo.id}",
		Type:     mongodb.Host_MONGOCFG,
	},
	{
		ZoneId:   "ru-central1-d",
		SubnetId: "${yandex_vpc_subnet.bar.id}",
		Type:     mongodb.Host_MONGOCFG,
	},
	{
		ZoneId:   "ru-central1-a",
		SubnetId: "${yandex_vpc_subnet.foo.id}",
		Type:     mongodb.Host_MONGOCFG,
	},
	{
		ZoneId:   "ru-central1-d",
		SubnetId: "${yandex_vpc_subnet.bar.id}",
		Type:     mongodb.Host_MONGOS,
	},
	{
		ZoneId:   "ru-central1-a",
		SubnetId: "${yandex_vpc_subnet.foo.id}",
		Type:     mongodb.Host_MONGOS,
	},
}

func mdbMongoDBClusterImportStep() resource.TestStep {
	return resource.TestStep{
		ResourceName:      mongodbResourceFoo,
		ImportState:       true,
		ImportStateVerify: true,
		ImportStateVerifyIgnore: []string{
			"user",
			"health", // volatile value
			"host",   // order may differ
		},
	}
}

func create8_0ConfigData() map[string]interface{} {
	return map[string]interface{}{
		"Version":              "8.0",
		"CompatibilityVersion": "8.0",
		"ClusterName":          acctest.RandomWithPrefix("test-acc-tf-mongodb"),
		"Environment":          "PRESTABLE",
		"Lables":               map[string]string{"test_key": "test_value"},
		"BackupWindow": map[string]int64{
			"hours":   3,
			"minutes": 4,
		},
		"BackupRetainPeriodDays": 10,
		"Access": map[string]bool{
			"data_lens":     true,
			"data_transfer": true,
		},
		"PerformanceDiagnostics": map[string]bool{
			"enabled": true,
		},
		"Databases": []string{"testdb"},
		"Users": []*mongodb.UserSpec{
			{
				Name:     "john",
				Password: "password",
				Permissions: []*mongodb.Permission{
					{
						DatabaseName: "testdb",
					},
				},
			},
		},
		"ResourcesMongod": &mongodb.Resources{
			ResourcePresetId: s2Micro16hdd.ResourcePresetId,
			DiskSize:         s2Micro16hdd.DiskSize >> 30,
			DiskTypeId:       s2Micro16hdd.DiskTypeId,
		},
		"Hosts":            mongoHosts,
		"SecurityGroupIds": []string{"${yandex_vpc_security_group.sg-x.id}"},
		"MaintenanceWindow": map[string]interface{}{
			"Type": "WEEKLY",
			"Day":  "FRI",
			"Hour": 20,
		},
		"DeletionProtection": true,
	}
}

// Test that MongoDB Cluster autocompact_config is created, updated and read back correctly
func TestAccMDBMongoDBCluster_autocompactConfig(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	configData := create8_0ConfigData()
	delete(configData, "DeletionProtection")
	configData["AutocompactConfig"] = map[string]interface{}{
		"enabled":           true,
		"compaction_type":   "switch",
		"target_free_space": 10737418240, // 10 GB
		"bloat_percent":     20.5,
	}

	var r mongodb.Cluster

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             vpcfixtures.CheckNetworkDestroy(acceptance.PluginSDKConfigFunc(t)),
		Steps: []resource.TestStep{
			// Create cluster with autocompact_config
			{
				Config: makeConfig(t, &configData, nil),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.autocompact_config.0.enabled", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.autocompact_config.0.compaction_type", "switch"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.autocompact_config.0.target_free_space", "10737418240"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.autocompact_config.0.bloat_percent", "20.5"),
					testAccCheckMDBMongoDBClusterHasAutocompactConfig(&r, &mongodb.AutoCompactConfig{
						Enabled:         true,
						CompactionType:  mongodb.AutoCompactConfig_COMPACTION_TYPE_SWITCH_PRIMARY,
						TargetFreeSpace: &wrapperspb.Int64Value{Value: 10737418240},
						BloatPercent:    &wrapperspb.DoubleValue{Value: 20.5},
					}),
				),
			},
			mdbMongoDBClusterImportStep(),
			// Update all autocompact_config fields
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"AutocompactConfig": map[string]interface{}{
						"enabled":           true,
						"compaction_type":   "ignore",
						"target_free_space": 21474836480, // 20 GB
						"bloat_percent":     35.0,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.autocompact_config.0.enabled", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.autocompact_config.0.compaction_type", "ignore"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.autocompact_config.0.target_free_space", "21474836480"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.autocompact_config.0.bloat_percent", "35"),
					testAccCheckMDBMongoDBClusterHasAutocompactConfig(&r, &mongodb.AutoCompactConfig{
						Enabled:         true,
						CompactionType:  mongodb.AutoCompactConfig_COMPACTION_TYPE_IGNORE_PRIMARY,
						TargetFreeSpace: &wrapperspb.Int64Value{Value: 21474836480},
						BloatPercent:    &wrapperspb.DoubleValue{Value: 35},
					}),
				),
			},
			mdbMongoDBClusterImportStep(),
			// Disable autocompaction (other fields stay explicit: the API keeps
			// the previous compaction_type when COMPACTION_TYPE_UNSPECIFIED is sent)
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"AutocompactConfig": map[string]interface{}{
						"enabled":           false,
						"compaction_type":   "ignore",
						"target_free_space": 21474836480,
						"bloat_percent":     35.0,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.autocompact_config.0.enabled", "false"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.autocompact_config.0.compaction_type", "ignore"),
					testAccCheckMDBMongoDBClusterHasAutocompactConfig(&r, &mongodb.AutoCompactConfig{
						Enabled:         false,
						CompactionType:  mongodb.AutoCompactConfig_COMPACTION_TYPE_IGNORE_PRIMARY,
						TargetFreeSpace: &wrapperspb.Int64Value{Value: 21474836480},
						BloatPercent:    &wrapperspb.DoubleValue{Value: 35},
					}),
				),
			},
			mdbMongoDBClusterImportStep(),
			// Re-apply same config: must be a no-op (checks flatten/expand symmetry)
			{
				Config: makeConfig(t, &configData, nil),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func createRestoreConfigData() map[string]interface{} {
	return map[string]interface{}{
		"Version":     "8.0",
		"ClusterName": acctest.RandomWithPrefix("test-acc-tf-mongodb"),
		"Restore": map[string]string{
			"BackupId": mongodbRestoreBackupId,
		},
		"Environment": "PRESTABLE",
		"Lables":      map[string]string{"test_key": "test_value"},
		"BackupWindow": map[string]int64{
			"hours":   3,
			"minutes": 4,
		},
		"Access": map[string]bool{
			"data_lens":     true,
			"data_transfer": true,
		},
		"PerformanceDiagnostics": map[string]bool{
			"enabled": true,
		},
		"Databases": []string{"db1"},
		"Users": []*mongodb.UserSpec{
			{
				Name:     "user1",
				Password: "password",
				Permissions: []*mongodb.Permission{
					{
						DatabaseName: "db1",
						Roles:        []string{"readWrite"},
					},
					{
						DatabaseName: "admin",
						Roles:        []string{"mdbShardingManager", "mdbMonitor"},
					},
				},
			},
		},
		"ResourcesMongod": &mongodb.Resources{
			ResourcePresetId: s2Micro16hdd.ResourcePresetId,
			DiskSize:         s2Micro16hdd.DiskSize >> 30,
			DiskTypeId:       s2Micro16hdd.DiskTypeId,
		},
		"Hosts":            mongoHosts,
		"SecurityGroupIds": []string{"${yandex_vpc_security_group.sg-x.id}"},
		"MaintenanceWindow": map[string]interface{}{
			"Type": "ANYTIME",
		},
		"DeletionProtection": true,
	}
}

// Test that a MongoDB Cluster can be created, updated and destroyed
func TestAccMDBMongoDBCluster_8_0(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	configData := create8_0ConfigData()
	clusterName := configData["ClusterName"].(string)

	var r mongodb.Cluster
	folderID := acceptance.FolderID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             vpcfixtures.CheckNetworkDestroy(acceptance.PluginSDKConfigFunc(t)),
		Steps: []resource.TestStep{
			// Create MongoDB Cluster
			{
				Config: makeConfig(t, &configData, nil),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					//todo set compatibility_version doesn't work in create method , change test after fix in api
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.feature_compatibility_version", "8.0"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.access.0.data_lens", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.access.0.data_transfer", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.backup_retain_period_days", "10"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.performance_diagnostics.0.enabled", "true"),
					testAccCheckMDBMongoDBClusterHasRightVersion(&r, configData["Version"].(string)),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&r, map[string]interface{}{"Resources": &s2Micro16hdd}),
					suite.testAccCheckMDBMongoDBClusterHasDatabases(mongodbResourceFoo, []string{"testdb"}),
					suite.testAccCheckMDBMongoDBClusterHasUsers(mongodbResourceFoo, map[string][]string{"john": {"testdb"}}),
					testAccCheckMDBMongoDBClusterContainsLabel(&r, "test_key", "test_value"),
					statecheck.CheckCreatedAtAttr(mongodbResourceFoo),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "security_group_ids.#", "1"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "maintenance_window.0.type", "WEEKLY"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "maintenance_window.0.day", "FRI"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "maintenance_window.0.hour", "20"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "deletion_protection", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "host.0.assign_public_ip", "false"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "host.1.assign_public_ip", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "host.0.host_parameters.#", "1"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "host.1.host_parameters.#", "1"),
					suite.testAccCheckMDBMongoDBClusterHasHostParameters(mongodbResourceFoo, map[string]interface{}{"tags": map[string]string{}, "hidden": false, "priority": 1.0, "votes": int64(1), "secondary_delay_secs": int64(0)}, 2),
				),
			},
			mdbMongoDBClusterImportStep(),
			// uncheck 'deletion_protection'
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{"DeletionProtection": false}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "deletion_protection", "false"),
				),
			},
			mdbMongoDBClusterImportStep(),
			// check 'deletion_protection'
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"DeletionProtection": true,
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "deletion_protection", "true"),
				),
			},
			mdbMongoDBClusterImportStep(),
			// trigger deletion by changing environment
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"Environment": "PRODUCTION",
				}),
				ExpectError: regexp.MustCompile(".*The operation was rejected because cluster has 'deletion_protection' = ON.*"),
			},
			// uncheck 'deletion_protection'
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"Environment":        "PRESTABLE",
					"DeletionProtection": false,
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "deletion_protection", "false"),
				),
			},
			mdbMongoDBClusterImportStep(),
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"MaintenanceWindow":      map[string]interface{}{"Type": "ANYTIME"},
					"BackupRetainPeriodDays": "20",
					"SecurityGroupIds": []string{
						"${yandex_vpc_security_group.sg-x.id}",
						"${yandex_vpc_security_group.sg-y.id}",
					},
					"Users": []*mongodb.UserSpec{
						{
							Name:     "john",
							Password: "password",
							Permissions: []*mongodb.Permission{
								{
									DatabaseName: "admin",
									Roles:        []string{"mdbMonitor"},
								},
							},
						},
					},
					"DeletionProtection":   nil,
					"CompatibilityVersion": "7.0",
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&r, map[string]interface{}{"Resources": &s2Micro16hdd}),
					suite.testAccCheckMDBMongoDBClusterHasUsers(mongodbResourceFoo, map[string][]string{"john": {"admin"}}),
					suite.testAccCheckMDBMongoDBClusterHasDatabases(mongodbResourceFoo, []string{"testdb"}),
					statecheck.CheckCreatedAtAttr(mongodbResourceFoo),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "security_group_ids.#", "2"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "maintenance_window.0.type", "ANYTIME"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.backup_retain_period_days", "20"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.feature_compatibility_version", "7.0"),
				),
			},
			mdbMongoDBClusterImportStep(),
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"ClusterName":        clusterName + "-changed",
					"ClusterDescription": "Updated MongDB cluster",
					"Lables":             map[string]string{"new_key": "new_value"},
					"Databases":          []string{"testdb", "newdb"},
					"Users": []*mongodb.UserSpec{
						{
							Name:     "john",
							Password: "password",
							Permissions: []*mongodb.Permission{
								{
									DatabaseName: "admin",
									Roles:        []string{"mdbMonitor"},
								},
							},
						},
						{
							Name:     "mary",
							Password: "qwerty123",
							Permissions: []*mongodb.Permission{
								{
									DatabaseName: "newdb",
								},
								{
									DatabaseName: "admin",
									Roles:        []string{"mdbMonitor"},
								},
							},
						},
					},
					"ResourcesMongod": &mongodb.Resources{
						ResourcePresetId: s2Small26hdd.ResourcePresetId,
						DiskSize:         s2Small26hdd.DiskSize >> 30,
						DiskTypeId:       s2Small26hdd.DiskTypeId,
					},
					"Hosts": []map[string]interface{}{
						{
							"ZoneId":   "ru-central1-d",
							"SubnetId": "${yandex_vpc_subnet.bar.id}",
							"HostParameters": map[string]interface{}{
								"Priority": 1.05,
							},
						},
						{
							"ZoneId":   "ru-central1-d",
							"SubnetId": "${yandex_vpc_subnet.bar.id}",
							"HostParameters": map[string]interface{}{
								"Priority": 1.15,
							},
						},
						{"ZoneId": "ru-central1-d", "SubnetId": "${yandex_vpc_subnet.bar.id}"},
						{
							"ZoneId":   "ru-central1-a",
							"SubnetId": "${yandex_vpc_subnet.foo.id}",
							"HostParameters": map[string]interface{}{
								"Priority": 0,
								"Votes":    0,
								"Hidden":   true,
								"Tags": map[string]interface{}{
									"abc": "def",
								},
							},
							"Type":      "MONGOD",
							"ShardName": "rs01",
						},
					},
					"SecurityGroupIds": []string{"${yandex_vpc_security_group.sg-y.id}"},
					"MaintenanceWindow": map[string]interface{}{
						"Type": "WEEKLY",
						"Day":  "FRI",
						"Hour": 20,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 4),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName+"-changed"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "description", "Updated MongDB cluster"),
					resource.TestCheckResourceAttrSet(mongodbResourceFoo, "host.0.name"),
					testAccCheckMDBMongoDBClusterContainsLabel(&r, "new_key", "new_value"),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&r, map[string]interface{}{"Resources": &s2Small26hdd}),
					suite.testAccCheckMDBMongoDBClusterHasUsers(mongodbResourceFoo, map[string][]string{"john": {"admin"}, "mary": {"newdb", "admin"}}),
					suite.testAccCheckMDBMongoDBClusterHasDatabases(mongodbResourceFoo, []string{"testdb", "newdb"}),
					statecheck.CheckCreatedAtAttr(mongodbResourceFoo),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "security_group_ids.#", "1"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "maintenance_window.0.type", "WEEKLY"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "maintenance_window.0.day", "FRI"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "maintenance_window.0.hour", "20"),
					suite.testAccCheckMDBMongoDBClusterHasHostParameters(mongodbResourceFoo, map[string]interface{}{"tags": map[string]string{}, "hidden": false, "priority": 1.05, "votes": 1, "secondary_delay_secs": int64(0)}, 1),
					suite.testAccCheckMDBMongoDBClusterHasHostParameters(mongodbResourceFoo, map[string]interface{}{"tags": map[string]string{}, "hidden": false, "priority": 1.15, "votes": 1, "secondary_delay_secs": int64(0)}, 1),
					suite.testAccCheckMDBMongoDBClusterHasHostParameters(mongodbResourceFoo, map[string]interface{}{"tags": map[string]string{}, "hidden": false, "priority": 1.0, "votes": 1, "secondary_delay_secs": int64(0)}, 1),
					suite.testAccCheckMDBMongoDBClusterHasHostParameters(mongodbResourceFoo, map[string]interface{}{"tags": map[string]string{"abc": "def"}, "priority": 0.0, "votes": 0, "hidden": true, "secondary_delay_secs": int64(0)}, 1),
				),
			},
			mdbMongoDBClusterImportStep(),
			// Check if description can be set to null
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"ClusterDescription": "",
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 4),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "description", ""),
				),
			},
			mdbMongoDBClusterImportStep(),
			// Update disk size autoscaling
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"DiskSizeAutoscalingMongod": &mongodb.DiskSizeAutoscaling{
						DiskSizeLimit:           &wrapperspb.Int64Value{Value: (s2Small26hdd.DiskSize * 2) >> 30},
						PlannedUsageThreshold:   &wrapperspb.Int64Value{Value: 80},
						EmergencyUsageThreshold: &wrapperspb.Int64Value{Value: 90},
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 4),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&r, map[string]interface{}{"DiskSizeAutoscalingMongod": &mongodb.DiskSizeAutoscaling{
						DiskSizeLimit:           &wrapperspb.Int64Value{Value: s2Small26hdd.DiskSize * 2},
						PlannedUsageThreshold:   &wrapperspb.Int64Value{Value: 80},
						EmergencyUsageThreshold: &wrapperspb.Int64Value{Value: 90},
					}}),
				),
			},
			mdbMongoDBClusterImportStep(),
			// web_sql enable
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"Access": map[string]bool{
						"web_sql":       true,
						"data_lens":     true,
						"data_transfer": true,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 4),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.access.0.web_sql", "true"),
				),
			},
			mdbMongoDBClusterImportStep(),
		},
	})
}

// minimal configs for creation mongodb cluster
func create8_0V1ConfigData() map[string]interface{} {
	return map[string]interface{}{
		"Version":     "8.0",
		"ClusterName": acctest.RandomWithPrefix("test-acc-tf-mongodb"),
		"Environment": "PRESTABLE",
		"Mongod":      map[string]interface{}{},
		"Databases":   []string{"testdb"},
		"Users": []*mongodb.UserSpec{
			{
				Name:     "john",
				Password: "password",
				Permissions: []*mongodb.Permission{
					{
						DatabaseName: "testdb",
					},
				},
			},
		},
		"ResourcesMongod": &mongodb.Resources{
			ResourcePresetId: s2Small26hdd.ResourcePresetId,
			DiskSize:         s2Small26hdd.DiskSize >> 30,
			DiskTypeId:       s2Small26hdd.DiskTypeId,
		},
		"ResourcesMongoCfg": &mongodb.Resources{
			ResourcePresetId: s2Micro16hdd.ResourcePresetId,
			DiskSize:         sdkcommon.ToBytes(11) >> 30,
			DiskTypeId:       s2Micro16hdd.DiskTypeId,
		},
		"ResourcesMongos": &mongodb.Resources{
			ResourcePresetId: s2Micro16hdd.ResourcePresetId,
			DiskSize:         sdkcommon.ToBytes(12) >> 30,
			DiskTypeId:       s2Micro16hdd.DiskTypeId,
		},
		"ResourcesMongoInfra": &mongodb.Resources{
			ResourcePresetId: s2Micro16hdd.ResourcePresetId,
			DiskSize:         sdkcommon.ToBytes(13) >> 30,
			DiskTypeId:       s2Micro16hdd.DiskTypeId,
		},
		"DiskSizeAutoscalingMongod": &mongodb.DiskSizeAutoscaling{
			DiskSizeLimit:           &wrapperspb.Int64Value{Value: (s2Small26hdd.DiskSize * 2) >> 30},
			EmergencyUsageThreshold: &wrapperspb.Int64Value{Value: 90},
		},
		"SecurityGroupIds": []string{"${yandex_vpc_security_group.sg-x.id}"},
		"MaintenanceWindow": map[string]interface{}{
			"Type": "WEEKLY",
			"Day":  "FRI",
			"Hour": 20,
		},
	}
}

func create8_0V0ConfigData() map[string]interface{} {
	return map[string]interface{}{
		"Version":     "8.0",
		"ClusterName": acctest.RandomWithPrefix("test-acc-tf-mongodb"),
		"Environment": "PRESTABLE",
		"Mongod":      map[string]interface{}{},
		"Mongos":      map[string]interface{}{},
		"MongoCfg":    map[string]interface{}{},
		"Databases":   []string{"testdb"},
		"Users": []*mongodb.UserSpec{
			{
				Name:     "john",
				Password: "password",
				Permissions: []*mongodb.Permission{
					{
						DatabaseName: "testdb",
					},
				},
			},
		},
		"Resources": &mongodb.Resources{
			ResourcePresetId: s2Small26hdd.ResourcePresetId,
			DiskSize:         s2Small26hdd.DiskSize >> 30,
			DiskTypeId:       s2Small26hdd.DiskTypeId,
		},
		"SecurityGroupIds": []string{"${yandex_vpc_security_group.sg-x.id}"},
		"MaintenanceWindow": map[string]interface{}{
			"Type": "WEEKLY",
			"Day":  "FRI",
			"Hour": 20,
		},
	}
}

// 3 tests for check backward compatibility and upgrade to new resources
func TestAccMDBMongoDBCluster_8_0NotShardedV0(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	configData := create8_0V0ConfigData()
	configData["Hosts"] = mongoHosts
	clusterName := configData["ClusterName"].(string)
	version := configData["Version"].(string)

	var testCluster mongodb.Cluster
	folderID := acceptance.FolderID()

	newResourcesV0 := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(28),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}

	newResourcesV1 := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(28),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(
			suite.testAccCheckMDBMongoDBClusterDestroy,
			vpcfixtures.CheckNetworkDestroy(acceptance.PluginSDKConfigFunc(t)),
		),
		Steps: []resource.TestStep{
			// Create
			{
				Config: makeConfig(t, &configData, nil),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					testAccCheckMDBMongoDBClusterHasRightVersion(&testCluster, version),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"Resources": &s2Small26hdd,
					}),
				),
			},
			{ // Update resources
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"Resources": &mongodb.Resources{
						ResourcePresetId: newResourcesV0.ResourcePresetId,
						DiskSize:         newResourcesV0.DiskSize >> 30,
						DiskTypeId:       newResourcesV0.DiskTypeId,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 2),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"Resources": &newResourcesV0,
					}),
				),
			},
			{ // Migrate resources v0 to v1
				Config: func() string {
					delete(configData, "Resources")
					return makeConfig(t, &configData, &map[string]interface{}{
						"ResourcesMongod": &mongodb.Resources{
							ResourcePresetId: newResourcesV1.ResourcePresetId,
							DiskSize:         newResourcesV1.DiskSize >> 30,
							DiskTypeId:       newResourcesV1.DiskTypeId,
						},
					})
				}(),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 2),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod": &newResourcesV1,
					}),
				),
			},
			mdbMongoDBClusterImportStep(),
		},
	})
}

func TestAccMDBMongoDBCluster_8_0ShardedCfgV0(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	configData := create8_0V0ConfigData()
	configData["Hosts"] = shardedMongoCfgHosts
	clusterName := configData["ClusterName"].(string)
	version := configData["Version"].(string)

	var testCluster mongodb.Cluster
	folderID := acceptance.FolderID()

	newResources := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(27),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}
	newResourcesMongodV1 := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(27),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}
	newResourcesMongosV1 := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(29),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}
	newResourcesMongoCfgV1 := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(30),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(
			suite.testAccCheckMDBMongoDBClusterDestroy,
			vpcfixtures.CheckNetworkDestroy(acceptance.PluginSDKConfigFunc(t)),
		),
		Steps: []resource.TestStep{
			// Create
			{
				Config: makeConfig(t, &configData, nil),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 7),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					testAccCheckMDBMongoDBClusterHasRightVersion(&testCluster, version),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"Resources": &s2Small26hdd,
					}),
				),
			},
			{ // Update resources
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"Resources": &mongodb.Resources{
						ResourcePresetId: newResources.ResourcePresetId,
						DiskSize:         newResources.DiskSize >> 30,
						DiskTypeId:       newResources.DiskTypeId,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 7),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod":   &newResources,
						"ResourcesMongoCfg": &s2Small26hdd,
						"ResourcesMongos":   &s2Small26hdd,
					}),
				),
			},
			{ // Migrate to resources V1
				Config: func() string {
					delete(configData, "Resources")
					return makeConfig(t, &configData, &map[string]interface{}{
						"ResourcesMongod": &mongodb.Resources{
							ResourcePresetId: newResourcesMongodV1.ResourcePresetId,
							DiskSize:         newResourcesMongodV1.DiskSize >> 30,
							DiskTypeId:       newResourcesMongodV1.DiskTypeId,
						},
						"ResourcesMongos": &mongodb.Resources{
							ResourcePresetId: newResourcesMongosV1.ResourcePresetId,
							DiskSize:         newResourcesMongosV1.DiskSize >> 30,
							DiskTypeId:       newResourcesMongosV1.DiskTypeId,
						},
						"ResourcesMongoCfg": &mongodb.Resources{
							ResourcePresetId: newResourcesMongoCfgV1.ResourcePresetId,
							DiskSize:         newResourcesMongoCfgV1.DiskSize >> 30,
							DiskTypeId:       newResourcesMongoCfgV1.DiskTypeId,
						},
					})
				}(),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 7),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod":   &newResourcesMongodV1,
						"ResourcesMongos":   &newResourcesMongosV1,
						"ResourcesMongoCfg": &newResourcesMongoCfgV1,
					}),
				),
			},
			// Update disk size autoscaling
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"DiskSizeAutoscalingMongod": &mongodb.DiskSizeAutoscaling{
						DiskSizeLimit:           &wrapperspb.Int64Value{Value: 31},
						PlannedUsageThreshold:   &wrapperspb.Int64Value{Value: 80},
						EmergencyUsageThreshold: &wrapperspb.Int64Value{Value: 90},
					},
					"DiskSizeAutoscalingMongos": &mongodb.DiskSizeAutoscaling{
						DiskSizeLimit:           &wrapperspb.Int64Value{Value: 32},
						PlannedUsageThreshold:   &wrapperspb.Int64Value{Value: 81},
						EmergencyUsageThreshold: &wrapperspb.Int64Value{Value: 91},
					},
					"DiskSizeAutoscalingMongoCfg": &mongodb.DiskSizeAutoscaling{
						DiskSizeLimit:           &wrapperspb.Int64Value{Value: 33},
						PlannedUsageThreshold:   &wrapperspb.Int64Value{Value: 82},
						EmergencyUsageThreshold: &wrapperspb.Int64Value{Value: 92},
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 7),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"DiskSizeAutoscalingMongod": &mongodb.DiskSizeAutoscaling{
							DiskSizeLimit:           &wrapperspb.Int64Value{Value: sdkcommon.ToBytes(31)},
							PlannedUsageThreshold:   &wrapperspb.Int64Value{Value: 80},
							EmergencyUsageThreshold: &wrapperspb.Int64Value{Value: 90},
						},
						"DiskSizeAutoscalingMongos": &mongodb.DiskSizeAutoscaling{
							DiskSizeLimit:           &wrapperspb.Int64Value{Value: sdkcommon.ToBytes(32)},
							PlannedUsageThreshold:   &wrapperspb.Int64Value{Value: 81},
							EmergencyUsageThreshold: &wrapperspb.Int64Value{Value: 91},
						},
						"DiskSizeAutoscalingMongoCfg": &mongodb.DiskSizeAutoscaling{
							DiskSizeLimit:           &wrapperspb.Int64Value{Value: sdkcommon.ToBytes(33)},
							PlannedUsageThreshold:   &wrapperspb.Int64Value{Value: 82},
							EmergencyUsageThreshold: &wrapperspb.Int64Value{Value: 92},
						},
					}),
				),
			},
			mdbMongoDBClusterImportStep(),
			// Decrease disk size with autoscaling
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"ResourcesMongod": &mongodb.Resources{
						DiskSize:         25,
						ResourcePresetId: "s2.medium",
						DiskTypeId:       s2Small26hdd.DiskTypeId,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 7),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod": &mongodb.Resources{
							ResourcePresetId: "s2.medium",
							DiskSize:         sdkcommon.ToBytes(27),
							DiskTypeId:       s2Small26hdd.DiskTypeId,
						},
						"ResourcesMongos":   &newResourcesMongosV1,
						"ResourcesMongoCfg": &newResourcesMongoCfgV1,
					}),
				),
			},
			mdbMongoDBClusterImportStep(),
		},
	})
}

func TestAccMDBMongoDBCluster_8_0ShardedInfraV0(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	configData := create8_0V0ConfigData()
	configData["Hosts"] = shardedMongoInfraHosts
	clusterName := configData["ClusterName"].(string)
	version := configData["Version"].(string)

	var testCluster mongodb.Cluster
	folderID := acceptance.FolderID()

	newResources := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(27),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}

	newResourcesMongodV1 := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(29),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}

	newResourcesMongoInfraV1 := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(28),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(
			suite.testAccCheckMDBMongoDBClusterDestroy,
			vpcfixtures.CheckNetworkDestroy(acceptance.PluginSDKConfigFunc(t)),
		),
		Steps: []resource.TestStep{
			// Create
			{
				Config: makeConfig(t, &configData, nil),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 5),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					testAccCheckMDBMongoDBClusterHasRightVersion(&testCluster, version),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"Resources": &s2Small26hdd,
					}),
				),
			},
			{ // Update resources
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"Resources": &mongodb.Resources{
						ResourcePresetId: newResources.ResourcePresetId,
						DiskSize:         newResources.DiskSize >> 30,
						DiskTypeId:       newResources.DiskTypeId,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 5),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod":     &newResources,
						"ResourcesMongoInfra": &s2Small26hdd,
					}),
				),
			},
			{ // Migrate to resources V1
				Config: func() string {
					delete(configData, "Resources")
					return makeConfig(t, &configData, &map[string]interface{}{
						"ResourcesMongod": &mongodb.Resources{
							ResourcePresetId: newResourcesMongodV1.ResourcePresetId,
							DiskSize:         newResourcesMongodV1.DiskSize >> 30,
							DiskTypeId:       newResourcesMongodV1.DiskTypeId,
						},
						"ResourcesMongoInfra": &mongodb.Resources{
							ResourcePresetId: newResourcesMongoInfraV1.ResourcePresetId,
							DiskSize:         newResourcesMongoInfraV1.DiskSize >> 30,
							DiskTypeId:       newResourcesMongoInfraV1.DiskTypeId,
						},
					})
				}(),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 5),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod":     &newResourcesMongodV1,
						"ResourcesMongoInfra": &newResourcesMongoInfraV1,
					}),
				),
			},
			mdbMongoDBClusterImportStep(),
		},
	})
}

func TestAccMDBMongoDBCluster_8_0NotShardedV1(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	configData := create8_0V1ConfigData()
	delete(configData, "ResourcesMongos")
	delete(configData, "ResourcesMongoCfg")
	delete(configData, "ResourcesMongoInfra")
	configData["Hosts"] = mongoHosts
	clusterName := configData["ClusterName"].(string)
	version := configData["Version"].(string)

	var testCluster mongodb.Cluster
	folderID := acceptance.FolderID()

	newResources := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(30),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(
			suite.testAccCheckMDBMongoDBClusterDestroy,
			vpcfixtures.CheckNetworkDestroy(acceptance.PluginSDKConfigFunc(t)),
		),
		Steps: []resource.TestStep{
			// Create
			{
				Config: makeConfig(t, &configData, nil),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					testAccCheckMDBMongoDBClusterHasRightVersion(&testCluster, version),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod": &s2Small26hdd,
					}),
					suite.testAccCheckMDBMongoDBClusterHasDatabases(mongodbResourceFoo, []string{"testdb"}),
					suite.testAccCheckMDBMongoDBClusterHasUsers(mongodbResourceFoo, map[string][]string{"john": {"testdb"}}),
					statecheck.CheckCreatedAtAttr(mongodbResourceFoo),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "security_group_ids.#", "1"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.max_incoming_connections"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.compressors"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.mode"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.slow_op_threshold"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.slow_op_sample_rate"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.wired_tiger.0.block_compressor"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.wired_tiger.0.prefix_compression"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.journal.0.commit_interval"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.enable_flow_control"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.min_snapshot_history_window_in_seconds"),
				),
			},
			mdbMongoDBClusterImportStep(),
			{ // Update resources
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"ResourcesMongod": &mongodb.Resources{
						ResourcePresetId: newResources.ResourcePresetId,
						DiskSize:         newResources.DiskSize >> 30,
						DiskTypeId:       newResources.DiskTypeId,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 2),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod": &newResources,
					}),
				),
			},
			mdbMongoDBClusterImportStep(),
			{ // Update resources
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"Mongod": map[string]interface{}{
						"Net": map[string]interface{}{
							"MaxConnections": 1100,
							"Compressors":    []string{"\"ZLIB\""},
						},
						"SetParameter": map[string]interface{}{
							"EnableFlowControl":                     true,
							"AuditAuthorizationSuccess":             true,
							"MinSnapshotHistoryWindowInSeconds":     300,
							"FlowControlTargetLagSeconds":           3,
							"FlowControlWarnThresholdSeconds":       5,
							"MigrateCloneInsertionBatchDelayMs":     7,
							"MigrateCloneInsertionBatchSize":        11,
							"OrphanCleanupDelaySecs":                13,
							"PersistedChunkCacheUpdateMaxBatchSize": 17,
							"RangeDeleterBatchDelayMs":              19,
							"RangeDeleterBatchSize":                 23,
							"MirrorReads": map[string]interface{}{
								"SamplingRate": 0.2,
								"MaxTimeMs":    2500,
							},
						},
						"OperationProfiling": map[string]interface{}{
							"Mode":         "ALL",
							"OpThreshold":  1000,
							"OpSampleRate": 0.5,
						},
						"Storage": map[string]interface{}{
							"WiredTiger": map[string]interface{}{
								"Compressor":        "ZLIB",
								"PrefixCompression": false,
							},
							"Journal": map[string]interface{}{
								"CommitInterval": 404,
							},
						},
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.max_incoming_connections", "1100"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.compressors.0", "ZLIB"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.compressors.#", "1"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.mode", "ALL"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.slow_op_threshold", "1000"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.slow_op_sample_rate", "0.5"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.wired_tiger.0.block_compressor", "ZLIB"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.wired_tiger.0.prefix_compression", "false"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.journal.0.commit_interval", "404"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.enable_flow_control", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.min_snapshot_history_window_in_seconds", "300"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.flow_control_target_lag_seconds", "3"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.flow_control_warn_threshold_seconds", "5"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.migrate_clone_insertion_batch_delay_ms", "7"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.migrate_clone_insertion_batch_size", "11"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.orphan_cleanup_delay_secs", "13"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.persisted_chunk_cache_update_max_batch_size", "17"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.range_deleter_batch_delay_ms", "19"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.range_deleter_batch_size", "23"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.mirror_reads.0.sampling_rate", "0.2"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.mirror_reads.0.max_time_ms", "2500"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.audit_authorization_success", "true"),
				),
			},
			mdbMongoDBClusterImportStep(),
		},
	})
}

// Test function for debug plan changes
// can use
//
//	ConfigPlanChecks: resource.ConfigPlanChecks{
//		PreApply: []plancheck.PlanCheck{
//			logPlanCheck{},
//		},
//	},
type logPlanCheck struct{}

func (l logPlanCheck) CheckPlan(ctx context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	fmt.Println("=== TERRAFORM PLAN ===")
	for _, rc := range req.Plan.ResourceChanges {
		fmt.Printf("Resource: %s, Actions: %v\n", rc.Address, rc.Change.Actions)
		if rc.Change.Before != nil {
			beforeJSON, _ := json.MarshalIndent(rc.Change.Before, "", "  ")
			fmt.Printf("Before: %s\n", string(beforeJSON))
		}
		if rc.Change.After != nil {
			afterJSON, _ := json.MarshalIndent(rc.Change.After, "", "  ")
			fmt.Printf("After: %s\n", string(afterJSON))
		}
	}
	fmt.Println("=== END TERRAFORM PLAN ===")
}

func TestAccMDBMongoDBCluster_8_0ShardedCfgV1(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	configData := create8_0V1ConfigData()
	delete(configData, "ResourcesMongoInfra")
	configData["Hosts"] = shardedMongoCfgHosts
	clusterName := configData["ClusterName"].(string)
	version := configData["Version"].(string)

	var testCluster mongodb.Cluster
	folderID := acceptance.FolderID()

	oldResourcesMongos := mongodb.Resources{
		ResourcePresetId: s2Micro16hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(12),
		DiskTypeId:       s2Micro16hdd.DiskTypeId,
	}
	oldResourcesMongoCfg := mongodb.Resources{
		ResourcePresetId: s2Micro16hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(11),
		DiskTypeId:       s2Micro16hdd.DiskTypeId,
	}

	newResourcesMongod := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(28),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}
	newResourcesMongos := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(29),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}
	newResourcesMongoCfg := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(30),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(
			suite.testAccCheckMDBMongoDBClusterDestroy,
			vpcfixtures.CheckNetworkDestroy(acceptance.PluginSDKConfigFunc(t)),
		),
		Steps: []resource.TestStep{
			// Create
			{
				Config: makeConfig(t, &configData, nil),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 7),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					testAccCheckMDBMongoDBClusterHasRightVersion(&testCluster, version),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod":   &s2Small26hdd,
						"ResourcesMongos":   &oldResourcesMongos,
						"ResourcesMongoCfg": &oldResourcesMongoCfg,
					}),
					suite.testAccCheckMDBMongoDBClusterHasDatabases(mongodbResourceFoo, []string{"testdb"}),
					suite.testAccCheckMDBMongoDBClusterHasUsers(mongodbResourceFoo, map[string][]string{"john": {"testdb"}}),
					statecheck.CheckCreatedAtAttr(mongodbResourceFoo),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "security_group_ids.#", "1"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.max_incoming_connections"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.compressors"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.mode"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.slow_op_threshold"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.slow_op_sample_rate"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.wired_tiger.0.block_compressor"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.wired_tiger.0.prefix_compression"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.journal.0.commit_interval"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.enable_flow_control"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.min_snapshot_history_window_in_seconds"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.net.0.max_incoming_connections"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.net.0.compressors"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.net.0.max_incoming_connections"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.operation_profiling.0.mode"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.operation_profiling.0.slow_op_threshold"),
				),
			},
			mdbMongoDBClusterImportStep(),
			{ // Update resources
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"ResourcesMongod": &mongodb.Resources{
						ResourcePresetId: newResourcesMongod.ResourcePresetId,
						DiskSize:         newResourcesMongod.DiskSize >> 30,
						DiskTypeId:       newResourcesMongod.DiskTypeId,
					},
					"ResourcesMongos": &mongodb.Resources{
						ResourcePresetId: newResourcesMongos.ResourcePresetId,
						DiskSize:         newResourcesMongos.DiskSize >> 30,
						DiskTypeId:       newResourcesMongos.DiskTypeId,
					},
					"ResourcesMongoCfg": &mongodb.Resources{
						ResourcePresetId: newResourcesMongoCfg.ResourcePresetId,
						DiskSize:         newResourcesMongoCfg.DiskSize >> 30,
						DiskTypeId:       newResourcesMongoCfg.DiskTypeId,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 7),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod":   &newResourcesMongod,
						"ResourcesMongos":   &newResourcesMongos,
						"ResourcesMongoCfg": &newResourcesMongoCfg,
					}),
				),
			},
			mdbMongoDBClusterImportStep(),
			{ // Update mongod, mongos, mongocfg configs
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"Mongod": map[string]interface{}{
						"Net": map[string]interface{}{
							"MaxConnections": 1100,
							"Compressors":    []string{"\"ZLIB\""},
						},
						"SetParameter": map[string]interface{}{
							"EnableFlowControl":                 true,
							"MinSnapshotHistoryWindowInSeconds": 300,
						},
						"OperationProfiling": map[string]interface{}{
							"Mode":         "ALL",
							"OpThreshold":  1000,
							"OpSampleRate": 0.5,
						},
						"Storage": map[string]interface{}{
							"WiredTiger": map[string]interface{}{
								"Compressor":        "ZLIB",
								"PrefixCompression": false,
								"CacheSize":         66.6,
							},
							"Journal": map[string]interface{}{
								"CommitInterval": 404,
							},
						},
						"Oplog": map[string]interface{}{
							"MaxSizePercent":    35,
							"MinRetentionHours": 10.5,
						},
						"ChainingAllowed": true,
					},
					"Mongos": map[string]interface{}{
						"Net": map[string]interface{}{
							"MaxConnections": 1101,
							"Compressors":    []string{"\"ZLIB\""},
						},
						"ChunkSize": 1020,
						"AuditLog": map[string]interface{}{
							"Filter": "{\"atype\": {\"$in\": [\"createCollection\", \"dropCollection\"]}}",
						},
						"SetParameter": map[string]interface{}{
							"AuditAuthorizationSuccess":                                   true,
							"ReadHedgingMode":                                             "off",
							"ShardingTaskExecutorPoolMaxSize":                             20,
							"ShardingTaskExecutorPoolMaxConnecting":                       20,
							"ShardingTaskExecutorPoolMinSize":                             2,
							"ShardingTaskExecutorPoolReplicaSetMatching":                  "matchPrimaryNode",
							"ShardingTaskExecutorPoolHostTimeoutMs":                       202,
							"ShardingTaskExecutorPoolRefreshRequirementMs":                101,
							"ShardingTaskExecutorPoolRefreshTimeoutMs":                    100,
							"ShardingTaskExecutorPoolMaxSizeForConfigServers":             100,
							"ShardingTaskExecutorPoolMinSizeForConfigServers":             100,
							"WarmMinConnectionsInShardingTaskExecutorPoolOnStartup":       false,
							"WarmMinConnectionsInShardingTaskExecutorPoolOnStartupWaitMs": 100,
						},
						"OperationProfiling": map[string]interface{}{
							"OpThreshold":  500,
							"OpSampleRate": 0.7,
						},
					},
					"MongoCfg": map[string]interface{}{
						"OperationProfiling": map[string]interface{}{
							"Mode":        "SLOW_OP",
							"OpThreshold": 1024,
						},
						"Net": map[string]interface{}{
							"MaxConnections": 1102,
						},
						"SetParameter": map[string]interface{}{
							"EnableFlowControl":         true,
							"AuditAuthorizationSuccess": true,
						},
						"AuditLog": map[string]interface{}{
							"Filter": "{\"atype\": {\"$in\": [\"createCollection\", \"dropCollection\"]}}",
						},
						"Oplog": map[string]interface{}{
							"MaxSizePercent":    40,
							"MinRetentionHours": 14.25,
						},
						"ChainingAllowed": true,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 7),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.max_incoming_connections", "1100"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.compressors.0", "ZLIB"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.compressors.#", "1"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.mode", "ALL"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.slow_op_threshold", "1000"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.slow_op_sample_rate", "0.5"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.wired_tiger.0.block_compressor", "ZLIB"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.wired_tiger.0.prefix_compression", "false"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.journal.0.commit_interval", "404"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.enable_flow_control", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.min_snapshot_history_window_in_seconds", "300"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.chaining_allowed", "true"),

					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.net.0.max_incoming_connections", "1101"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.net.0.compressors.0", "ZLIB"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.net.0.compressors.#", "1"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.chunk_size", "1020"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.audit_log.0.filter", "{\"atype\": {\"$in\": [\"createCollection\", \"dropCollection\"]}}"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.audit_authorization_success", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.read_hedging_mode", "off"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.sharding_task_executor_pool_max_size", "20"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.sharding_task_executor_pool_max_connecting", "20"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.sharding_task_executor_pool_min_size", "2"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.sharding_task_executor_pool_replica_set_matching", "matchPrimaryNode"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.sharding_task_executor_pool_host_timeout_ms", "202"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.sharding_task_executor_pool_refresh_requirement_ms", "101"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.sharding_task_executor_pool_refresh_timeout_ms", "100"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.warm_min_connections_in_sharding_task_executor_pool_on_startup", "false"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.warm_min_connections_in_sharding_task_executor_pool_on_startup_wait_ms", "100"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.sharding_task_executor_pool_max_size_for_config_servers", "100"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.set_parameter.0.sharding_task_executor_pool_min_size_for_config_servers", "100"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.audit_log.0.filter", "{\"atype\": {\"$in\": [\"createCollection\", \"dropCollection\"]}}"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.operation_profiling.0.slow_op_threshold", "500"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.operation_profiling.0.slow_op_sample_rate", "0.7"),

					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.net.0.max_incoming_connections", "1102"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.operation_profiling.0.mode", "SLOW_OP"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.operation_profiling.0.slow_op_threshold", "1024"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.audit_log.0.filter", "{\"atype\": {\"$in\": [\"createCollection\", \"dropCollection\"]}}"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.oplog.0.max_size_percent", "40"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.oplog.0.min_retention_hours", "14.25"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.chaining_allowed", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.set_parameter.0.enable_flow_control", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.set_parameter.0.audit_authorization_success", "true"),
				),
			},
			mdbMongoDBClusterImportStep(),
			{ // Update mongod, mongos, mongocfg configs
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"Mongod": map[string]interface{}{
						"Net":                nil,
						"OperationProfiling": nil,
						"Storage":            nil,
						"SetParameter":       nil,
					},
					"Mongos": map[string]interface{}{
						"Net":                nil,
						"OperationProfiling": nil,
					},
					"MongoCfg": map[string]interface{}{
						"Net":                nil,
						"OperationProfiling": nil,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 7),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.#", "0"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.#", "0"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.#", "0"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.#", "0"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.net.#", "0"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.operation_profiling.#", "0"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.net.#", "0"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.operation_profiling.#", "0"),
				),
			},
			mdbMongoDBClusterImportStep(),
		},
	})
}

func TestAccMDBMongoDBCluster_8_0ShardedInfraV1(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	configData := create8_0V1ConfigData()
	delete(configData, "ResourcesMongos")
	delete(configData, "ResourcesMongoCfg")
	configData["Hosts"] = shardedMongoInfraHosts
	clusterName := configData["ClusterName"].(string)
	version := configData["Version"].(string)

	var testCluster mongodb.Cluster
	folderID := acceptance.FolderID()

	oldResourcesMongoInfra := mongodb.Resources{
		ResourcePresetId: s2Micro16hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(13),
		DiskTypeId:       s2Micro16hdd.DiskTypeId,
	}

	newResourcesMongod := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(29),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}
	newResourcesMongoInfra := mongodb.Resources{
		ResourcePresetId: s2Small26hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(28),
		DiskTypeId:       s2Small26hdd.DiskTypeId,
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(
			suite.testAccCheckMDBMongoDBClusterDestroy,
			vpcfixtures.CheckNetworkDestroy(acceptance.PluginSDKConfigFunc(t)),
		),
		Steps: []resource.TestStep{
			// Create
			{
				Config: makeConfig(t, &configData, nil),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 5),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					testAccCheckMDBMongoDBClusterHasRightVersion(&testCluster, version),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod":     &s2Small26hdd,
						"ResourcesMongoInfra": &oldResourcesMongoInfra,
					}),
					suite.testAccCheckMDBMongoDBClusterHasDatabases(mongodbResourceFoo, []string{"testdb"}),
					suite.testAccCheckMDBMongoDBClusterHasUsers(mongodbResourceFoo, map[string][]string{"john": {"testdb"}}),
					statecheck.CheckCreatedAtAttr(mongodbResourceFoo),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "security_group_ids.#", "1"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.max_incoming_connections"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.compressors"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.mode"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.slow_op_threshold"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.slow_op_sample_rate"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.wired_tiger.0.block_compressor"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.wired_tiger.0.prefix_compression"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.journal.0.commit_interval"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.enable_flow_control"),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.min_snapshot_history_window_in_seconds"),
				),
			},
			{ // Update resources
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"ResourcesMongod": &mongodb.Resources{
						ResourcePresetId: newResourcesMongod.ResourcePresetId,
						DiskSize:         newResourcesMongod.DiskSize >> 30,
						DiskTypeId:       newResourcesMongod.DiskTypeId,
					},
					"ResourcesMongoInfra": &mongodb.Resources{
						ResourcePresetId: newResourcesMongoInfra.ResourcePresetId,
						DiskSize:         newResourcesMongoInfra.DiskSize >> 30,
						DiskTypeId:       newResourcesMongoInfra.DiskTypeId,
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 5),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod":     &newResourcesMongod,
						"ResourcesMongoInfra": &newResourcesMongoInfra,
					}),
				),
			},
			mdbMongoDBClusterImportStep(),
			// todo: add test on mongos and mongocfg config after add functionality to public api
			{ // Update resources
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"Mongod": map[string]interface{}{
						"Net": map[string]interface{}{
							"MaxConnections": 1100,
							"Compressors":    []string{"\"DISABLED\""},
						},
						"SetParameter": map[string]interface{}{
							"EnableFlowControl":                 true,
							"MinSnapshotHistoryWindowInSeconds": 300,
						},
						"OperationProfiling": map[string]interface{}{
							"Mode":         "ALL",
							"OpThreshold":  1000,
							"OpSampleRate": 0.5,
						},
						"Storage": map[string]interface{}{
							"WiredTiger": map[string]interface{}{
								"Compressor":        "ZLIB",
								"PrefixCompression": false,
							},
							"Journal": map[string]interface{}{
								"CommitInterval": 404,
							},
						},
					},
					"Mongos": map[string]interface{}{
						"Net": map[string]interface{}{
							"MaxConnections": 1101,
						},
						"OperationProfiling": map[string]interface{}{
							"OpThreshold":  500,
							"OpSampleRate": 0.7,
						},
					},
					"MongoCfg": map[string]interface{}{
						"OperationProfiling": map[string]interface{}{
							"OpThreshold": 1000,
						},
					},
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 5),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.max_incoming_connections", "1100"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.compressors.0", "DISABLED"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.net.0.compressors.#", "1"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.mode", "ALL"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.slow_op_threshold", "1000"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.operation_profiling.0.slow_op_sample_rate", "0.5"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.wired_tiger.0.block_compressor", "ZLIB"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.wired_tiger.0.prefix_compression", "false"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.storage.0.journal.0.commit_interval", "404"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.enable_flow_control", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongod.0.set_parameter.0.min_snapshot_history_window_in_seconds", "300"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.net.0.max_incoming_connections", "1101"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.operation_profiling.0.slow_op_threshold", "500"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongos.0.operation_profiling.0.slow_op_sample_rate", "0.7"),
					resource.TestCheckResourceAttr(mongodbResourceFoo,
						"cluster_config.0.mongocfg.0.operation_profiling.0.slow_op_threshold", "1000"),
				),
			},
			mdbMongoDBClusterImportStep(),
		},
	})
}

func TestAccMDBMongoDBCluster_enableSharding(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	configData := create8_0V1ConfigData()
	delete(configData, "ResourcesMongos")
	delete(configData, "ResourcesMongoCfg")
	delete(configData, "ResourcesMongoInfra")
	configData["Hosts"] = mongoHosts
	clusterName := configData["ClusterName"].(string)
	version := configData["Version"].(string)

	resourcesMongoInfra := mongodb.Resources{
		ResourcePresetId: s2Micro16hdd.ResourcePresetId,
		DiskSize:         sdkcommon.ToBytes(13),
		DiskTypeId:       s2Micro16hdd.DiskTypeId,
	}

	var testCluster mongodb.Cluster
	folderID := acceptance.FolderID()

	updateHosts := []mongodb.Host{
		{
			ZoneId:    "ru-central1-a",
			SubnetId:  "${yandex_vpc_subnet.foo.id}",
			Type:      mongodb.Host_MONGOD,
			ShardName: "rs02",
		},
		{
			ZoneId:   "ru-central1-a",
			SubnetId: "${yandex_vpc_subnet.foo.id}",
			Type:     mongodb.Host_MONGOINFRA,
		},
		{
			ZoneId:   "ru-central1-d",
			SubnetId: "${yandex_vpc_subnet.bar.id}",
			Type:     mongodb.Host_MONGOINFRA,
		},
		{
			ZoneId:   "ru-central1-a",
			SubnetId: "${yandex_vpc_subnet.foo.id}",
			Type:     mongodb.Host_MONGOINFRA,
		},
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(
			suite.testAccCheckMDBMongoDBClusterDestroy,
			vpcfixtures.CheckNetworkDestroy(acceptance.PluginSDKConfigFunc(t)),
		),
		Steps: []resource.TestStep{
			// Create
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"ClusterDescription": "enableSharding",
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					testAccCheckMDBMongoDBClusterHasRightVersion(&testCluster, version),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod": &s2Small26hdd,
					}),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "sharded", "false"),
				),
			},
			mdbMongoDBClusterImportStep(),
			// EnableSharding
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"ResourcesMongoInfra": &mongodb.Resources{
						ResourcePresetId: resourcesMongoInfra.ResourcePresetId,
						DiskSize:         resourcesMongoInfra.DiskSize >> 30,
						DiskTypeId:       resourcesMongoInfra.DiskTypeId,
					},
					"Hosts": shardedMongoInfraHosts,
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 5),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					testAccCheckMDBMongoDBClusterHasRightVersion(&testCluster, version),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod": &s2Small26hdd,
						"ResourcesMongoInfra": &mongodb.Resources{
							ResourcePresetId: resourcesMongoInfra.ResourcePresetId,
							DiskSize:         resourcesMongoInfra.DiskSize,
							DiskTypeId:       resourcesMongoInfra.DiskTypeId,
						},
					}),
					suite.testAccCheckMDBMongoDBClusterHasShards(mongodbResourceFoo, []string{"rs01"}),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "sharded", "true"),
				),
			},
			mdbMongoDBClusterImportStep(),
			// delete and add shard
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"ResourcesMongoInfra": &mongodb.Resources{
						ResourcePresetId: resourcesMongoInfra.ResourcePresetId,
						DiskSize:         resourcesMongoInfra.DiskSize >> 30,
						DiskTypeId:       resourcesMongoInfra.DiskTypeId,
					},
					"Hosts": updateHosts,
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &testCluster, 4),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					testAccCheckMDBMongoDBClusterHasRightVersion(&testCluster, version),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&testCluster, map[string]interface{}{
						"ResourcesMongod": &s2Small26hdd,
						"ResourcesMongoInfra": &mongodb.Resources{
							ResourcePresetId: resourcesMongoInfra.ResourcePresetId,
							DiskSize:         resourcesMongoInfra.DiskSize,
							DiskTypeId:       resourcesMongoInfra.DiskTypeId,
						},
					}),
					suite.testAccCheckMDBMongoDBClusterHasShards(mongodbResourceFoo, []string{"rs02"}),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "sharded", "true"),
				),
			},
			mdbMongoDBClusterImportStep(),
		},
	})
}

func TestAccMDBMongoDBCluster_restore(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	configData := createRestoreConfigData()
	clusterName := configData["ClusterName"].(string)

	var r mongodb.Cluster
	folderID := acceptance.FolderID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(
			suite.testAccCheckMDBMongoDBClusterDestroy,
			vpcfixtures.CheckNetworkDestroy(acceptance.PluginSDKConfigFunc(t)),
		),
		Steps: []resource.TestStep{
			{
				Config: makeConfig(t, &configData, nil),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "name", clusterName),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "folder_id", folderID),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.access.0.data_lens", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.access.0.data_transfer", "true"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "cluster_config.0.performance_diagnostics.0.enabled", "true"),
					testAccCheckMDBMongoDBClusterHasRightVersion(&r, configData["Version"].(string)),
					testAccCheckMDBMongoDBClusterHasMongodSpec(&r, map[string]interface{}{"Resources": &s2Micro16hdd}),
					suite.testAccCheckMDBMongoDBClusterHasDatabases(mongodbResourceFoo, []string{"db1"}),
					suite.testAccCheckMDBMongoDBClusterHasUsers(mongodbResourceFoo, map[string][]string{"user1": {"db1", "admin"}}),
					testAccCheckMDBMongoDBClusterContainsLabel(&r, "test_key", "test_value"),
					statecheck.CheckCreatedAtAttr(mongodbResourceFoo),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "security_group_ids.#", "1"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "maintenance_window.0.type", "ANYTIME"),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "deletion_protection", "true"),
				),
			},
			{
				Config: makeConfig(t, &configData, &map[string]interface{}{
					"DeletionProtection": "false",
				}),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 2),
					resource.TestCheckResourceAttr(mongodbResourceFoo, "deletion_protection", "false"),
				),
			},
		},
	})

}

func TestAccMDBMongoDBCluster_EncryptedDisk(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var r mongodb.Cluster
	mongoName := acctest.RandomWithPrefix("tf-mongodb-disk-encryption")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(suite.testAccCheckMDBMongoDBClusterDestroy, kmsfixtures.CheckSymmetricKeysDestroy(func() (kmsfixtures.SymmetricKeyGetter, error) {
			config, err := acceptance.PluginSDKConfig(t)
			if err != nil {
				return nil, err
			}
			return kmssdk.NewSymmetricKeyClient(config.SDK), nil
		})),
		Steps: []resource.TestStep{
			// Create MongoDB Cluster with disk encryption
			{
				Config: testAccMDBMongoDBClusterDiskEncrypted(mongoName, "Encrypted MongoDB cluster"),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 1),
					resource.TestCheckResourceAttrSet(mongodbResourceFoo, "disk_encryption_key_id"),
				),
			},
			{
				ResourceName:            mongodbResourceFoo,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"user", "database"},
			},
		},
	})
}

func TestAccMDBMongoDBCluster_dropDiskEncryption(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var r mongodb.Cluster
	mongoName := acctest.RandomWithPrefix("tf-mongodb-drop-disk-encryption")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(suite.testAccCheckMDBMongoDBClusterDestroy, kmsfixtures.CheckSymmetricKeysDestroy(func() (kmsfixtures.SymmetricKeyGetter, error) {
			config, err := acceptance.PluginSDKConfig(t)
			if err != nil {
				return nil, err
			}
			return kmssdk.NewSymmetricKeyClient(config.SDK), nil
		})),
		Steps: []resource.TestStep{
			{
				Config: testAccMDBMongoDBClusterConfigRestoreDropEncryption(mongoName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 1),
					resource.TestCheckNoResourceAttr(mongodbResourceFoo, "disk_encryption_key_id"),
				),
			},
		},
	})
}

func TestAccMDBMongoDBCluster_addDiskEncryption(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	var r mongodb.Cluster
	mongoName := acctest.RandomWithPrefix("tf-mongodb-add-disk-encryption")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy: resource.ComposeTestCheckFunc(suite.testAccCheckMDBMongoDBClusterDestroy, kmsfixtures.CheckSymmetricKeysDestroy(func() (kmsfixtures.SymmetricKeyGetter, error) {
			config, err := acceptance.PluginSDKConfig(t)
			if err != nil {
				return nil, err
			}
			return kmssdk.NewSymmetricKeyClient(config.SDK), nil
		})),
		Steps: []resource.TestStep{
			{
				Config: testAccMDBMongoDBClusterConfigRestoreAddEncryption(mongoName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckMDBMongoDBClusterExists(mongodbResourceFoo, &r, 1),
					resource.TestCheckResourceAttrSet(mongodbResourceFoo, "disk_encryption_key_id"),
				),
			},
		},
	})
}

func (suite testSuite) testAccCheckMDBMongoDBClusterDestroy(s *terraform.State) error {
	config, configErr := acceptance.PluginSDKConfig(suite.t)
	if configErr != nil {
		return configErr
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != mongodbResourceType {
			continue
		}

		_, err := mongodbsdk.NewClusterClient(config.SDK).Get(context.Background(), &mongodb.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})

		if err == nil {
			return fmt.Errorf("MongoDB Cluster still exists")
		}
	}

	return nil
}

func (suite testSuite) testAccCheckMDBMongoDBClusterExists(n string, r *mongodb.Cluster, hosts int) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		found, err := mongodbsdk.NewClusterClient(config.SDK).Get(context.Background(), &mongodb.GetClusterRequest{
			ClusterId: rs.Primary.ID,
		})
		if err != nil {
			return err
		}

		if found.Id != rs.Primary.ID {
			return fmt.Errorf("MongoDB Cluster not found")
		}

		//goland:noinspection GoVetCopyLock (this comment suppress warning in Idea IDE about coping sync.Mutex)
		*r = *found

		resp, err := mongodbsdk.NewClusterClient(config.SDK).ListHosts(context.Background(), &mongodb.ListClusterHostsRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}

		if len(resp.Hosts) != hosts {
			return fmt.Errorf("Expected %d hosts, got %d", hosts, len(resp.Hosts))
		}

		return nil
	}
}

func testAccCheckMDBMongoDBClusterHasRightVersion(r *mongodb.Cluster, version string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if r.Config.Version != version {
			return fmt.Errorf("Expected version '%s', got '%s'", version, r.Config.Version)
		}

		return nil
	}
}

func testAccCheckMDBMongoDBClusterHasAutocompactConfig(r *mongodb.Cluster,
	expected *mongodb.AutoCompactConfig) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		ac := r.Config.GetAutocompactConfig()
		if ac == nil {
			return fmt.Errorf("Expected autocompact config to be set, got nil")
		}
		if ac.Enabled != expected.Enabled {
			return fmt.Errorf("Expected autocompact enabled '%t', got '%t'", expected.Enabled, ac.Enabled)
		}
		if ac.CompactionType != expected.CompactionType {
			return fmt.Errorf("Expected compaction type '%s', got '%s'", expected.CompactionType, ac.CompactionType)
		}
		if ac.GetTargetFreeSpace().GetValue() != expected.GetTargetFreeSpace().GetValue() {
			return fmt.Errorf("Expected target free space '%d', got '%d'",
				expected.GetTargetFreeSpace().GetValue(), ac.GetTargetFreeSpace().GetValue())
		}
		if ac.GetBloatPercent().GetValue() != expected.GetBloatPercent().GetValue() {
			return fmt.Errorf("Expected bloat percent '%f', got '%f'",
				expected.GetBloatPercent().GetValue(), ac.GetBloatPercent().GetValue())
		}

		return nil
	}
}

func supportTestResources(actual *mongodb.Resources, expected *mongodb.Resources) error {
	if expected == nil {
		return nil
	}
	if actual.ResourcePresetId != expected.ResourcePresetId {
		return fmt.Errorf("Expected resource preset id '%s', got '%s'",
			expected.ResourcePresetId, actual.ResourcePresetId)
	}
	if actual.DiskSize != expected.DiskSize {
		return fmt.Errorf("Expected size '%d', got '%d'", expected.DiskSize, actual.DiskSize)
	}

	if actual.DiskTypeId != expected.DiskTypeId {
		return fmt.Errorf("Expected disk type id '%s', got '%s'", expected.DiskTypeId, actual.DiskTypeId)
	}

	return nil
}

func supportTestDiskSizeAutoscaling(actual *mongodb.DiskSizeAutoscaling, expected *mongodb.DiskSizeAutoscaling) error {
	if expected == nil {
		return nil
	}
	if actual.DiskSizeLimit.GetValue() != expected.DiskSizeLimit.GetValue() {
		return fmt.Errorf("Expected disk size limit '%+v', got '%+v'",
			expected.DiskSizeLimit, actual.DiskSizeLimit)
	}
	if expected.PlannedUsageThreshold != nil && actual.PlannedUsageThreshold == nil {
		return fmt.Errorf("Expected non nil planned usage threshold")
	}
	if expected.PlannedUsageThreshold != nil && actual.PlannedUsageThreshold.GetValue() != expected.PlannedUsageThreshold.GetValue() {
		return fmt.Errorf("Expected planned usage threshold '%+v', got '%+v'", expected.PlannedUsageThreshold, actual.PlannedUsageThreshold)
	}
	if expected.EmergencyUsageThreshold != nil && actual.EmergencyUsageThreshold == nil {
		return fmt.Errorf("Expected non nil emergency usage threshold")
	}
	if expected.EmergencyUsageThreshold != nil && actual.EmergencyUsageThreshold.GetValue() != expected.EmergencyUsageThreshold.GetValue() {
		return fmt.Errorf("Expected emergency usage threshold '%+v', got '%+v'", expected.EmergencyUsageThreshold, actual.EmergencyUsageThreshold)
	}
	return nil
}

// toInt64 normalizes integer values coming from Terraform state or test
// literals, which may be either int or int64, into int64 so they can be
// safely compared against the protobuf int64 fields.
func toInt64(v interface{}) int64 {
	switch val := v.(type) {
	case int64:
		return val
	case int:
		return int64(val)
	default:
		panic(fmt.Sprintf("unexpected type %T for int64 value", v))
	}
}

func (suite testSuite) testAccCheckMDBMongoDBClusterHasHostParameters(n string, expected map[string]interface{}, count int) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		resp, err := mongodbsdk.NewClusterClient(config.SDK).ListHosts(context.Background(), &mongodb.ListClusterHostsRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}
		hosts := resp.Hosts

		matchCount := 0

		for _, host := range hosts {
			if expected == nil && host.HostParameters == nil {
				return nil
			}

			if host.HostParameters == nil {
				continue
			}
			if host.HostParameters.Hidden != expected["hidden"].(bool) {
				continue
			}
			if host.HostParameters.Priority != expected["priority"].(float64) {
				continue
			}
			if host.HostParameters.Votes != toInt64(expected["votes"]) {
				continue
			}
			if host.HostParameters.SecondaryDelaySecs != toInt64(expected["secondary_delay_secs"]) {
				continue
			}
			if maps.Equal(host.HostParameters.Tags, expected["tags"].(map[string]string)) {
				matchCount += 1
			}
		}
		if matchCount != count {
			return fmt.Errorf("found %v matching host parameters, expected %v", matchCount, count)
		}
		return nil
	}
}

func testAccCheckMDBMongoDBClusterHasMongodSpec(r *mongodb.Cluster, expected map[string]interface{}) resource.TestCheckFunc {
	var expectedResourcesMongod, expectedResourcesMongocfg, expectedResourcesMongos, expectedResourcesMongoinfra *mongodb.Resources
	if expectedResources, ok := expected["Resources"]; ok {
		expectedResourcesMongod = expectedResources.(*mongodb.Resources)
		expectedResourcesMongocfg = expectedResources.(*mongodb.Resources)
		expectedResourcesMongos = expectedResources.(*mongodb.Resources)
		expectedResourcesMongoinfra = expectedResources.(*mongodb.Resources)
	} else {
		if expectedResources, ok := expected["ResourcesMongod"]; ok {
			expectedResourcesMongod = expectedResources.(*mongodb.Resources)
		}
		if expectedResources, ok := expected["ResourcesMongos"]; ok {
			expectedResourcesMongos = expectedResources.(*mongodb.Resources)
		}
		if expectedResources, ok := expected["ResourcesMongoCfg"]; ok {
			expectedResourcesMongocfg = expectedResources.(*mongodb.Resources)
		}
		if expectedResources, ok := expected["ResourcesMongoInfra"]; ok {
			expectedResourcesMongoinfra = expectedResources.(*mongodb.Resources)
		}
	}

	var expectedDsaMongod, expectedDsaMongocfg, expectedDsaMongos, expectedDsaMongoinfra *mongodb.DiskSizeAutoscaling
	if expectedResources, ok := expected["DiskSizeAutoscalingMongod"]; ok {
		expectedDsaMongod = expectedResources.(*mongodb.DiskSizeAutoscaling)
	}
	if expectedResources, ok := expected["DiskSizeAutoscalingMongos"]; ok {
		expectedDsaMongos = expectedResources.(*mongodb.DiskSizeAutoscaling)
	}
	if expectedResources, ok := expected["DiskSizeAutoscalingMongoCfg"]; ok {
		expectedDsaMongocfg = expectedResources.(*mongodb.DiskSizeAutoscaling)
	}
	if expectedResources, ok := expected["DiskSizeAutoscalingMongoInfra"]; ok {
		expectedDsaMongoinfra = expectedResources.(*mongodb.DiskSizeAutoscaling)
	}

	return func(s *terraform.State) error {
		mongo := r.GetConfig().GetMongodbConfig()
		d := mongo.GetMongod()
		if d != nil {
			err := supportTestResources(d.Resources, expectedResourcesMongod)
			if err != nil {
				return err
			}
			err = supportTestDiskSizeAutoscaling(d.DiskSizeAutoscaling, expectedDsaMongod)
			if err != nil {
				return err
			}
			if expectedValue, ok := expected["AuditLogFilter"]; ok {
				actual := d.Config.UserConfig.AuditLog.Filter
				expected := expectedValue.(string)
				if actual != expected {
					return fmt.Errorf("Expected audit log filter '%s', got '%s'", expected, actual)
				}
			}
			if expectedValue, ok := expected["AuditAuthorizationSuccess"]; ok {
				expected := expectedValue.(bool)
				actual := d.Config.UserConfig.SetParameter.AuditAuthorizationSuccess.Value
				if actual != expected {
					return fmt.Errorf("Expected audit_authorization_success '%t', got '%t'", expected, actual)
				}
			}
		}

		mongos := mongo.GetMongos()
		if mongos != nil {
			err := supportTestResources(mongos.Resources, expectedResourcesMongos)
			if err != nil {
				return err
			}
			err = supportTestDiskSizeAutoscaling(mongos.DiskSizeAutoscaling, expectedDsaMongos)
			if err != nil {
				return err
			}
		}

		cfg := mongo.GetMongocfg()
		if cfg != nil {
			err := supportTestResources(cfg.Resources, expectedResourcesMongocfg)
			if err != nil {
				return err
			}
			err = supportTestDiskSizeAutoscaling(cfg.DiskSizeAutoscaling, expectedDsaMongocfg)
			if err != nil {
				return err
			}
		}

		infra := mongo.GetMongoinfra()
		if infra != nil {
			err := supportTestResources(infra.Resources, expectedResourcesMongoinfra)
			if err != nil {
				return err
			}
			err = supportTestDiskSizeAutoscaling(infra.DiskSizeAutoscaling, expectedDsaMongoinfra)
			if err != nil {
				return err
			}
		}
		return nil
	}
}

func testAccCheckMDBMongoDBClusterContainsLabel(r *mongodb.Cluster, key string, value string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		v, ok := r.Labels[key]
		if !ok {
			return fmt.Errorf("Expected label with key '%s' not found", key)
		}
		if v != value {
			return fmt.Errorf("Incorrect label value for key '%s': expected '%s' but found '%s'", key, value, v)
		}
		return nil
	}
}

func (suite testSuite) testAccCheckMDBMongoDBClusterHasUsers(r string, perms map[string][]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[r]
		if !ok {
			return fmt.Errorf("Not found: %s", r)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		resp, err := mongodbsdk.NewUserClient(config.SDK).List(context.Background(), &mongodb.ListUsersRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}
		users := resp.Users

		if len(users) != len(perms) {
			return fmt.Errorf("Expected %d users, found %d", len(perms), len(users))
		}

		for _, u := range users {
			ps, ok := perms[u.Name]
			if !ok {
				return fmt.Errorf("Unexpected user: %s", u.Name)
			}

			var ups []string
			for _, p := range u.Permissions {
				ups = append(ups, p.DatabaseName)
			}

			sort.Strings(ps)
			sort.Strings(ups)
			if fmt.Sprintf("%v", ps) != fmt.Sprintf("%v", ups) {
				return fmt.Errorf("User %s has wrong permissions, %v. Expected %v", u.Name, ups, ps)
			}
		}

		return nil
	}
}

func (suite testSuite) testAccCheckMDBMongoDBClusterHasDatabases(r string, databases []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[r]
		if !ok {
			return fmt.Errorf("Not found: %s", r)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		resp, err := mongodbsdk.NewDatabaseClient(config.SDK).List(context.Background(), &mongodb.ListDatabasesRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}
		var dbs []string
		for _, d := range resp.Databases {
			dbs = append(dbs, d.Name)
		}

		if len(dbs) != len(databases) {
			return fmt.Errorf("Expected %d dbs, found %d", len(databases), len(dbs))
		}

		sort.Strings(dbs)
		sort.Strings(databases)
		if fmt.Sprintf("%v", dbs) != fmt.Sprintf("%v", databases) {
			return fmt.Errorf("Cluster has wrong databases, %v. Expected %v", dbs, databases)
		}

		return nil
	}
}

func (suite testSuite) testAccCheckMDBMongoDBClusterHasShards(r string, shards []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[r]
		if !ok {
			return fmt.Errorf("Not found: %s", r)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID is set")
		}

		config, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}

		resp, err := mongodbsdk.NewClusterClient(config.SDK).ListShards(context.Background(), &mongodb.ListClusterShardsRequest{
			ClusterId: rs.Primary.ID,
			PageSize:  mdbsdkcommon.DefaultMDBPageSize,
		})
		if err != nil {
			return err
		}
		var shrds []string
		for _, d := range resp.Shards {
			shrds = append(shrds, d.Name)
		}

		if len(shrds) != len(shards) {
			return fmt.Errorf("Expected %d shards, found %d", len(shards), len(shrds))
		}

		sort.Strings(shrds)
		sort.Strings(shards)
		if fmt.Sprintf("%v", shrds) != fmt.Sprintf("%v", shards) {
			return fmt.Errorf("Cluster has wrong shards, %v. Expected %v", shrds, shards)
		}

		return nil
	}
}

func testAccMDBMongoDBClusterDiskEncrypted(name, desc string) string {
	return fmt.Sprintf(mongodbVPCDependencies+kmsfixtures.DiskEncryptionKeyResource+`
resource "yandex_mdb_mongodb_cluster" "foo" {
  name           = "%s"
  description    = "%s"
  environment    = "PRESTABLE"
  network_id     = "${yandex_vpc_network.foo.id}"

  cluster_config {
    version = "8.0"
  }

  resources_mongod {
    resource_preset_id = "s2.micro"
    disk_type_id       = "network-ssd"
    disk_size          = 16
  }

  host {
    zone_id   = "ru-central1-d"
    subnet_id = "${yandex_vpc_subnet.bar.id}"
  }

  disk_encryption_key_id = "${yandex_kms_symmetric_key.disk_encrypt.id}"
}
`, name, desc)
}

func testAccMDBMongoDBClusterConfigRestoreWithEncryption(clusterName string, backupId, diskEncryptionKeyId string) string {
	return fmt.Sprintf(mongodbVPCDependencies+`      
    resource "yandex_mdb_mongodb_cluster" "foo" {
        name        = "%s"
        description = "MongoDB Cluster Restore Test"
        environment = "PRODUCTION"
        network_id  = yandex_vpc_network.foo.id
        folder_id = "%s"

        restore {
            backup_id = "%s"
        }

        cluster_config {
            version = "8.0"
        }

        resources_mongod {
            resource_preset_id = "s2.micro"
            disk_type_id       = "network-ssd"
            disk_size          = 16
        }

        host {
            zone_id   = "ru-central1-d"
            subnet_id = yandex_vpc_subnet.bar.id
        }

        deletion_protection = false
        disk_encryption_key_id = "%s"
      }
`, clusterName, acceptance.FolderID(), backupId, diskEncryptionKeyId)
}

func testAccMDBMongoDBClusterConfigRestoreDropEncryption(clusterName string) string {
	return testAccMDBMongoDBClusterConfigRestoreWithEncryption(clusterName, mongodbRestoreBackupIdEncrypted, "")
}

func testAccMDBMongoDBClusterConfigRestoreAddEncryption(clusterName string) string {
	return kmsfixtures.DiskEncryptionKeyResource + testAccMDBMongoDBClusterConfigRestoreWithEncryption(
		clusterName, mongodbRestoreBackupId, "${yandex_kms_symmetric_key.disk_encrypt.id}")
}
