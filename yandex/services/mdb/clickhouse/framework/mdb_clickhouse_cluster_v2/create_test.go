package mdb_clickhouse_cluster_v2

import (
	"context"
	"math/big"
	"testing"
	"time"

	"github.com/golang/protobuf/proto"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mdbcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"

	clickhouse "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/clickhouse/v1"

	clickhouseConfig "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/clickhouse/v1/config"
	"google.golang.org/genproto/googleapis/type/timeofday"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	mdbv1 "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/datasize"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon/maintenance"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/clickhouse/framework/mdb_clickhouse_cluster_v2/models"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/clickhouse/framework/mdb_clickhouse_cluster_v2/utils"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/clickhouse/internal/chcommon/usersettings"
)

func makeDefaultUserSettingsTF(settings usersettings.Setting) types.Object {
	if settings.JoinAlgorithm.IsNull() {
		settings.JoinAlgorithm = types.SetNull(types.StringType)
	}

	obj, diags := types.ObjectValueFrom(context.Background(), usersettings.AttrTypes, settings)
	if diags.HasError() {
		panic(diags)
	}

	return obj
}

var (
	clusterId = "cluster-id"

	minimalConfig = types.ObjectValueMust(
		models.ClusterResourceAttrTypes,
		map[string]attr.Value{
			"id":                        types.StringValue(clusterId),
			"cluster_id":                types.StringValue(clusterId),
			"folder_id":                 types.StringValue("test-folder-1"),
			"created_at":                types.StringNull(),
			"name":                      types.StringValue("test-cluster"),
			"description":               types.StringNull(),
			"labels":                    types.MapNull(types.StringType),
			"environment":               types.StringValue("PRESTABLE"),
			"network_id":                types.StringValue("test-network"),
			"version":                   types.StringValue("26.3"),
			"maintenance_windows":       types.ObjectNull(maintenance.AttrTypes),
			"maintenance_window":        types.ObjectNull(models.MaintenanceWindowAttrTypes),
			"clickhouse":                types.ObjectNull(models.ClickhouseAttrTypes),
			"zookeeper":                 types.ObjectNull(models.ZookeeperAttrTypes),
			"security_group_ids":        types.SetNull(types.StringType),
			"backup_window_start":       types.ObjectNull(models.BackupWindowStartAttrTypes),
			"access":                    types.ObjectNull(models.AccessAttrTypes),
			"cloud_storage":             types.ObjectNull(models.CloudStorageAttrTypes),
			"connection_manager":        types.ObjectNull(mdbcommon.ClusterConnectionManagerAttrTypes),
			"sql_database_management":   types.BoolNull(),
			"sql_user_management":       types.BoolNull(),
			"admin_password":            types.StringNull(),
			"admin_password_wo":         types.StringNull(),
			"admin_password_wo_version": types.Int64Null(),
			"embedded_keeper":           types.BoolNull(),
			"backup_retain_period_days": types.Int64Null(),
			"deletion_protection":       types.BoolNull(),
			"service_account_id":        types.StringNull(),
			"disk_encryption_key_id":    types.StringNull(),
			"ml_model":                  types.SetNull(types.ObjectType{AttrTypes: models.MLModelAttrTypes}),
			"format_schema":             types.SetNull(types.ObjectType{AttrTypes: models.FormatSchemaAttrTypes}),
			"shards":                    types.MapNull(types.ObjectType{AttrTypes: models.ShardAttrTypes}),
			"shard_group":               types.ListNull(types.ObjectType{AttrTypes: models.ShardGroupAttrTypes}),
			"extension":                 types.SetNull(types.ObjectType{AttrTypes: models.ExtensionAttrTypes}),
			"external_dictionary":       types.MapNull(types.ObjectType{AttrTypes: models.ExternalDictionaryAttrTypes}),
			"hosts": types.MapValueMust(types.StringType, map[string]attr.Value{
				"host1": types.StringValue("host1"),
				"host2": types.StringValue("host2"),
			}),
			"timeouts":                       timeouts.Value{},
			"copy_schema_on_new_hosts":       types.BoolNull(),
			"allow_host_recreation":          types.BoolNull(),
			"allow_degradation_to_read_only": types.BoolNull(),
			"restore":                        types.ObjectNull(models.RestoreAttrTypes),
			"performance_diagnostics":        types.ObjectNull(models.PerformanceDiagnosticsAttrTypes),
			"monitoring":                     types.ListNull(types.ObjectType{AttrTypes: models.MonitoringAttrTypes}),
			"full_version":                   types.StringNull(),
		},
	)

	maximalConfig = types.ObjectValueMust(
		models.ClusterResourceAttrTypes,
		map[string]attr.Value{
			"id":          types.StringValue(clusterId),
			"cluster_id":  types.StringValue(clusterId),
			"folder_id":   types.StringValue("test-folder-2"),
			"created_at":  types.StringNull(),
			"name":        types.StringValue("test-cluster"),
			"description": types.StringValue("test-description"),
			"labels": types.MapValueMust(types.StringType, map[string]attr.Value{
				"key": types.StringValue("value"),
			}),
			"environment":         types.StringValue("PRESTABLE"),
			"network_id":          types.StringValue("test-network"),
			"version":             types.StringValue("25.8"),
			"maintenance_windows": types.ObjectNull(maintenance.AttrTypes),
			"maintenance_window": types.ObjectValueMust(
				mdbcommon.MaintenanceWindowType.AttrTypes,
				map[string]attr.Value{
					"type": types.StringValue("ANYTIME"),
					"day":  types.StringValue("MON"),
					"hour": types.Int64Value(1),
				},
			),
			"clickhouse": types.ObjectValueMust(
				models.ClickhouseAttrTypes,
				map[string]attr.Value{
					"config": types.ObjectValueMust(
						models.ClickhouseConfigAttrTypes,
						map[string]attr.Value{
							"log_level":            types.StringValue("TRACE"),
							"background_pool_size": types.Int64Value(32),
							"background_merges_mutations_concurrency_ratio": types.Int64Value(64),
							"background_schedule_pool_size":                 types.Int64Value(64),
							"background_fetches_pool_size":                  types.Int64Value(48),
							"background_move_pool_size":                     types.Int64Value(32),
							"background_distributed_schedule_pool_size":     types.Int64Value(128),
							"background_buffer_flush_schedule_pool_size":    types.Int64Value(64),
							"background_message_broker_schedule_pool_size":  types.Int64Value(96),
							"background_common_pool_size":                   types.Int64Value(32),
							"dictionaries_lazy_load":                        types.BoolValue(true),
							"query_log_retention_size":                      types.Int64Value(16),
							"query_log_retention_time":                      types.Int64Value(32),
							"query_thread_log_enabled":                      types.BoolValue(false),
							"query_thread_log_retention_size":               types.Int64Value(64),
							"query_thread_log_retention_time":               types.Int64Value(32),
							"part_log_retention_size":                       types.Int64Value(256),
							"part_log_retention_time":                       types.Int64Value(128),
							"metric_log_enabled":                            types.BoolValue(true),
							"metric_log_retention_size":                     types.Int64Value(64),
							"metric_log_retention_time":                     types.Int64Value(32),
							"trace_log_enabled":                             types.BoolValue(false),
							"trace_log_retention_size":                      types.Int64Value(128),
							"trace_log_retention_time":                      types.Int64Value(64),
							"text_log_enabled":                              types.BoolValue(true),
							"text_log_retention_size":                       types.Int64Value(256),
							"text_log_retention_time":                       types.Int64Value(32),
							"text_log_level":                                types.StringValue("DEBUG"),
							"opentelemetry_span_log_enabled":                types.BoolValue(false),
							"opentelemetry_span_log_retention_size":         types.Int64Null(),
							"opentelemetry_span_log_retention_time":         types.Int64Null(),
							"query_views_log_enabled":                       types.BoolValue(false),
							"query_views_log_retention_size":                types.Int64Null(),
							"query_views_log_retention_time":                types.Int64Null(),
							"asynchronous_metric_log_enabled":               types.BoolValue(true),
							"asynchronous_metric_log_retention_size":        types.Int64Value(64),
							"asynchronous_metric_log_retention_time":        types.Int64Value(16),
							"session_log_enabled":                           types.BoolValue(true),
							"session_log_retention_size":                    types.Int64Value(128),
							"session_log_retention_time":                    types.Int64Value(32),
							"zookeeper_log_enabled":                         types.BoolValue(false),
							"zookeeper_log_retention_size":                  types.Int64Null(),
							"zookeeper_log_retention_time":                  types.Int64Null(),
							"asynchronous_insert_log_enabled":               types.BoolValue(false),
							"asynchronous_insert_log_retention_size":        types.Int64Null(),
							"asynchronous_insert_log_retention_time":        types.Int64Null(),
							"processors_profile_log_enabled":                types.BoolValue(true),
							"processors_profile_log_retention_size":         types.Int64Value(256),
							"processors_profile_log_retention_time":         types.Int64Value(128),
							"error_log_enabled":                             types.BoolValue(true),
							"error_log_retention_size":                      types.Int64Value(512),
							"error_log_retention_time":                      types.Int64Value(256),
							"query_metric_log_enabled":                      types.BoolValue(true),
							"query_metric_log_retention_size":               types.Int64Value(256),
							"query_metric_log_retention_time":               types.Int64Value(512),
							"access_control_improvements": types.ObjectValueMust(
								models.AccessControlImprovementsAttrTypes,
								map[string]attr.Value{
									"select_from_system_db_requires_grant":          types.BoolValue(true),
									"select_from_information_schema_requires_grant": types.BoolValue(false),
								},
							),
							"max_connections":                         types.Int64Value(1024),
							"max_concurrent_queries":                  types.Int64Value(512),
							"max_table_size_to_drop":                  types.Int64Value(256),
							"max_partition_size_to_drop":              types.Int64Value(128),
							"keep_alive_timeout":                      types.Int64Value(64),
							"uncompressed_cache_size":                 types.Int64Value(32),
							"timezone":                                types.StringValue("MSK"),
							"geobase_enabled":                         types.BoolValue(false),
							"geobase_uri":                             types.StringValue("geobase_uri"),
							"default_database":                        types.StringValue("default_database"),
							"total_memory_profiler_step":              types.Int64Value(16),
							"total_memory_tracker_sample_probability": types.Float64Value(10),
							"async_insert_threads":                    types.Int64Value(128),
							"backup_threads":                          types.Int64Value(512),
							"restore_threads":                         types.Int64Value(64),
							"merge_tree": types.ObjectValueMust(
								models.MergeTreeConfigAttrTypes,
								map[string]attr.Value{
									"replicated_deduplication_window":                                     types.Int64Value(100),
									"replicated_deduplication_window_seconds":                             types.Int64Value(200),
									"replicated_deduplication_window_for_async_inserts":                   types.Int64Value(300),
									"replicated_deduplication_window_seconds_for_async_inserts":           types.Int64Value(400),
									"parts_to_delay_insert":                                               types.Int64Value(10),
									"parts_to_throw_insert":                                               types.Int64Value(20),
									"max_replicated_merges_in_queue":                                      types.Int64Value(30),
									"number_of_free_entries_in_pool_to_lower_max_size_of_merge":           types.Int64Value(5),
									"max_bytes_to_merge_at_min_space_in_pool":                             types.Int64Value(111),
									"max_bytes_to_merge_at_max_space_in_pool":                             types.Int64Value(222),
									"inactive_parts_to_delay_insert":                                      types.Int64Value(7),
									"inactive_parts_to_throw_insert":                                      types.Int64Value(8),
									"min_bytes_for_wide_part":                                             types.Int64Value(1024),
									"min_rows_for_wide_part":                                              types.Int64Value(2048),
									"ttl_only_drop_parts":                                                 types.BoolValue(true),
									"merge_with_ttl_timeout":                                              types.Int64Value(300),
									"merge_with_recompression_ttl_timeout":                                types.Int64Value(400),
									"max_parts_in_total":                                                  types.Int64Value(500),
									"max_number_of_merges_with_ttl_in_pool":                               types.Int64Value(3),
									"cleanup_delay_period":                                                types.Int64Value(600),
									"number_of_free_entries_in_pool_to_execute_mutation":                  types.Int64Value(4),
									"number_of_free_entries_in_pool_to_execute_optimize_entire_partition": types.Int64Value(6),
									"max_avg_part_size_for_too_many_parts":                                types.Int64Value(700),
									"min_age_to_force_merge_seconds":                                      types.Int64Value(800),
									"min_age_to_force_merge_on_partition_only":                            types.BoolValue(false),
									"merge_selecting_sleep_ms":                                            types.Int64Value(900),
									"check_sample_column_is_correct":                                      types.BoolValue(true),
									"merge_max_block_size":                                                types.Int64Value(1000),
									"max_merge_selecting_sleep_ms":                                        types.Int64Value(1100),
									"max_cleanup_delay_period":                                            types.Int64Value(1200),
									"deduplicate_merge_projection_mode":                                   types.StringValue("DEDUPLICATE_MERGE_PROJECTION_MODE_DROP"),
									"lightweight_mutation_projection_mode":                                types.StringValue("LIGHTWEIGHT_MUTATION_PROJECTION_MODE_REBUILD"),
									"materialize_ttl_recalculate_only":                                    types.BoolValue(true),
									"fsync_after_insert":                                                  types.BoolValue(true),
									"fsync_part_directory":                                                types.BoolValue(false),
									"min_compressed_bytes_to_fsync_after_fetch":                           types.Int64Value(1300),
									"min_compressed_bytes_to_fsync_after_merge":                           types.Int64Value(1400),
									"min_rows_to_fsync_after_merge":                                       types.Int64Value(1500),
								},
							),
							"compression": types.ListValueMust(
								types.ObjectType{AttrTypes: models.CompressionAttrTypes},
								[]attr.Value{
									types.ObjectValueMust(
										models.CompressionAttrTypes,
										map[string]attr.Value{
											"method":              types.StringValue("LZ4"),
											"min_part_size":       types.Int64Value(1024),
											"min_part_size_ratio": types.NumberValue(big.NewFloat(0.5)),
											"level":               types.Int64Value(3),
										},
									),
									types.ObjectValueMust(
										models.CompressionAttrTypes,
										map[string]attr.Value{
											"method":              types.StringValue("ZSTD"),
											"min_part_size":       types.Int64Value(2048),
											"min_part_size_ratio": types.NumberValue(big.NewFloat(0.75)),
											"level":               types.Int64Value(5),
										},
									),
								},
							),
							"graphite_rollup": types.ListValueMust(
								types.ObjectType{AttrTypes: models.GraphiteRollupAttrTypes},
								[]attr.Value{
									types.ObjectValueMust(
										models.GraphiteRollupAttrTypes,
										map[string]attr.Value{
											"name": types.StringValue("rollup_1"),
											"patterns": types.ListValueMust(
												types.ObjectType{AttrTypes: models.PatternAttrTypes},
												[]attr.Value{
													types.ObjectValueMust(
														models.PatternAttrTypes,
														map[string]attr.Value{
															"regexp":   types.StringValue("^cpu\\."),
															"function": types.StringValue("max"),
															"retention": types.ListValueMust(
																types.ObjectType{AttrTypes: models.RetentionAttrTypes},
																[]attr.Value{
																	types.ObjectValueMust(
																		models.RetentionAttrTypes,
																		map[string]attr.Value{
																			"age":       types.Int64Value(60),
																			"precision": types.Int64Value(10),
																		},
																	),
																	types.ObjectValueMust(
																		models.RetentionAttrTypes,
																		map[string]attr.Value{
																			"age":       types.Int64Value(600),
																			"precision": types.Int64Value(60),
																		},
																	),
																},
															),
														},
													),
													types.ObjectValueMust(
														models.PatternAttrTypes,
														map[string]attr.Value{
															"regexp":   types.StringValue("^disk\\."),
															"function": types.StringValue("avg"),
															"retention": types.ListValueMust(
																types.ObjectType{AttrTypes: models.RetentionAttrTypes},
																[]attr.Value{
																	types.ObjectValueMust(
																		models.RetentionAttrTypes,
																		map[string]attr.Value{
																			"age":       types.Int64Value(300),
																			"precision": types.Int64Value(30),
																		},
																	),
																},
															),
														},
													),
												},
											),
											"path_column_name":    types.StringValue("path"),
											"time_column_name":    types.StringValue("time"),
											"value_column_name":   types.StringValue("value"),
											"version_column_name": types.StringValue("version"),
										},
									),
									types.ObjectValueMust(
										models.GraphiteRollupAttrTypes,
										map[string]attr.Value{
											"name": types.StringValue("rollup_2"),
											"patterns": types.ListValueMust(
												types.ObjectType{AttrTypes: models.PatternAttrTypes},
												[]attr.Value{
													types.ObjectValueMust(
														models.PatternAttrTypes,
														map[string]attr.Value{
															"regexp":   types.StringValue(".*"),
															"function": types.StringValue("sum"),
															"retention": types.ListValueMust(
																types.ObjectType{AttrTypes: models.RetentionAttrTypes},
																[]attr.Value{
																	types.ObjectValueMust(
																		models.RetentionAttrTypes,
																		map[string]attr.Value{
																			"age":       types.Int64Value(120),
																			"precision": types.Int64Value(30),
																		},
																	),
																},
															),
														},
													),
												},
											),
											"path_column_name":    types.StringValue("p"),
											"time_column_name":    types.StringValue("t"),
											"value_column_name":   types.StringValue("v"),
											"version_column_name": types.StringValue("ver"),
										},
									),
								},
							),
							"kafka": types.ObjectValueMust(
								models.KafkaAttrTypes,
								map[string]attr.Value{
									"security_protocol":                   types.StringValue("SECURITY_PROTOCOL_PLAINTEXT"),
									"sasl_mechanism":                      types.StringValue("SASL_MECHANISM_PLAIN"),
									"sasl_username":                       types.StringValue("kafka-user"),
									"sasl_password":                       types.StringValue("kafka-pass"),
									"enable_ssl_certificate_verification": types.BoolValue(true),
									"max_poll_interval_ms":                types.Int64Value(300000),
									"session_timeout_ms":                  types.Int64Value(60000),
									"debug":                               types.StringValue("DEBUG_ALL"),
									"auto_offset_reset":                   types.StringValue("AUTO_OFFSET_RESET_EARLIEST"),
									"message_max_bytes":                   types.Int64Value(1000000),
									"batch_size":                          types.Int64Value(1000000),
								},
							),
							"rabbitmq": types.ObjectValueMust(
								models.RabbitmqAttrTypes,
								map[string]attr.Value{
									"username": types.StringValue("rmq-user"),
									"password": types.StringValue("rmq-pass"),
									"vhost":    types.StringValue("rmq-vhost"),
								},
							),
							"query_masking_rules": types.ListValueMust(
								types.ObjectType{AttrTypes: models.QueryMaskingRuleAttrTypes},
								[]attr.Value{
									types.ObjectValueMust(
										models.QueryMaskingRuleAttrTypes,
										map[string]attr.Value{
											"name":    types.StringValue("mask_passwords"),
											"regexp":  types.StringValue("(?i)password\\s*=?\\s*'[^']*'"),
											"replace": types.StringValue("password='***'"),
										},
									),
									types.ObjectValueMust(
										models.QueryMaskingRuleAttrTypes,
										map[string]attr.Value{
											"name":    types.StringValue("mask_tokens"),
											"regexp":  types.StringValue("(?i)token\\s*=?\\s*'[^']*'"),
											"replace": types.StringValue("token='***'"),
										},
									),
								},
							),
							"query_cache": types.ObjectValueMust(
								models.QueryCacheAttrTypes,
								map[string]attr.Value{
									"max_size_in_bytes":       types.Int64Value(1_000_000),
									"max_entries":             types.Int64Value(10_000),
									"max_entry_size_in_bytes": types.Int64Value(50_000),
									"max_entry_size_in_rows":  types.Int64Value(1_000),
								},
							),
							"jdbc_bridge": types.ObjectValueMust(
								models.JdbcBridgeAttrTypes,
								map[string]attr.Value{
									"host": types.StringValue("jdbc-bridge-host"),
									"port": types.Int64Value(9019),
								},
							),
							"mysql_protocol": types.BoolValue(true),
							"custom_macros": types.ListValueMust(
								types.ObjectType{AttrTypes: models.MacroAttrTypes},
								[]attr.Value{
									types.ObjectValueMust(
										models.MacroAttrTypes,
										map[string]attr.Value{
											"name":  types.StringValue("shard"),
											"value": types.StringValue("shard_01"),
										},
									),
									types.ObjectValueMust(
										models.MacroAttrTypes,
										map[string]attr.Value{
											"name":  types.StringValue("replica"),
											"value": types.StringValue("replica_01"),
										},
									),
								},
							),
							"mark_cache_size":                                    types.Int64Value(5368709120),
							"vector_similarity_index_cache_size":                 types.Int64Value(1073741824),
							"vector_similarity_index_cache_max_entries":          types.Int64Value(10000),
							"max_build_vector_similarity_index_thread_pool_size": types.Int64Value(4),
							"tls": types.ObjectValueMust(models.ClickhouseTlsAttrTypes, map[string]attr.Value{
								"trusted_certificates": types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("-----BEGIN CERTIFICATE-----\n-----END CERTIFICATE-----\n"),
								}),
							}),
						},
					),
					"resources": types.ObjectValueMust(
						models.ResourcesAttrTypes,
						map[string]attr.Value{
							"resource_preset_id": types.StringValue("s2.micro"),
							"disk_type_id":       types.StringValue("network-ssd"),
							"disk_size":          types.Int64Value(16),
						},
					),
					"disk_size_autoscaling": types.ObjectValueMust(
						models.DiskSizeAutoscalingAttrTypes,
						map[string]attr.Value{
							"disk_size_limit":           types.Int64Value(5),
							"planned_usage_threshold":   types.Int64Value(20),
							"emergency_usage_threshold": types.Int64Value(20),
						},
					),
					"default_user_settings": makeDefaultUserSettingsTF(usersettings.Setting{
						MaxThreads:       types.Int64Value(8),
						MaxMemoryUsage:   types.Int64Value(1000000000),
						ReadOverflowMode: types.StringValue("throw"),
						JoinAlgorithm: types.SetValueMust(types.StringType, []attr.Value{
							types.StringValue("hash"),
						}),
					}),
				},
			),
			"zookeeper": types.ObjectValueMust(
				models.ZookeeperAttrTypes,
				map[string]attr.Value{
					"resources": types.ObjectValueMust(
						models.ResourcesAttrTypes,
						map[string]attr.Value{
							"resource_preset_id": types.StringValue("b3-c1-m4"),
							"disk_type_id":       types.StringValue("network-ssd"),
							"disk_size":          types.Int64Value(10),
						},
					),
					"disk_size_autoscaling": types.ObjectValueMust(
						models.DiskSizeAutoscalingAttrTypes,
						map[string]attr.Value{
							"disk_size_limit":           types.Int64Value(10),
							"planned_usage_threshold":   types.Int64Value(30),
							"emergency_usage_threshold": types.Int64Value(40),
						},
					),
				},
			),
			"security_group_ids": types.SetValueMust(types.StringType, []attr.Value{
				types.StringValue("test-sg"),
			}),
			"backup_window_start": types.ObjectValueMust(
				models.BackupWindowStartAttrTypes,
				map[string]attr.Value{
					"hours":   types.Int64Value(3),
					"minutes": types.Int64Value(15),
				},
			),
			"access": types.ObjectValueMust(
				models.AccessAttrTypes,
				map[string]attr.Value{
					"data_lens":     types.BoolValue(false),
					"data_transfer": types.BoolValue(true),
					"metrika":       types.BoolValue(false),
					"serverless":    types.BoolValue(true),
					"web_sql":       types.BoolValue(false),
					"yandex_query":  types.BoolValue(true),
				},
			),
			"cloud_storage": types.ObjectValueMust(
				models.CloudStorageAttrTypes,
				map[string]attr.Value{
					"enabled":             types.BoolValue(true),
					"move_factor":         types.NumberValue(big.NewFloat(3)),
					"data_cache_enabled":  types.BoolValue(true),
					"data_cache_max_size": types.Int64Value(32),
					"prefer_not_to_merge": types.BoolValue(false),
					"bucket_max_size":     types.Int64Value(1073741824),
				},
			),
			"format_schema": types.SetValueMust(
				types.ObjectType{AttrTypes: models.FormatSchemaAttrTypes},
				[]attr.Value{
					types.ObjectValueMust(
						models.FormatSchemaAttrTypes,
						map[string]attr.Value{
							"name": types.StringValue("schema1"),
							"type": types.StringValue("FORMAT_SCHEMA_TYPE_PROTOBUF"),
							"uri":  types.StringValue("s3://bucket/schema1.proto"),
						},
					),
					types.ObjectValueMust(
						models.FormatSchemaAttrTypes,
						map[string]attr.Value{
							"name": types.StringValue("schema2"),
							"type": types.StringValue("FORMAT_SCHEMA_TYPE_CAPNPROTO"),
							"uri":  types.StringValue("s3://bucket/schema2.capnp"),
						},
					),
				},
			),
			"ml_model": types.SetValueMust(
				types.ObjectType{AttrTypes: models.MLModelAttrTypes},
				[]attr.Value{
					types.ObjectValueMust(
						models.MLModelAttrTypes,
						map[string]attr.Value{
							"name": types.StringValue("model1"),
							"type": types.StringValue("ML_MODEL_TYPE_CATBOOST"),
							"uri":  types.StringValue("s3://bucket/model1.cbm"),
						},
					),
					types.ObjectValueMust(
						models.MLModelAttrTypes,
						map[string]attr.Value{
							"name": types.StringValue("model2"),
							"type": types.StringValue("ML_MODEL_TYPE_CATBOOST"),
							"uri":  types.StringValue("s3://bucket/model2.tf"),
						},
					),
				},
			),
			"shard_group": types.ListValueMust(
				types.ObjectType{AttrTypes: models.ShardGroupAttrTypes},
				[]attr.Value{
					types.ObjectValueMust(
						models.ShardGroupAttrTypes,
						map[string]attr.Value{
							"name":        types.StringValue("group1"),
							"description": types.StringValue("first group"),
							"shard_names": types.ListValueMust(
								types.StringType,
								[]attr.Value{
									types.StringValue("shard1"),
									types.StringValue("shard2"),
								},
							),
							"external_shard": types.ListValueMust(
								types.ObjectType{AttrTypes: models.ExternalShardAttrTypes},
								[]attr.Value{},
							),
						},
					),
					types.ObjectValueMust(
						models.ShardGroupAttrTypes,
						map[string]attr.Value{
							"name":        types.StringValue("group2"),
							"description": types.StringValue("second group"),
							"shard_names": types.ListValueMust(
								types.StringType,
								[]attr.Value{
									types.StringValue("shard3"),
								},
							),
							"external_shard": types.ListValueMust(
								types.ObjectType{AttrTypes: models.ExternalShardAttrTypes},
								[]attr.Value{},
							),
						},
					),
				},
			),
			"shards": types.MapValueMust(
				types.ObjectType{AttrTypes: models.ShardAttrTypes},
				map[string]attr.Value{
					"shard1": types.ObjectValueMust(
						models.ShardAttrTypes,
						map[string]attr.Value{
							"weight": types.Int64Value(10),
							"resources": types.ObjectValueMust(
								models.ResourcesAttrTypes,
								map[string]attr.Value{
									"resource_preset_id": types.StringValue("s2.small"),
									"disk_type_id":       types.StringValue("network-ssd"),
									"disk_size":          types.Int64Value(20),
								},
							),
							"disk_size_autoscaling": types.ObjectNull(models.DiskSizeAutoscalingAttrTypes),
						},
					),
					"shard2": types.ObjectValueMust(
						models.ShardAttrTypes,
						map[string]attr.Value{
							"weight": types.Int64Value(20),
							"resources": types.ObjectValueMust(
								models.ResourcesAttrTypes,
								map[string]attr.Value{
									"resource_preset_id": types.StringValue("s2.medium"),
									"disk_type_id":       types.StringValue("network-ssd"),
									"disk_size":          types.Int64Value(40),
								},
							),
							"disk_size_autoscaling": types.ObjectValueMust(
								models.DiskSizeAutoscalingAttrTypes,
								map[string]attr.Value{
									"disk_size_limit":           types.Int64Value(15),
									"planned_usage_threshold":   types.Int64Value(66),
									"emergency_usage_threshold": types.Int64Value(77),
								},
							),
						},
					),
				},
			),
			"extension": types.SetValueMust(
				types.ObjectType{AttrTypes: models.ExtensionAttrTypes},
				[]attr.Value{
					types.ObjectValueMust(
						models.ExtensionAttrTypes,
						map[string]attr.Value{
							"name":    types.StringValue("geodb"),
							"version": types.StringValue("2025.11.25-112243"),
						},
					),
					types.ObjectValueMust(
						models.ExtensionAttrTypes,
						map[string]attr.Value{
							"name":    types.StringValue("catboost"),
							"version": types.StringNull(),
						},
					),
				},
			),
			"connection_manager": types.ObjectValueMust(mdbcommon.ClusterConnectionManagerAttrTypes, map[string]attr.Value{
				"enabled":               types.BoolValue(true),
				"connections_folder_id": types.StringValue("connections-folder"),
				"secrets_folder_id":     types.StringValue("secrets-folder"),
			}),
			"sql_database_management":   types.BoolValue(true),
			"sql_user_management":       types.BoolValue(true),
			"admin_password":            types.StringNull(),
			"admin_password_wo":         types.StringNull(),
			"admin_password_wo_version": types.Int64Null(),
			"embedded_keeper":           types.BoolValue(false),
			"backup_retain_period_days": types.Int64Value(14),
			"deletion_protection":       types.BoolValue(true),
			"service_account_id":        types.StringValue("sa-id"),
			"disk_encryption_key_id":    types.StringValue("test-key"),
			"hosts": types.MapValueMust(types.StringType, map[string]attr.Value{
				"host1": types.StringValue("host1"),
				"host2": types.StringValue("host2"),
			}),
			"external_dictionary":            types.MapNull(types.ObjectType{AttrTypes: models.ExternalDictionaryAttrTypes}),
			"timeouts":                       timeouts.Value{},
			"copy_schema_on_new_hosts":       types.BoolNull(),
			"allow_host_recreation":          types.BoolNull(),
			"allow_degradation_to_read_only": types.BoolNull(),
			"restore":                        types.ObjectNull(models.RestoreAttrTypes),
			"performance_diagnostics": types.ObjectValueMust(
				models.PerformanceDiagnosticsAttrTypes,
				map[string]attr.Value{
					"enabled":                    types.BoolValue(true),
					"processes_refresh_interval": types.StringValue("20s"),
				},
			),
			"monitoring":   types.ListNull(types.ObjectType{AttrTypes: models.MonitoringAttrTypes}),
			"full_version": types.StringNull(),
		},
	)

	dictFlatLayoutTF = types.ObjectValueMust(models.DictionaryLayoutAttrTypes, map[string]attr.Value{
		"type":                                   types.StringValue("FLAT"),
		"size_in_cells":                          types.Int64Value(0),
		"allow_read_expired_keys":                types.BoolNull(),
		"max_update_queue_size":                  types.Int64Value(0),
		"update_queue_push_timeout_milliseconds": types.Int64Value(0),
		"query_wait_timeout_milliseconds":        types.Int64Value(0),
		"max_threads_for_updates":                types.Int64Value(0),
		"initial_array_size":                     types.Int64Value(0),
		"max_array_size":                         types.Int64Value(0),
		"access_to_key_from_attributes":          types.BoolNull(),
		"block_size":                             types.Int64Value(0),
		"file_size":                              types.Int64Value(0),
		"read_buffer_size":                       types.Int64Value(0),
		"write_buffer_size":                      types.Int64Value(0),
	})

	dictSsdCacheLayoutTF = types.ObjectValueMust(models.DictionaryLayoutAttrTypes, map[string]attr.Value{
		"type":                                   types.StringValue("SSD_CACHE"),
		"size_in_cells":                          types.Int64Value(0),
		"allow_read_expired_keys":                types.BoolNull(),
		"max_update_queue_size":                  types.Int64Value(0),
		"update_queue_push_timeout_milliseconds": types.Int64Value(0),
		"query_wait_timeout_milliseconds":        types.Int64Value(0),
		"max_threads_for_updates":                types.Int64Value(0),
		"initial_array_size":                     types.Int64Value(0),
		"max_array_size":                         types.Int64Value(0),
		"access_to_key_from_attributes":          types.BoolNull(),
		"block_size":                             types.Int64Value(4096),
		"file_size":                              types.Int64Value(4294967296),
		"read_buffer_size":                       types.Int64Value(65536),
		"write_buffer_size":                      types.Int64Value(4096),
	})

	dictFixed300LifetimeTF = types.ObjectValueMust(models.DictionaryLifetimeAttrTypes, map[string]attr.Value{
		"fixed_lifetime": types.Int64Value(300),
		"range":          types.ObjectNull(models.DictionaryLifetimeRangeAttrTypes),
	})

	dictEmptyStructureTF = types.ObjectValueMust(models.DictionaryStructureAttrTypes, map[string]attr.Value{
		"id":        types.ObjectNull(models.DictionaryIdAttrTypes),
		"key":       types.ObjectNull(models.DictionaryKeyAttrTypes),
		"range_min": types.ObjectNull(models.DictionaryAttributeAttrTypes),
		"range_max": types.ObjectNull(models.DictionaryAttributeAttrTypes),
		"attributes": types.ListValueMust(
			types.ObjectType{AttrTypes: models.DictionaryAttributeAttrTypes}, []attr.Value{},
		),
	})

	httpDictSourceTF = makeDictSourceTF("http_source", types.ObjectValueMust(models.DictionaryHttpSourceAttrTypes, map[string]attr.Value{
		"url":     types.StringValue("https://example.com/dict"),
		"format":  types.StringValue("CSV"),
		"headers": types.ListNull(types.ObjectType{AttrTypes: models.DictionaryHttpHeaderAttrTypes}),
	}))
	httpDictModifiedSourceTF = makeDictSourceTF("http_source", types.ObjectValueMust(models.DictionaryHttpSourceAttrTypes, map[string]attr.Value{
		"url":     types.StringValue("https://example.com/dict"),
		"format":  types.StringValue("TSV"),
		"headers": types.ListNull(types.ObjectType{AttrTypes: models.DictionaryHttpHeaderAttrTypes}),
	}))
	chDictSourceTF = makeDictSourceTF("clickhouse_source", types.ObjectValueMust(models.DictionaryClickhouseSourceAttrTypes, map[string]attr.Value{
		"db": types.StringValue("default"), "table": types.StringValue("cities"),
		"host": types.StringValue("rc1a-ch.mdb.yandexcloud.net"), "port": types.Int64Value(9000),
		"user": types.StringValue("ch_user"), "password": types.StringValue("ch_pass"),
		"where": types.StringValue(""), "secure": types.BoolNull(),
	}))
	mysqlDictSourceTF = makeDictSourceTF("mysql_source", types.ObjectValueMust(models.DictionaryMysqlSourceAttrTypes, map[string]attr.Value{
		"db": types.StringValue("mydb"), "table": types.StringValue("cities"),
		"port": types.Int64Value(3306), "user": types.StringValue("mysql_user"),
		"password": types.StringValue("mysql_pass"), "where": types.StringValue(""),
		"invalidate_query": types.StringValue(""), "close_connection": types.BoolNull(),
		"share_connection": types.BoolNull(),
		"replicas": types.ListValueMust(types.ObjectType{AttrTypes: models.DictionaryMysqlReplicaAttrTypes}, []attr.Value{
			types.ObjectValueMust(models.DictionaryMysqlReplicaAttrTypes, map[string]attr.Value{
				"host":     types.StringValue("rc1b-mysql.mdb.yandexcloud.net"),
				"priority": types.Int64Value(1), "port": types.Int64Value(3306),
				"user": types.StringValue("replica_user"), "password": types.StringValue("replica1_pass"),
			}),
			types.ObjectValueMust(models.DictionaryMysqlReplicaAttrTypes, map[string]attr.Value{
				"host":     types.StringValue("rc1d-mysql.mdb.yandexcloud.net"),
				"priority": types.Int64Value(2), "port": types.Int64Value(3306),
				"user": types.StringValue("replica_user"), "password": types.StringValue("replica2_pass"),
			}),
		}),
	}))

	httpDictTF         = makeDictMapTF(map[string]types.Object{"http_dict": makeDictTF(httpDictSourceTF)})
	httpDictModifiedTF = makeDictMapTF(map[string]types.Object{"http_dict": makeDictTF(httpDictModifiedSourceTF)})
	mysqlDictTF        = makeDictMapTF(map[string]types.Object{"mysql_dict": makeDictTF(mysqlDictSourceTF)})
	emptyDictMapTF     = makeDictMapTF(map[string]types.Object{})
)

