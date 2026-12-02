package mdbcommon

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	service "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared"
)

type SettingsAttributeInfoProvider = service.SettingsAttributeInfoProvider

type SettingsMapType = service.SettingsMapType

type SettingsMapValue = service.SettingsMapValue

func NewSettingsMapNull() SettingsMapValue {
	return service.NewSettingsMapNull()
}

func NewSettingsMapUnknown() SettingsMapValue {
	return service.NewSettingsMapUnknown()
}

func NewSettingsMapValue(elements map[string]attr.Value, p SettingsAttributeInfoProvider) (SettingsMapValue, diag.Diagnostics) {
	return service.NewSettingsMapValue(elements, p)
}

func NewSettingsMapValueMust(elements map[string]attr.Value, p SettingsAttributeInfoProvider) SettingsMapValue {
	return service.NewSettingsMapValueMust(elements, p)
}

func NewSettingsMapType(p SettingsAttributeInfoProvider) SettingsMapType {
	return service.NewSettingsMapType(p)
}
