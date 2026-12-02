package common

import (
	iamshared "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/shared"
	mdbmetadata "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/shared/metadata"
	vpcshared "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/vpc/shared"
)

// ResourceDescriptions preserves the legacy description catalog and its map override semantics.
// New service fields can use service-owned descriptions without extending this catalog.
var ResourceDescriptions = map[string]string{
	"id":                  "The resource identifier.",
	"folder_id":           "The folder identifier that resource belongs to. If it is not provided, the default provider `folder-id` is used.",
	"name":                "The resource name.",
	"description":         "The resource description.",
	"labels":              "A set of key/value label pairs which assigned to resource.",
	"created_at":          "The creation timestamp of the resource.",
	"cloud_id":            "The `Cloud ID` which resource belongs to. If it is not provided, the default provider `cloud-id` is used.",
	"zone":                "The [availability zone](https://yandex.cloud/docs/overview/concepts/geo-scope) where resource is located. If it is not provided, the default provider zone will be used.",
	"deletion_protection": "The `true` value means that resource is protected from accidental deletion.",

	"service_account_id":     iamshared.ServiceAccountIDDescription,
	"network_id":             vpcshared.NetworkIDDescription,
	"subnet_ids":             vpcshared.SubnetIDsDescription,
	"security_group_ids":     vpcshared.SecurityGroupIDsDescription,
	"disk_encryption_key_id": mdbmetadata.DiskEncryptionKeyIDDescription,
}