func makeDictSourceTF(sourceKey string, sourceVal attr.Value) types.Object {
	attrs := map[string]attr.Value{
		"http_source":          types.ObjectNull(models.DictionaryHttpSourceAttrTypes),
		"clickhouse_source":    types.ObjectNull(models.DictionaryClickhouseSourceAttrTypes),
		"mongodb_source":       types.ObjectNull(models.DictionaryMongodbSourceAttrTypes),
		"postgresql_source":    types.ObjectNull(models.DictionaryPostgresqlSourceAttrTypes),
		"postgresql_source_v2": types.ObjectNull(models.DictionaryPostgresqlSourceV2AttrTypes),
		"yt_source_v2":         types.ObjectNull(models.DictionaryYtSourceV2AttrTypes),
		"mysql_source":         types.ObjectNull(models.DictionaryMysqlSourceAttrTypes),
	}
	attrs[sourceKey] = sourceVal
	return types.ObjectValueMust(models.DictionarySourceAttrTypes, attrs)
}

func makeDictMapTF(dicts map[string]types.Object) types.Map {
	elems := make(map[string]attr.Value, len(dicts))
	for k, v := range dicts {
		elems[k] = v
	}
	return types.MapValueMust(types.ObjectType{AttrTypes: models.ExternalDictionaryAttrTypes}, elems)
}

