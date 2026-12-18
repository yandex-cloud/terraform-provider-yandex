package pluginsdk

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/compute/v1"
)

func prefixDelegationSchema() *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeList,
		Optional:    true,
		ForceNew:    true,
		Description: "Delegated prefix specifications for this address family.",
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"ipam_cidr_id": {
				Type:         schema.TypeString,
				Optional:     true,
				ForceNew:     true,
				Description:  "ID of an existing IPAM CIDR to delegate. Mutually exclusive with source_ipam_cidr_id and prefix_length.",
				ValidateFunc: validation.StringLenBetween(1, 50),
			},
			"source_ipam_cidr_id": {
				Type:         schema.TypeString,
				Optional:     true,
				ForceNew:     true,
				Description:  "ID of the source IPAM CIDR from which to allocate a prefix. Mutually exclusive with ipam_cidr_id.",
				ValidateFunc: validation.StringLenBetween(1, 50),
			},
			"prefix_length": {
				Type:         schema.TypeInt,
				Optional:     true,
				ForceNew:     true,
				Description:  "Length of the prefix to allocate from source_ipam_cidr_id. Mutually exclusive with ipam_cidr_id.",
				ValidateFunc: validation.IntBetween(0, 128),
			},
		}},
	}
}

func delegatedPrefixesSchema() *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeList,
		Computed:    true,
		Description: "Delegated prefixes allocated to this address family.",
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"ipam_cidr_id": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "ID of the delegated IPAM CIDR.",
			},
			"prefix": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Delegated prefix in CIDR notation.",
			},
		}},
	}
}

func expandPrefixDelegation(value interface{}, maxPrefixLength int) ([]*compute.IpamCidrSpec, error) {
	if value == nil {
		return nil, nil
	}
	result := make([]*compute.IpamCidrSpec, 0, len(value.([]interface{})))
	for _, item := range value.([]interface{}) {
		block, _ := item.(map[string]interface{})
		id, _ := block["ipam_cidr_id"].(string)
		source, _ := block["source_ipam_cidr_id"].(string)
		length, _ := block["prefix_length"].(int)
		if (id == "") == (source == "") {
			return nil, fmt.Errorf("prefix delegation requires exactly one of ipam_cidr_id and source_ipam_cidr_id")
		}
		if id != "" {
			if length != 0 {
				return nil, fmt.Errorf("prefix_length cannot be combined with ipam_cidr_id")
			}
			result = append(result, &compute.IpamCidrSpec{CidrSpec: &compute.IpamCidrSpec_IpamCidrId{IpamCidrId: id}})
		} else {
			if length < 0 || length > maxPrefixLength {
				return nil, fmt.Errorf("prefix_length must be between 0 and %d", maxPrefixLength)
			}
			result = append(result, &compute.IpamCidrSpec{
				CidrSpec: &compute.IpamCidrSpec_PrefixLenSpec_{
					PrefixLenSpec: &compute.IpamCidrSpec_PrefixLenSpec{
						SourceIpamCidrId: source,
						PrefixLength:     int64(length),
					},
				},
			})
		}
	}
	return result, nil
}

func setPrefixDelegation(data map[string]interface{}, v4, v6 *compute.PrimaryAddressSpec) error {
	prefixes4, err := expandPrefixDelegation(data["ipv4_prefix_delegation"], 32)
	if err != nil {
		return err
	}
	if len(prefixes4) > 0 && v4 == nil {
		return fmt.Errorf("ipv4_prefix_delegation requires IPv4")
	}
	if v4 != nil {
		v4.DelegatedPrefixSpecs = prefixes4
	}

	prefixes6, err := expandPrefixDelegation(data["ipv6_prefix_delegation"], 128)
	if err != nil {
		return err
	}
	if len(prefixes6) > 0 && v6 == nil {
		return fmt.Errorf("ipv6_prefix_delegation requires IPv6")
	}
	if v6 != nil {
		v6.DelegatedPrefixSpecs = prefixes6
	}
	return nil
}

func flattenDelegatedPrefixes(prefixes []*compute.IpamCidr) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(prefixes))
	for _, prefix := range prefixes {
		if prefix != nil {
			result = append(result, map[string]interface{}{"ipam_cidr_id": prefix.IpamCidrId, "prefix": prefix.Prefix})
		}
	}
	return result
}

func preservePrefixDelegationSpecs(networkInterfaces []map[string]interface{}, configuredInterfaces []interface{}) {
	for i, actual := range networkInterfaces {
		if i >= len(configuredInterfaces) {
			continue
		}
		configured := configuredInterfaces[i].(map[string]interface{})
		actual["ipv4_prefix_delegation"] = configured["ipv4_prefix_delegation"]
		actual["ipv6_prefix_delegation"] = configured["ipv6_prefix_delegation"]
	}
}
