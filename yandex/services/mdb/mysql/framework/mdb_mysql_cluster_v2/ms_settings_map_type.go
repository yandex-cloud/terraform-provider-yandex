package mdb_mysql_cluster_v2

import (
	"fmt"
	"maps"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	mdbcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"

	config "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/mysql/v1/config"
)

type MsSettingsAttributeInfoProvider struct {
	legacySQLModes bool
}

func (p *MsSettingsAttributeInfoProvider) GetSettingsEnumNames() map[string]map[int32]string {
	if p.legacySQLModes {
		return msLegacySettingsEnumNames
	}
	return msSettingsEnumNames
}

func (p *MsSettingsAttributeInfoProvider) GetSettingsEnumValues() map[string]map[string]int32 {
	if p.legacySQLModes {
		return msLegacySettingsEnumValues
	}
	return msSettingsEnumValues
}

func (p *MsSettingsAttributeInfoProvider) GetSetAttributes() map[string]struct{} {
	return listAttributes
}

var msSettingsEnumNames = map[string]map[int32]string{
	"default_authentication_plugin": config.MysqlConfig8_0_AuthPlugin_name,
	"transaction_isolation":         config.MysqlConfig8_0_TransactionIsolation_name,
	"binlog_row_image":              config.MysqlConfig8_0_BinlogRowImage_name,
	"slave_parallel_type":           config.MysqlConfig8_0_SlaveParallelType_name,
	"sql_mode.element":              config.MysqlConfig9_7_SQLMode_name,
	"log_slow_rate_type":            config.MysqlConfig8_0_LogSlowRateType_name,
	"log_slow_filter_type":          config.MysqlConfig8_0_LogSlowFilterType_name,
	"audit_log_policy":              config.MysqlConfig8_0_AuditLogPolicy_name,
	"innodb_change_buffering":       config.MysqlConfig8_0_InnodbChangeBuffering_name,
}

var msSettingsEnumValues = map[string]map[string]int32{
	"default_authentication_plugin": config.MysqlConfig8_0_AuthPlugin_value,
	"transaction_isolation":         config.MysqlConfig8_0_TransactionIsolation_value,
	"binlog_row_image":              config.MysqlConfig8_0_BinlogRowImage_value,
	"slave_parallel_type":           config.MysqlConfig8_0_SlaveParallelType_value,
	"sql_mode.element":              config.MysqlConfig9_7_SQLMode_value,
	"log_slow_rate_type":            config.MysqlConfig8_0_LogSlowRateType_value,
	"log_slow_filter_type":          config.MysqlConfig8_0_LogSlowFilterType_value,
	"audit_log_policy":              config.MysqlConfig8_0_AuditLogPolicy_value,
	"innodb_change_buffering":       config.MysqlConfig8_0_InnodbChangeBuffering_value,
}

var listAttributes = map[string]struct{}{
	"sql_mode": {},
}

var msLegacySettingsEnumNames = func() map[string]map[int32]string {
	names := maps.Clone(msSettingsEnumNames)
	names["sql_mode.element"] = config.MysqlConfig8_0_SQLMode_name
	return names
}()

var msLegacySettingsEnumValues = func() map[string]map[string]int32 {
	values := maps.Clone(msSettingsEnumValues)
	values["sql_mode.element"] = config.MysqlConfig8_0_SQLMode_value
	return values
}()

var msAttrProvider = &MsSettingsAttributeInfoProvider{}
var msLegacyAttrProvider = &MsSettingsAttributeInfoProvider{legacySQLModes: true}

func NewMsSettingsMapType() mdbcommon.SettingsMapType {
	return mdbcommon.NewSettingsMapType(msAttrProvider)
}

func NewMsSettingsMapValue(elements map[string]attr.Value) (mdbcommon.SettingsMapValue, diag.Diagnostics) {
	return mdbcommon.NewSettingsMapValue(elements, msAttrProvider)
}

func NewMsSettingsMapValueMust(elements map[string]attr.Value) mdbcommon.SettingsMapValue {
	val, d := NewMsSettingsMapValue(elements)
	if d.HasError() {
		panic(fmt.Sprintf("%v", d))
	}

	return val
}

func NewMsSettingsMapNull() mdbcommon.SettingsMapValue {
	return mdbcommon.NewSettingsMapNull()
}