func makeDictTF(source types.Object) types.Object {
	return types.ObjectValueMust(models.ExternalDictionaryAttrTypes, map[string]attr.Value{
		"structure": dictEmptyStructureTF,
		"layout":    dictFlatLayoutTF,
		"lifetime":  dictFixed300LifetimeTF,
		"source":    source,
	})
}

func TestYandexProvider_MDBClickHouseClusterPrepareCreateRequests(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	cases := []struct {
		testname                     string
		reqVal                       types.Object
		hostSpecs                    []*clickhouse.HostSpec
		expectedClusterRequest       *clickhouse.CreateClusterRequest
		expectedFormatSchemaRequests []*clickhouse.CreateFormatSchemaRequest
		expectedMlModelRequests      []*clickhouse.CreateMlModelRequest
		expectedShardGroupRequests   []*clickhouse.CreateClusterShardGroupRequest
		expectedExtensionRequests    []*clickhouse.CreateClusterExtensionRequest
		expectedError                bool
	}{
		{
			testname: "MinimalConfigCheck",
			reqVal:   minimalConfig,
			hostSpecs: []*clickhouse.HostSpec{
				{ZoneId: "ru-central1-a", ShardName: "shard1", Type: clickhouse.Host_CLICKHOUSE},
				{ZoneId: "ru-central1-b", ShardName: "shard2", Type: clickhouse.Host_CLICKHOUSE},
			},
			expectedClusterRequest: &clickhouse.CreateClusterRequest{
				Name:        "test-cluster",
				Description: "",
				Environment: clickhouse.Cluster_PRESTABLE,
				NetworkId:   "test-network",
				FolderId:    "test-folder-1",
				HostSpecs: []*clickhouse.HostSpec{
					{ZoneId: "ru-central1-a", ShardName: "shard1", Type: clickhouse.Host_CLICKHOUSE},
					{ZoneId: "ru-central1-b", ShardName: "shard2", Type: clickhouse.Host_CLICKHOUSE},
				},
				ServiceAccountId: "",
				ConfigSpec: &clickhouse.ConfigSpec{
					Version:                "26.3",
					Clickhouse:             nil,
					Zookeeper:              nil,
					BackupWindowStart:      &timeofday.TimeOfDay{},
					Access:                 nil,
					CloudStorage:           nil,
					SqlDatabaseManagement:  nil,
					SqlUserManagement:      nil,
					AdminPassword:          "",
					EmbeddedKeeper:         nil,
					BackupRetainPeriodDays: nil,
					PerformanceDiagnostics: nil,
				},
				DeletionProtection:  false,
				SecurityGroupIds:    nil,
				MaintenanceWindow:   nil,
				DiskEncryptionKeyId: nil,
			},
		},
		{
			testname: "MaximalConfigCheck",
			reqVal:   maximalConfig,
			hostSpecs: []*clickhouse.HostSpec{
				{ZoneId: "ru-central1-a", ShardName: "shard1", Type: clickhouse.Host_CLICKHOUSE},
				{ZoneId: "ru-central1-b", ShardName: "shard2", Type: clickhouse.Host_CLICKHOUSE},
			},
			expectedClusterRequest: &clickhouse.CreateClusterRequest{
				Name:        "test-cluster",
				Description: "test-description",
				Labels: map[string]string{
					"key": "value",
				},
				Environment: clickhouse.Cluster_PRESTABLE,
				NetworkId:   "test-network",
				FolderId:    "test-folder-2",
				HostSpecs: []*clickhouse.HostSpec{
					{ZoneId: "ru-central1-a", ShardName: "shard1", Type: clickhouse.Host_CLICKHOUSE},
					{ZoneId: "ru-central1-b", ShardName: "shard2", Type: clickhouse.Host_CLICKHOUSE},
				},
				ServiceAccountId: "sa-id",
				ConfigSpec: &clickhouse.ConfigSpec{
					Version: "25.8",
					Clickhouse: &clickhouse.ConfigSpec_Clickhouse{
						Config: &clickhouseConfig.ClickhouseConfig{
							LogLevel:           clickhouseConfig.ClickhouseConfig_TRACE,
							BackgroundPoolSize: wrapperspb.Int64(32),
							BackgroundMergesMutationsConcurrencyRatio: wrapperspb.Int64(64),
							BackgroundSchedulePoolSize:                wrapperspb.Int64(64),
							BackgroundFetchesPoolSize:                 wrapperspb.Int64(48),
							BackgroundMovePoolSize:                    wrapperspb.Int64(32),
							BackgroundDistributedSchedulePoolSize:     wrapperspb.Int64(128),
							BackgroundBufferFlushSchedulePoolSize:     wrapperspb.Int64(64),
							BackgroundMessageBrokerSchedulePoolSize:   wrapperspb.Int64(96),
							BackgroundCommonPoolSize:                  wrapperspb.Int64(32),
							DictionariesLazyLoad:                      wrapperspb.Bool(true),
							QueryLogRetentionSize:                     wrapperspb.Int64(16),
							QueryLogRetentionTime:                     wrapperspb.Int64(32),
							QueryThreadLogEnabled:                     wrapperspb.Bool(false),
							QueryThreadLogRetentionSize:               wrapperspb.Int64(64),
							QueryThreadLogRetentionTime:               wrapperspb.Int64(32),
							PartLogRetentionSize:                      wrapperspb.Int64(256),
							PartLogRetentionTime:                      wrapperspb.Int64(128),
							MetricLogEnabled:                          wrapperspb.Bool(true),
							MetricLogRetentionSize:                    wrapperspb.Int64(64),
							MetricLogRetentionTime:                    wrapperspb.Int64(32),
							TraceLogEnabled:                           wrapperspb.Bool(false),
							TraceLogRetentionSize:                     wrapperspb.Int64(128),
							TraceLogRetentionTime:                     wrapperspb.Int64(64),
							TextLogEnabled:                            wrapperspb.Bool(true),
							TextLogRetentionSize:                      wrapperspb.Int64(256),
							TextLogRetentionTime:                      wrapperspb.Int64(32),
							TextLogLevel:                              clickhouseConfig.ClickhouseConfig_DEBUG,
							OpentelemetrySpanLogEnabled:               wrapperspb.Bool(false),
							OpentelemetrySpanLogRetentionSize:         nil,
							OpentelemetrySpanLogRetentionTime:         nil,
							QueryViewsLogEnabled:                      wrapperspb.Bool(false),
							QueryViewsLogRetentionSize:                nil,
							QueryViewsLogRetentionTime:                nil,
							AsynchronousMetricLogEnabled:              wrapperspb.Bool(true),
							AsynchronousMetricLogRetentionSize:        wrapperspb.Int64(64),
							AsynchronousMetricLogRetentionTime:        wrapperspb.Int64(16),
							SessionLogEnabled:                         wrapperspb.Bool(true),
							SessionLogRetentionSize:                   wrapperspb.Int64(128),
							SessionLogRetentionTime:                   wrapperspb.Int64(32),
							ZookeeperLogEnabled:                       wrapperspb.Bool(false),
							ZookeeperLogRetentionSize:                 nil,
							ZookeeperLogRetentionTime:                 nil,
							AsynchronousInsertLogEnabled:              wrapperspb.Bool(false),
							AsynchronousInsertLogRetentionSize:        nil,
							AsynchronousInsertLogRetentionTime:        nil,
							ProcessorsProfileLogEnabled:               wrapperspb.Bool(true),
							ProcessorsProfileLogRetentionSize:         wrapperspb.Int64(256),
							ProcessorsProfileLogRetentionTime:         wrapperspb.Int64(128),
							ErrorLogEnabled:                           wrapperspb.Bool(true),
							ErrorLogRetentionSize:                     wrapperspb.Int64(512),
							ErrorLogRetentionTime:                     wrapperspb.Int64(256),
							QueryMetricLogEnabled:                     wrapperspb.Bool(true),
							QueryMetricLogRetentionSize:               wrapperspb.Int64(256),
							QueryMetricLogRetentionTime:               wrapperspb.Int64(512),
							AccessControlImprovements: &clickhouseConfig.ClickhouseConfig_AccessControlImprovements{
								SelectFromSystemDbRequiresGrant:          wrapperspb.Bool(true),
								SelectFromInformationSchemaRequiresGrant: wrapperspb.Bool(false),
							},
							MaxConnections:                              wrapperspb.Int64(1024),
							MaxConcurrentQueries:                        wrapperspb.Int64(512),
							MaxTableSizeToDrop:                          wrapperspb.Int64(256),
							MaxPartitionSizeToDrop:                      wrapperspb.Int64(128),
							KeepAliveTimeout:                            wrapperspb.Int64(64),
							UncompressedCacheSize:                       wrapperspb.Int64(32),
							Timezone:                                    "MSK",
							GeobaseEnabled:                              wrapperspb.Bool(false),
							GeobaseUri:                                  "geobase_uri",
							DefaultDatabase:                             wrapperspb.String("default_database"),
							TotalMemoryProfilerStep:                     wrapperspb.Int64(16),
							TotalMemoryTrackerSampleProbability:         wrapperspb.Double(10),
							AsyncInsertThreads:                          wrapperspb.Int64(128),
							BackupThreads:                               wrapperspb.Int64(512),
							RestoreThreads:                              wrapperspb.Int64(64),
							MarkCacheSize:                               wrapperspb.Int64(5368709120),
							VectorSimilarityIndexCacheSize:              wrapperspb.Int64(1073741824),
							VectorSimilarityIndexCacheMaxEntries:        wrapperspb.Int64(10000),
							MaxBuildVectorSimilarityIndexThreadPoolSize: wrapperspb.Int64(4),
							Tls: &clickhouseConfig.ClickhouseConfig_Tls{
								TrustedCertificates: []string{"-----BEGIN CERTIFICATE-----\n-----END CERTIFICATE-----\n"},
							},
							MergeTree: &clickhouseConfig.ClickhouseConfig_MergeTree{
								ReplicatedDeduplicationWindow:                             wrapperspb.Int64(100),
								ReplicatedDeduplicationWindowSeconds:                      wrapperspb.Int64(200),
								ReplicatedDeduplicationWindowForAsyncInserts:              wrapperspb.Int64(300),
								ReplicatedDeduplicationWindowSecondsForAsyncInserts:       wrapperspb.Int64(400),
								PartsToDelayInsert:                                        wrapperspb.Int64(10),
								PartsToThrowInsert:                                        wrapperspb.Int64(20),
								MaxReplicatedMergesInQueue:                                wrapperspb.Int64(30),
								NumberOfFreeEntriesInPoolToLowerMaxSizeOfMerge:            wrapperspb.Int64(5),
								MaxBytesToMergeAtMinSpaceInPool:                           wrapperspb.Int64(111),
								MaxBytesToMergeAtMaxSpaceInPool:                           wrapperspb.Int64(222),
								InactivePartsToDelayInsert:                                wrapperspb.Int64(7),
								InactivePartsToThrowInsert:                                wrapperspb.Int64(8),
								MinBytesForWidePart:                                       wrapperspb.Int64(1024),
								MinRowsForWidePart:                                        wrapperspb.Int64(2048),
								TtlOnlyDropParts:                                          wrapperspb.Bool(true),
								MergeWithTtlTimeout:                                       wrapperspb.Int64(300),
								MergeWithRecompressionTtlTimeout:                          wrapperspb.Int64(400),
								MaxPartsInTotal:                                           wrapperspb.Int64(500),
								MaxNumberOfMergesWithTtlInPool:                            wrapperspb.Int64(3),
								CleanupDelayPeriod:                                        wrapperspb.Int64(600),
								NumberOfFreeEntriesInPoolToExecuteMutation:                wrapperspb.Int64(4),
								NumberOfFreeEntriesInPoolToExecuteOptimizeEntirePartition: wrapperspb.Int64(6),
								MaxAvgPartSizeForTooManyParts:                             wrapperspb.Int64(700),
								MinAgeToForceMergeSeconds:                                 wrapperspb.Int64(800),
								MinAgeToForceMergeOnPartitionOnly:                         wrapperspb.Bool(false),
								MergeSelectingSleepMs:                                     wrapperspb.Int64(900),
								CheckSampleColumnIsCorrect:                                wrapperspb.Bool(true),
								MergeMaxBlockSize:                                         wrapperspb.Int64(1000),
								MaxMergeSelectingSleepMs:                                  wrapperspb.Int64(1100),
								MaxCleanupDelayPeriod:                                     wrapperspb.Int64(1200),
								DeduplicateMergeProjectionMode:                            clickhouseConfig.ClickhouseConfig_MergeTree_DEDUPLICATE_MERGE_PROJECTION_MODE_DROP,
								LightweightMutationProjectionMode:                         clickhouseConfig.ClickhouseConfig_MergeTree_LIGHTWEIGHT_MUTATION_PROJECTION_MODE_REBUILD,
								MaterializeTtlRecalculateOnly:                             wrapperspb.Bool(true),
								FsyncAfterInsert:                                          wrapperspb.Bool(true),
								FsyncPartDirectory:                                        wrapperspb.Bool(false),
								MinCompressedBytesToFsyncAfterFetch:                       wrapperspb.Int64(1300),
								MinCompressedBytesToFsyncAfterMerge:                       wrapperspb.Int64(1400),
								MinRowsToFsyncAfterMerge:                                  wrapperspb.Int64(1500),
							},
							Compression: []*clickhouseConfig.ClickhouseConfig_Compression{
								{
									Method:           clickhouseConfig.ClickhouseConfig_Compression_LZ4,
									MinPartSize:      1024,
									MinPartSizeRatio: 0.5,
									Level:            wrapperspb.Int64(3),
								},
								{
									Method:           clickhouseConfig.ClickhouseConfig_Compression_ZSTD,
									MinPartSize:      2048,
									MinPartSizeRatio: 0.75,
									Level:            wrapperspb.Int64(5),
								},
							},
							GraphiteRollup: []*clickhouseConfig.ClickhouseConfig_GraphiteRollup{
								{
									Name: "rollup_1",
									Patterns: []*clickhouseConfig.ClickhouseConfig_GraphiteRollup_Pattern{
										{
											Regexp:   "^cpu\\.",
											Function: "max",
											Retention: []*clickhouseConfig.ClickhouseConfig_GraphiteRollup_Pattern_Retention{
												{
													Age:       60,
													Precision: 10,
												},
												{
													Age:       600,
													Precision: 60,
												},
											},
										},
										{
											Regexp:   "^disk\\.",
											Function: "avg",
											Retention: []*clickhouseConfig.ClickhouseConfig_GraphiteRollup_Pattern_Retention{
												{
													Age:       300,
													Precision: 30,
												},
											},
										},
									},
									PathColumnName:    "path",
									TimeColumnName:    "time",
									ValueColumnName:   "value",
									VersionColumnName: "version",
								},
								{
									Name: "rollup_2",
									Patterns: []*clickhouseConfig.ClickhouseConfig_GraphiteRollup_Pattern{
										{
											Regexp:   ".*",
											Function: "sum",
											Retention: []*clickhouseConfig.ClickhouseConfig_GraphiteRollup_Pattern_Retention{
												{
													Age:       120,
													Precision: 30,
												},
											},
										},
									},
									PathColumnName:    "p",
									TimeColumnName:    "t",
									ValueColumnName:   "v",
									VersionColumnName: "ver",
								},
							},
							Kafka: &clickhouseConfig.ClickhouseConfig_Kafka{
								SecurityProtocol:                 clickhouseConfig.ClickhouseConfig_Kafka_SECURITY_PROTOCOL_PLAINTEXT,
								SaslMechanism:                    clickhouseConfig.ClickhouseConfig_Kafka_SASL_MECHANISM_PLAIN,
								SaslUsername:                     "kafka-user",
								SaslPassword:                     "kafka-pass",
								EnableSslCertificateVerification: wrapperspb.Bool(true),
								MaxPollIntervalMs:                wrapperspb.Int64(300000),
								SessionTimeoutMs:                 wrapperspb.Int64(60000),
								Debug:                            clickhouseConfig.ClickhouseConfig_Kafka_DEBUG_ALL,
								AutoOffsetReset:                  clickhouseConfig.ClickhouseConfig_Kafka_AUTO_OFFSET_RESET_EARLIEST,
								MessageMaxBytes:                  wrapperspb.Int64(1000000),
								BatchSize:                        wrapperspb.Int64(1000000),
							},
							Rabbitmq: &clickhouseConfig.ClickhouseConfig_Rabbitmq{
								Username: "rmq-user",
								Password: "rmq-pass",
								Vhost:    "rmq-vhost",
							},
							QueryMaskingRules: []*clickhouseConfig.ClickhouseConfig_QueryMaskingRule{
								{
									Name:    "mask_passwords",
									Regexp:  "(?i)password\\s*=?\\s*'[^']*'",
									Replace: "password='***'",
								},
								{
									Name:    "mask_tokens",
									Regexp:  "(?i)token\\s*=?\\s*'[^']*'",
									Replace: "token='***'",
								},
							},
							QueryCache: &clickhouseConfig.ClickhouseConfig_QueryCache{
								MaxSizeInBytes:      wrapperspb.Int64(1_000_000),
								MaxEntries:          wrapperspb.Int64(10_000),
								MaxEntrySizeInBytes: wrapperspb.Int64(50_000),
								MaxEntrySizeInRows:  wrapperspb.Int64(1_000),
							},
							JdbcBridge: &clickhouseConfig.ClickhouseConfig_JdbcBridge{
								Host: "jdbc-bridge-host",
								Port: wrapperspb.Int64(9019),
							},
							MysqlProtocol: wrapperspb.Bool(true),
							CustomMacros: []*clickhouseConfig.ClickhouseConfig_Macro{
								{
									Name:  "shard",
									Value: "shard_01",
								},
								{
									Name:  "replica",
									Value: "replica_01",
								},
							},
						},
						Resources: &clickhouse.Resources{
							ResourcePresetId: "s2.micro",
							DiskTypeId:       "network-ssd",
							DiskSize:         datasize.ToBytes(16),
						},
						DiskSizeAutoscaling: &clickhouse.DiskSizeAutoscaling{
							DiskSizeLimit:           wrapperspb.Int64(datasize.ToBytes(5)),
							PlannedUsageThreshold:   wrapperspb.Int64(20),
							EmergencyUsageThreshold: wrapperspb.Int64(20),
						},
						DefaultUserSettings: &clickhouse.UserSettings{
							MaxThreads:       wrapperspb.Int64(8),
							MaxMemoryUsage:   wrapperspb.Int64(1000000000),
							ReadOverflowMode: clickhouse.UserSettings_OVERFLOW_MODE_THROW,
							JoinAlgorithm: []clickhouse.UserSettings_JoinAlgorithm{
								clickhouse.UserSettings_JOIN_ALGORITHM_HASH,
							},
						},
					},
					Zookeeper: &clickhouse.ConfigSpec_Zookeeper{
						Resources: &clickhouse.Resources{
							ResourcePresetId: "b3-c1-m4",
							DiskTypeId:       "network-ssd",
							DiskSize:         datasize.ToBytes(10),
						},
						DiskSizeAutoscaling: &clickhouse.DiskSizeAutoscaling{
							DiskSizeLimit:           wrapperspb.Int64(datasize.ToBytes(10)),
							PlannedUsageThreshold:   wrapperspb.Int64(30),
							EmergencyUsageThreshold: wrapperspb.Int64(40),
						},
					},
					BackupWindowStart: &timeofday.TimeOfDay{
						Hours:   3,
						Minutes: 15,
					},
					Access: &clickhouse.Access{
						DataLens:     false,
						WebSql:       false,
						Metrika:      false,
						Serverless:   true,
						DataTransfer: true,
						YandexQuery:  true,
					},
					CloudStorage: &clickhouse.CloudStorage{
						Enabled:          true,
						MoveFactor:       wrapperspb.Double(3),
						DataCacheEnabled: wrapperspb.Bool(true),
						DataCacheMaxSize: wrapperspb.Int64(32),
						PreferNotToMerge: wrapperspb.Bool(false),
						BucketMaxSize:    wrapperspb.Int64(1073741824),
					},
					ConnectionManager: &mdbv1.ClusterConnectionManager{
						Enabled:             wrapperspb.Bool(true),
						ConnectionsFolderId: "connections-folder",
						SecretsFolderId:     "secrets-folder",
					},
					SqlDatabaseManagement:  wrapperspb.Bool(true),
					SqlUserManagement:      wrapperspb.Bool(true),
					AdminPassword:          "",
					EmbeddedKeeper:         wrapperspb.Bool(false),
					BackupRetainPeriodDays: wrapperspb.Int64(14),
					PerformanceDiagnostics: &clickhouse.PerformanceDiagnostics{
						Enabled:                  wrapperspb.Bool(true),
						ProcessesRefreshInterval: durationpb.New(time.Duration(20 * time.Second)),
					},
				},
				DatabaseSpecs: []*clickhouse.DatabaseSpec{
					&clickhouse.DatabaseSpec{
						Name:   "default_database",
						Engine: clickhouse.DatabaseEngine_DATABASE_ENGINE_UNSPECIFIED,
					},
				},
				ShardSpecs: []*clickhouse.ShardSpec{
					{
						Name: "shard1",
						ConfigSpec: &clickhouse.ShardConfigSpec{
							Clickhouse: &clickhouse.ShardConfigSpec_Clickhouse{
								Weight: wrapperspb.Int64(10),
								Resources: &clickhouse.Resources{
									ResourcePresetId: "s2.small",
									DiskTypeId:       "network-ssd",
									DiskSize:         datasize.ToBytes(20),
								},
							},
						},
					},
					{
						Name: "shard2",
						ConfigSpec: &clickhouse.ShardConfigSpec{
							Clickhouse: &clickhouse.ShardConfigSpec_Clickhouse{
								Weight: wrapperspb.Int64(20),
								Resources: &clickhouse.Resources{
									ResourcePresetId: "s2.medium",
									DiskTypeId:       "network-ssd",
									DiskSize:         datasize.ToBytes(40),
								},
								DiskSizeAutoscaling: &clickhouse.DiskSizeAutoscaling{
									DiskSizeLimit:           wrapperspb.Int64(datasize.ToBytes(15)),
									PlannedUsageThreshold:   wrapperspb.Int64(66),
									EmergencyUsageThreshold: wrapperspb.Int64(77),
								},
							},
						},
					},
				},
				DeletionProtection: true,
				SecurityGroupIds:   []string{"test-sg"},
				MaintenanceWindows: &mdbv1.MaintenanceWindows{Policy: &mdbv1.MaintenanceWindows_Anytime{
					Anytime: &mdbv1.AnytimeMaintenanceWindow{},
				}},
				DiskEncryptionKeyId: wrapperspb.String("test-key"),
			},
			expectedFormatSchemaRequests: []*clickhouse.CreateFormatSchemaRequest{
				{
					ClusterId:        clusterId,
					FormatSchemaName: "schema1",
					Type:             clickhouse.FormatSchemaType_FORMAT_SCHEMA_TYPE_PROTOBUF,
					Uri:              "s3://bucket/schema1.proto",
				},
				{
					ClusterId:        clusterId,
					FormatSchemaName: "schema2",
					Type:             clickhouse.FormatSchemaType_FORMAT_SCHEMA_TYPE_CAPNPROTO,
					Uri:              "s3://bucket/schema2.capnp",
				},
			},
			expectedMlModelRequests: []*clickhouse.CreateMlModelRequest{
				{
					ClusterId:   clusterId,
					MlModelName: "model1",
					Type:        clickhouse.MlModelType_ML_MODEL_TYPE_CATBOOST,
					Uri:         "s3://bucket/model1.cbm",
				},
				{
					ClusterId:   clusterId,
					MlModelName: "model2",
					Type:        clickhouse.MlModelType_ML_MODEL_TYPE_CATBOOST,
					Uri:         "s3://bucket/model2.tf",
				},
			},
			expectedShardGroupRequests: []*clickhouse.CreateClusterShardGroupRequest{
				{
					ClusterId:      clusterId,
					ShardGroupName: "group1",
					Description:    "first group",
					ShardNames:     []string{"shard1", "shard2"},
				},
				{
					ClusterId:      clusterId,
					ShardGroupName: "group2",
					Description:    "second group",
					ShardNames:     []string{"shard3"},
				},
			},
			expectedExtensionRequests: []*clickhouse.CreateClusterExtensionRequest{
				{
					ClusterId:     clusterId,
					ExtensionSpec: &clickhouse.ExtensionSpec{Name: "geodb", Version: "2025.11.25-112243"},
				},
				{
					ClusterId:     clusterId,
					ExtensionSpec: &clickhouse.ExtensionSpec{Name: "catboost", Version: ""},
				},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.testname, func(t *testing.T) {
			t.Parallel()

			cluster := &models.ClusterResource{}
			diags := c.reqVal.As(ctx, cluster, datasize.DefaultOpts)
			if diags.HasError() {
				t.Errorf(
					"Unexpected diagnostics in As() for %s: %v",
					c.testname,
					diags.Errors(),
				)
				return
			}

			// Check create cluster request
			req := prepareClusterCreateRequest(ctx, cluster, "", &config.State{}, &diags, c.hostSpecs)
			if diags.HasError() != c.expectedError {
				t.Errorf(
					"Unexpected diagnostics status %s: expectedError=%t, actual=%t, errors=%v",
					c.testname,
					c.expectedError,
					diags.HasError(),
					diags.Errors(),
				)
				return
			}
			utils.AssertProtoEqual(t, c.testname, c.expectedClusterRequest, req)

			// Check create format schema requests
			fsReqs := prepareFormatSchemasCreateRequests(ctx, cluster, nil, &diags)
			if diags.HasError() != c.expectedError {
				t.Errorf(
					"Unexpected diagnostics status %s: expectedError=%t, actual=%t, errors=%v",
					c.testname,
					c.expectedError,
					diags.HasError(),
					diags.Errors(),
				)
				return
			}

			if len(fsReqs) != len(c.expectedFormatSchemaRequests) {
				t.Errorf(
					"Unexpected number of format schema requests %s: expected=%d, got=%d",
					c.testname,
					len(c.expectedFormatSchemaRequests),
					len(fsReqs),
				)
				return
			}

			mapFormatSchemaNameRequest := map[string]*clickhouse.CreateFormatSchemaRequest{}
			for _, req := range fsReqs {
				mapFormatSchemaNameRequest[req.FormatSchemaName] = req
			}

			for _, expReq := range c.expectedFormatSchemaRequests {
				actReq, ok := mapFormatSchemaNameRequest[expReq.FormatSchemaName]
				if !ok {
					t.Errorf("Missing format schema request for %q in %s", expReq.FormatSchemaName, c.testname)
					return
				}
				utils.AssertProtoEqual(t, c.testname, expReq, actReq)
			}

			// Check create ml model requests
			mlReqs := prepareMlModelsCreateRequests(ctx, cluster, nil, &diags)
			if diags.HasError() != c.expectedError {
				t.Errorf(
					"Unexpected diagnostics status %s: expectedError=%t, actual=%t, errors=%v",
					c.testname,
					c.expectedError,
					diags.HasError(),
					diags.Errors(),
				)
				return
			}

			if len(mlReqs) != len(c.expectedMlModelRequests) {
				t.Errorf(
					"Unexpected number of ml models requests %s: expected=%d, got=%d",
					c.testname,
					len(c.expectedMlModelRequests),
					len(mlReqs),
				)
				return
			}

			mapMlModelNameRequest := map[string]*clickhouse.CreateMlModelRequest{}
			for _, req := range mlReqs {
				mapMlModelNameRequest[req.MlModelName] = req
			}

			for _, expReq := range c.expectedMlModelRequests {
				actReq, ok := mapMlModelNameRequest[expReq.MlModelName]
				if !ok {
					t.Errorf("Missing ml model request for %q in %s", expReq.MlModelName, c.testname)
					return
				}
				utils.AssertProtoEqual(t, c.testname, expReq, actReq)
			}

			// Check create shard group requests
			sgReqs := prepareShardGroupsCreateRequests(ctx, cluster, nil, nil, &diags)
			if diags.HasError() != c.expectedError {
				t.Errorf(
					"Unexpected diagnostics status %s: expectedError=%t, actual=%t, errors=%v",
					c.testname,
					c.expectedError,
					diags.HasError(),
					diags.Errors(),
				)
				return
			}

			if len(sgReqs) != len(c.expectedShardGroupRequests) {
				t.Errorf(
					"Unexpected number of ml models requests %s: expected=%d, got=%d",
					c.testname,
					len(c.expectedShardGroupRequests),
					len(sgReqs),
				)
				return
			}

			mapShardGroupNameRequest := map[string]*clickhouse.CreateClusterShardGroupRequest{}
			for _, req := range sgReqs {
				mapShardGroupNameRequest[req.ShardGroupName] = req
			}

			for _, expReq := range c.expectedShardGroupRequests {
				actReq, ok := mapShardGroupNameRequest[expReq.ShardGroupName]
				if !ok {
					t.Errorf("Missing shard group request for %q in %s", expReq.ShardGroupName, c.testname)
					return
				}
				utils.AssertProtoEqual(t, c.testname, expReq, actReq)
			}

			// Check create extension requests
			extReqs := prepareExtensionsCreateRequests(ctx, cluster, nil, &diags)
			if diags.HasError() != c.expectedError {
				t.Errorf(
					"Unexpected diagnostics status %s: expectedError=%t, actual=%t, errors=%v",
					c.testname,
					c.expectedError,
					diags.HasError(),
					diags.Errors(),
				)
				return
			}

			if len(extReqs) != len(c.expectedExtensionRequests) {
				t.Errorf(
					"Unexpected number of extension requests %s: expected=%d, got=%d",
					c.testname,
					len(c.expectedExtensionRequests),
					len(extReqs),
				)
				return
			}

			mapExtensionNameRequest := map[string]*clickhouse.CreateClusterExtensionRequest{}
			for _, req := range extReqs {
				mapExtensionNameRequest[req.ExtensionSpec.GetName()] = req
			}

			for _, expReq := range c.expectedExtensionRequests {
				actReq, ok := mapExtensionNameRequest[expReq.ExtensionSpec.GetName()]
				if !ok {
					t.Errorf("Missing extension request for %q in %s", expReq.ExtensionSpec.GetName(), c.testname)
					return
				}
				utils.AssertProtoEqual(t, c.testname, expReq, actReq)
			}
		})
	}
}

func TestYandexProvider_MDBClickHouseClusterPrepareRestoreRequest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	hostSpecs := []*clickhouse.HostSpec{
		{ZoneId: "ru-central1-a", ShardName: "shard1", Type: clickhouse.Host_CLICKHOUSE},
	}

	baseExpected := &clickhouse.RestoreClusterRequest{
		BackupId:    "test-backup-id",
		Name:        "test-cluster",
		FolderId:    "test-folder-1",
		NetworkId:   "test-network",
		Environment: clickhouse.Cluster_PRESTABLE,
		HostSpecs:   hostSpecs,
		ConfigSpec:  &clickhouse.ConfigSpec{Version: "26.3", BackupWindowStart: &timeofday.TimeOfDay{}},
	}

	makeCluster := func(includePatterns, excludePatterns []attr.Value) *models.ClusterResource {
		cfg := minimalConfig.Attributes()
		cfg["restore"] = types.ObjectValueMust(
			models.RestoreAttrTypes,
			map[string]attr.Value{
				"backup_id":        types.StringValue("test-backup-id"),
				"include_patterns": types.ListValueMust(types.StringType, includePatterns),
				"exclude_patterns": types.ListValueMust(types.StringType, excludePatterns),
			},
		)
		reqVal := types.ObjectValueMust(models.ClusterResourceAttrTypes, cfg)
		cluster := &models.ClusterResource{}
		diags := reqVal.As(ctx, cluster, datasize.DefaultOpts)
		if diags.HasError() {
			t.Fatalf("Unexpected diagnostics in As(): %v", diags.Errors())
		}
		return cluster
	}

	t.Run("include_patterns", func(t *testing.T) {
		cluster := makeCluster([]attr.Value{types.StringValue("default.*")}, nil)
		expected := proto.Clone(baseExpected).(*clickhouse.RestoreClusterRequest)
		expected.PartialRestore = &clickhouse.PartialRestoreSpec{
			IncludePatterns: []string{"default.*"},
		}
		req, diags := prepareRestoreRequest(ctx, cluster, "", &config.State{}, hostSpecs)
		if diags.HasError() {
			t.Fatalf("Unexpected error: %v", diags.Errors())
		}
		utils.AssertProtoEqual(t, "PartialRestore include", expected, req)
	})

	t.Run("exclude_patterns", func(t *testing.T) {
		cluster := makeCluster(nil, []attr.Value{types.StringValue("secret.*")})
		expected := proto.Clone(baseExpected).(*clickhouse.RestoreClusterRequest)
		expected.PartialRestore = &clickhouse.PartialRestoreSpec{
			ExcludePatterns: []string{"secret.*"},
		}
		req, diags := prepareRestoreRequest(ctx, cluster, "", &config.State{}, hostSpecs)
		if diags.HasError() {
			t.Fatalf("Unexpected error: %v", diags.Errors())
		}
		utils.AssertProtoEqual(t, "PartialRestore exclude", expected, req)
	})
}

func TestExpandCloudStorage_EnabledTrueWithUnknownOptionalFields(t *testing.T) {
	ctx := context.Background()

	cs := types.ObjectValueMust(
		models.CloudStorageAttrTypes,
		map[string]attr.Value{
			"enabled":             types.BoolValue(true),
			"move_factor":         types.NumberUnknown(),
			"data_cache_enabled":  types.BoolUnknown(),
			"data_cache_max_size": types.Int64Unknown(),
			"prefer_not_to_merge": types.BoolUnknown(),
			"bucket_max_size":     types.Int64Unknown(),
		},
	)

	var diags diag.Diagnostics
	got := models.ExpandCloudStorage(ctx, cs, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags.Errors())
	}
	if got == nil {
		t.Fatalf("expected non-nil CloudStorage, got nil")
	}
	if !got.Enabled {
		t.Errorf("expected Enabled=true, got false")
	}
	if got.MoveFactor != nil {
		t.Errorf("expected MoveFactor to be nil for Unknown, got %v", got.MoveFactor)
	}
	if got.DataCacheEnabled != nil {
		t.Errorf("expected DataCacheEnabled to be nil for Unknown, got %v", got.DataCacheEnabled)
	}
	if got.DataCacheMaxSize != nil {
		t.Errorf("expected DataCacheMaxSize to be nil for Unknown, got %v", got.DataCacheMaxSize)
	}
	if got.PreferNotToMerge != nil {
		t.Errorf("expected PreferNotToMerge to be nil for Unknown, got %v", got.PreferNotToMerge)
	}
	if got.BucketMaxSize != nil {
		t.Errorf("expected BucketMaxSize to be nil for Unknown, got %v", got.BucketMaxSize)
	}
}

func TestYandexProvider_MDBClickHouseClusterPrepareExternalDictionaryCreateRequests(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	makeCluster := func(dicts types.Map) *models.ClusterResource {
		cfg := minimalConfig.Attributes()
		cfg["external_dictionary"] = dicts
		reqVal := types.ObjectValueMust(models.ClusterResourceAttrTypes, cfg)
		cluster := &models.ClusterResource{}
		diags := reqVal.As(ctx, cluster, datasize.DefaultOpts)
		if diags.HasError() {
			t.Fatalf("Unexpected diagnostics in As(): %v", diags.Errors())
		}
		return cluster
	}

	dictStructure := types.ObjectValueMust(
		models.DictionaryStructureAttrTypes,
		map[string]attr.Value{
			"id": types.ObjectValueMust(
				models.DictionaryIdAttrTypes,
				map[string]attr.Value{"name": types.StringValue("id")},
			),
			"key":       types.ObjectNull(models.DictionaryKeyAttrTypes),
			"range_min": types.ObjectNull(models.DictionaryAttributeAttrTypes),
			"range_max": types.ObjectNull(models.DictionaryAttributeAttrTypes),
			"attributes": types.ListValueMust(
				types.ObjectType{AttrTypes: models.DictionaryAttributeAttrTypes},
				[]attr.Value{
					types.ObjectValueMust(
						models.DictionaryAttributeAttrTypes,
						map[string]attr.Value{
							"name":         types.StringValue("city"),
							"type":         types.StringValue("String"),
							"null_value":   types.StringValue(""),
							"expression":   types.StringValue(""),
							"hierarchical": types.BoolValue(false),
							"injective":    types.BoolValue(false),
						},
					),
				},
			),
		},
	)

	rangeLifetime := types.ObjectValueMust(
		models.DictionaryLifetimeAttrTypes,
		map[string]attr.Value{
			"fixed_lifetime": types.Int64Null(),
			"range": types.ObjectValueMust(
				models.DictionaryLifetimeRangeAttrTypes,
				map[string]attr.Value{
					"min": types.Int64Value(100),
					"max": types.Int64Value(500),
				},
			),
		},
	)

	makeDict := func(lifetime types.Object, source types.Object) types.Object {
		return types.ObjectValueMust(
			models.ExternalDictionaryAttrTypes,
			map[string]attr.Value{
				"structure": dictStructure,
				"layout":    dictFlatLayoutTF,
				"lifetime":  lifetime,
				"source":    source,
			},
		)
	}

	expectedStructure := &clickhouseConfig.ClickhouseConfig_ExternalDictionary_Structure{
		Id: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_Structure_Id{Name: "id"},
		Attributes: []*clickhouseConfig.ClickhouseConfig_ExternalDictionary_Structure_Attribute{
			{Name: "city", Type: "String"},
		},
	}
	expectedLayout := &clickhouseConfig.ClickhouseConfig_ExternalDictionary_Layout{
		Type: clickhouseConfig.ClickhouseConfig_ExternalDictionary_Layout_FLAT,
	}
	expectedFixedLifetime := &clickhouseConfig.ClickhouseConfig_ExternalDictionary_FixedLifetime{
		FixedLifetime: 300,
	}
	expectedRangeLifetime := &clickhouseConfig.ClickhouseConfig_ExternalDictionary_LifetimeRange{
		LifetimeRange: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_Range{Min: 100, Max: 500},
	}

	httpSource := makeDictSourceTF("http_source", types.ObjectValueMust(
		models.DictionaryHttpSourceAttrTypes,
		map[string]attr.Value{
			"url":     types.StringValue("https://example.com/dict"),
			"format":  types.StringValue("CSV"),
			"headers": types.ListNull(types.ObjectType{AttrTypes: models.DictionaryHttpHeaderAttrTypes}),
		},
	))

	cases := []struct {
		name             string
		dicts            types.Map
		expectedRequests []*clickhouse.CreateClusterExternalDictionaryRequest
	}{
		{
			name:  "http_source",
			dicts: makeDictMapTF(map[string]types.Object{"http_dict": makeDict(dictFixed300LifetimeTF, httpSource)}),
			expectedRequests: []*clickhouse.CreateClusterExternalDictionaryRequest{
				{
					ClusterId: clusterId,
					ExternalDictionary: &clickhouseConfig.ClickhouseConfig_ExternalDictionary{
						Name:      "http_dict",
						Structure: expectedStructure,
						Layout:    expectedLayout,
						Lifetime:  expectedFixedLifetime,
						Source: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_HttpSource_{
							HttpSource: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_HttpSource{
								Url:    "https://example.com/dict",
								Format: "CSV",
							},
						},
					},
				},
			},
		},
		{
			name: "http_source_with_headers",
			dicts: makeDictMapTF(map[string]types.Object{"http_headers_dict": makeDict(dictFixed300LifetimeTF, makeDictSourceTF("http_source",
				types.ObjectValueMust(
					models.DictionaryHttpSourceAttrTypes,
					map[string]attr.Value{
						"url":    types.StringValue("https://example.com/dict"),
						"format": types.StringValue("TSV"),
						"headers": types.ListValueMust(
							types.ObjectType{AttrTypes: models.DictionaryHttpHeaderAttrTypes},
							[]attr.Value{
								types.ObjectValueMust(
									models.DictionaryHttpHeaderAttrTypes,
									map[string]attr.Value{
										"name":  types.StringValue("X-Auth-Token"),
										"value": types.StringValue("secret123"),
									},
								),
							},
						),
					},
				),
			))}),
			expectedRequests: []*clickhouse.CreateClusterExternalDictionaryRequest{
				{
					ClusterId: clusterId,
					ExternalDictionary: &clickhouseConfig.ClickhouseConfig_ExternalDictionary{
						Name:      "http_headers_dict",
						Structure: expectedStructure,
						Layout:    expectedLayout,
						Lifetime:  expectedFixedLifetime,
						Source: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_HttpSource_{
							HttpSource: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_HttpSource{
								Url:    "https://example.com/dict",
								Format: "TSV",
								Headers: []*clickhouseConfig.ClickhouseConfig_ExternalDictionary_HttpSource_Header{
									{Name: "X-Auth-Token", Value: "secret123"},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "clickhouse_source",
			dicts: makeDictMapTF(map[string]types.Object{"ch_dict": makeDict(dictFixed300LifetimeTF, makeDictSourceTF("clickhouse_source",
				types.ObjectValueMust(
					models.DictionaryClickhouseSourceAttrTypes,
					map[string]attr.Value{
						"db":       types.StringValue("default"),
						"table":    types.StringValue("cities"),
						"host":     types.StringValue("rc1a-ch.mdb.yandexcloud.net"),
						"port":     types.Int64Value(9000),
						"user":     types.StringValue("ch_user"),
						"password": types.StringValue("ch_pass"),
						"where":    types.StringValue(""),
						"secure":   types.BoolNull(),
					},
				),
			))}),
			expectedRequests: []*clickhouse.CreateClusterExternalDictionaryRequest{
				{
					ClusterId: clusterId,
					ExternalDictionary: &clickhouseConfig.ClickhouseConfig_ExternalDictionary{
						Name:      "ch_dict",
						Structure: expectedStructure,
						Layout:    expectedLayout,
						Lifetime:  expectedFixedLifetime,
						Source: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_ClickhouseSource_{
							ClickhouseSource: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_ClickhouseSource{
								Db:       "default",
								Table:    "cities",
								Host:     "rc1a-ch.mdb.yandexcloud.net",
								Port:     9000,
								User:     "ch_user",
								Password: "ch_pass",
							},
						},
					},
				},
			},
		},
		{
			name: "mongodb_source",
			dicts: makeDictMapTF(map[string]types.Object{"mongo_dict": makeDict(dictFixed300LifetimeTF, makeDictSourceTF("mongodb_source",
				types.ObjectValueMust(
					models.DictionaryMongodbSourceAttrTypes,
					map[string]attr.Value{
						"db":         types.StringValue("default"),
						"collection": types.StringValue("cities"),
						"host":       types.StringValue("rc1a-mongo.mdb.yandexcloud.net"),
						"port":       types.Int64Value(27018),
						"user":       types.StringValue("mongo_user"),
						"password":   types.StringValue("mongo_pass"),
						"options":    types.StringValue(""),
					},
				),
			))}),
			expectedRequests: []*clickhouse.CreateClusterExternalDictionaryRequest{
				{
					ClusterId: clusterId,
					ExternalDictionary: &clickhouseConfig.ClickhouseConfig_ExternalDictionary{
						Name:      "mongo_dict",
						Structure: expectedStructure,
						Layout:    expectedLayout,
						Lifetime:  expectedFixedLifetime,
						Source: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_MongodbSource_{
							MongodbSource: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_MongodbSource{
								Db:         "default",
								Collection: "cities",
								Host:       "rc1a-mongo.mdb.yandexcloud.net",
								Port:       27018,
								User:       "mongo_user",
								Password:   "mongo_pass",
							},
						},
					},
				},
			},
		},
		{
			name: "postgresql_source",
			dicts: makeDictMapTF(map[string]types.Object{"pg_dict": makeDict(dictFixed300LifetimeTF, makeDictSourceTF("postgresql_source",
				types.ObjectValueMust(
					models.DictionaryPostgresqlSourceAttrTypes,
					map[string]attr.Value{
						"db":               types.StringValue("mydb"),
						"table":            types.StringValue("cities"),
						"hosts":            types.ListValueMust(types.StringType, []attr.Value{types.StringValue("rc1b-pg.mdb.yandexcloud.net")}),
						"port":             types.Int64Value(6432),
						"user":             types.StringValue("pg_user"),
						"password":         types.StringValue("pg_pass"),
						"invalidate_query": types.StringValue(""),
						"ssl_mode":         types.StringValue("VERIFY_FULL"),
					},
				),
			))}),
			expectedRequests: []*clickhouse.CreateClusterExternalDictionaryRequest{
				{
					ClusterId: clusterId,
					ExternalDictionary: &clickhouseConfig.ClickhouseConfig_ExternalDictionary{
						Name:      "pg_dict",
						Structure: expectedStructure,
						Layout:    expectedLayout,
						Lifetime:  expectedFixedLifetime,
						Source: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_PostgresqlSource_{
							PostgresqlSource: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_PostgresqlSource{
								Db:       "mydb",
								Table:    "cities",
								Hosts:    []string{"rc1b-pg.mdb.yandexcloud.net"},
								Port:     6432,
								User:     "pg_user",
								Password: "pg_pass",
								SslMode:  clickhouseConfig.ClickhouseConfig_ExternalDictionary_PostgresqlSource_VERIFY_FULL,
							},
						},
					},
				},
			},
		},
		{
			name: "mysql_source",
			dicts: makeDictMapTF(map[string]types.Object{"mysql_dict": makeDict(dictFixed300LifetimeTF, makeDictSourceTF("mysql_source",
				types.ObjectValueMust(
					models.DictionaryMysqlSourceAttrTypes,
					map[string]attr.Value{
						"db":               types.StringValue("mydb"),
						"table":            types.StringValue("cities"),
						"port":             types.Int64Value(3306),
						"user":             types.StringValue("mysql_user"),
						"password":         types.StringValue("mysql_pass"),
						"where":            types.StringValue(""),
						"invalidate_query": types.StringValue(""),
						"close_connection": types.BoolNull(),
						"share_connection": types.BoolNull(),
						"replicas": types.ListValueMust(
							types.ObjectType{AttrTypes: models.DictionaryMysqlReplicaAttrTypes},
							[]attr.Value{
								types.ObjectValueMust(
									models.DictionaryMysqlReplicaAttrTypes,
									map[string]attr.Value{
										"host":     types.StringValue("rc1b-mysql.mdb.yandexcloud.net"),
										"priority": types.Int64Value(1),
										"port":     types.Int64Value(3306),
										"user":     types.StringValue("replica_user"),
										"password": types.StringValue("replica_pass"),
									},
								),
								types.ObjectValueMust(
									models.DictionaryMysqlReplicaAttrTypes,
									map[string]attr.Value{
										"host":     types.StringValue("rc1d-mysql.mdb.yandexcloud.net"),
										"priority": types.Int64Value(2),
										"port":     types.Int64Value(3306),
										"user":     types.StringValue("replica_user"),
										"password": types.StringValue("replica_pass"),
									},
								),
							},
						),
					},
				),
			))}),
			expectedRequests: []*clickhouse.CreateClusterExternalDictionaryRequest{
				{
					ClusterId: clusterId,
					ExternalDictionary: &clickhouseConfig.ClickhouseConfig_ExternalDictionary{
						Name:      "mysql_dict",
						Structure: expectedStructure,
						Layout:    expectedLayout,
						Lifetime:  expectedFixedLifetime,
						Source: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_MysqlSource_{
							MysqlSource: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_MysqlSource{
								Db:       "mydb",
								Table:    "cities",
								Port:     3306,
								User:     "mysql_user",
								Password: "mysql_pass",
								Replicas: []*clickhouseConfig.ClickhouseConfig_ExternalDictionary_MysqlSource_Replica{
									{Host: "rc1b-mysql.mdb.yandexcloud.net", Priority: 1, Port: 3306, User: "replica_user", Password: "replica_pass"},
									{Host: "rc1d-mysql.mdb.yandexcloud.net", Priority: 2, Port: 3306, User: "replica_user", Password: "replica_pass"},
								},
							},
						},
					},
				},
			},
		},
		{
			name:  "range_lifetime",
			dicts: makeDictMapTF(map[string]types.Object{"range_dict": makeDict(rangeLifetime, httpSource)}),
			expectedRequests: []*clickhouse.CreateClusterExternalDictionaryRequest{
				{
					ClusterId: clusterId,
					ExternalDictionary: &clickhouseConfig.ClickhouseConfig_ExternalDictionary{
						Name:      "range_dict",
						Structure: expectedStructure,
						Layout:    expectedLayout,
						Lifetime:  expectedRangeLifetime,
						Source: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_HttpSource_{
							HttpSource: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_HttpSource{
								Url:    "https://example.com/dict",
								Format: "CSV",
							},
						},
					},
				},
			},
		},
		{
			name:             "empty_list",
			dicts:            types.MapValueMust(types.ObjectType{AttrTypes: models.ExternalDictionaryAttrTypes}, map[string]attr.Value{}),
			expectedRequests: nil,
		},
		{
			name: "multiple_dicts",
			dicts: makeDictMapTF(map[string]types.Object{
				"dict_one": makeDict(dictFixed300LifetimeTF, httpSource),
				"dict_two": makeDict(dictFixed300LifetimeTF, makeDictSourceTF("clickhouse_source",
					types.ObjectValueMust(
						models.DictionaryClickhouseSourceAttrTypes,
						map[string]attr.Value{
							"db":       types.StringValue("default"),
							"table":    types.StringValue("regions"),
							"host":     types.StringValue("rc1b-ch.mdb.yandexcloud.net"),
							"port":     types.Int64Value(9000),
							"user":     types.StringValue("ch_user"),
							"password": types.StringValue("ch_pass"),
							"where":    types.StringValue(""),
							"secure":   types.BoolNull(),
						},
					),
				)),
			}),
			expectedRequests: []*clickhouse.CreateClusterExternalDictionaryRequest{
				{
					ClusterId: clusterId,
					ExternalDictionary: &clickhouseConfig.ClickhouseConfig_ExternalDictionary{
						Name:      "dict_one",
						Structure: expectedStructure,
						Layout:    expectedLayout,
						Lifetime:  expectedFixedLifetime,
						Source: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_HttpSource_{
							HttpSource: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_HttpSource{
								Url:    "https://example.com/dict",
								Format: "CSV",
							},
						},
					},
				},
				{
					ClusterId: clusterId,
					ExternalDictionary: &clickhouseConfig.ClickhouseConfig_ExternalDictionary{
						Name:      "dict_two",
						Structure: expectedStructure,
						Layout:    expectedLayout,
						Lifetime:  expectedFixedLifetime,
						Source: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_ClickhouseSource_{
							ClickhouseSource: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_ClickhouseSource{
								Db:       "default",
								Table:    "regions",
								Host:     "rc1b-ch.mdb.yandexcloud.net",
								Port:     9000,
								User:     "ch_user",
								Password: "ch_pass",
							},
						},
					},
				},
			},
		},
		{
			name: "ssd_cache_layout",
			dicts: makeDictMapTF(map[string]types.Object{
				"ssd_dict": types.ObjectValueMust(
					models.ExternalDictionaryAttrTypes,
					map[string]attr.Value{
						"structure": dictStructure,
						"layout":    dictSsdCacheLayoutTF,
						"lifetime":  dictFixed300LifetimeTF,
						"source":    httpSource,
					},
				),
			}),
			expectedRequests: []*clickhouse.CreateClusterExternalDictionaryRequest{
				{
					ClusterId: clusterId,
					ExternalDictionary: &clickhouseConfig.ClickhouseConfig_ExternalDictionary{
						Name:      "ssd_dict",
						Structure: expectedStructure,
						Layout: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_Layout{
							Type:            clickhouseConfig.ClickhouseConfig_ExternalDictionary_Layout_SSD_CACHE,
							BlockSize:       4096,
							FileSize:        4294967296,
							ReadBufferSize:  65536,
							WriteBufferSize: 4096,
						},
						Lifetime: expectedFixedLifetime,
						Source: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_HttpSource_{
							HttpSource: &clickhouseConfig.ClickhouseConfig_ExternalDictionary_HttpSource{
								Url:    "https://example.com/dict",
								Format: "CSV",
							},
						},
					},
				},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var diags diag.Diagnostics
			cluster := makeCluster(c.dicts)
			reqs := prepareExternalDictionariesCreateRequests(ctx, cluster, nil, &diags)
			if diags.HasError() {
				t.Fatalf("Unexpected diagnostics: %v", diags.Errors())
			}
			if len(reqs) != len(c.expectedRequests) {
				t.Fatalf("Expected %d request(s), got %d", len(c.expectedRequests), len(reqs))
			}
			for i, expected := range c.expectedRequests {
				utils.AssertProtoEqual(t, c.name, expected, reqs[i])
			}
		})
	}
}

func TestShardGroupInitialCreatePassword(t *testing.T) {
	ctx := context.Background()
	plan := testShardGroupCluster(t, testExternalShard(t, "external", testExternalReplica("host")))
	before := plan.ShardGroup
	config := externalReplicaMap{{"analytics", "external", "host"}: {PasswordWo: types.StringValue("configuration-secret")}}
	var diags diag.Diagnostics
	requests := prepareShardGroupsCreateRequests(ctx, plan, nil, testExternalReplicaPlan(t, plan, config), &diags)
	if diags.HasError() || len(requests) != 1 || requests[0].ExternalShards[0].Replicas[0].Password != "configuration-secret" {
		t.Fatalf("initial create must read the configuration password: %v", diags)
	}
	if !before.Equal(plan.ShardGroup) {
		t.Fatal("request construction must not copy secrets into plan or state")
	}
}
