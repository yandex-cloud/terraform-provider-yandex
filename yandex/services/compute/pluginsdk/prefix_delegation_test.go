package pluginsdk

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/compute/v1"
)

func TestExpandPrefixDelegation(t *testing.T) {
	dynamic := func(source string, length int) map[string]interface{} {
		return map[string]interface{}{"source_ipam_cidr_id": source, "prefix_length": length}
	}

	for _, tc := range []struct {
		name  string
		block map[string]interface{}
		max   int
		fail  bool
	}{
		{"static", map[string]interface{}{"ipam_cidr_id": "cidr"}, 32, false},
		{"dynamic ipv4", dynamic("source", 28), 32, false},
		{"dynamic ipv6", dynamic("source", 80), 128, false},
		{"empty", map[string]interface{}{}, 32, true},
		{"both sources", map[string]interface{}{"ipam_cidr_id": "cidr", "source_ipam_cidr_id": "source", "prefix_length": 24}, 32, true},
		{"ipv4 length", dynamic("source", 33), 32, true},
		{"length without source", map[string]interface{}{"prefix_length": 28}, 32, true},
		{"static with length", map[string]interface{}{"ipam_cidr_id": "cidr", "prefix_length": 28}, 32, true},
		{"zero length", dynamic("source", 0), 32, false},
		{"negative length", dynamic("source", -1), 32, true},
		{"ipv6 length", dynamic("source", 129), 128, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := expandPrefixDelegation([]interface{}{tc.block}, tc.max)
			if tc.fail {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, got, 1)
			if id, _ := tc.block["ipam_cidr_id"].(string); id != "" {
				require.Equal(t, id, got[0].GetIpamCidrId())
			} else {
				allocation := tc.block
				require.Equal(t, allocation["source_ipam_cidr_id"], got[0].GetPrefixLenSpec().GetSourceIpamCidrId())
				require.Equal(t, int64(allocation["prefix_length"].(int)), got[0].GetPrefixLenSpec().GetPrefixLength())
			}
		})
	}
	_, err := expandPrefixDelegation([]interface{}{nil}, 32)
	require.Error(t, err)
	cleared, err := expandPrefixDelegation([]interface{}{}, 32)
	require.NoError(t, err)
	require.Empty(t, cleared)
}

func TestFlattenDelegatedPrefixes(t *testing.T) {
	require.Empty(t, flattenDelegatedPrefixes(nil))
	require.Equal(t, []map[string]interface{}{{"ipam_cidr_id": "cidr", "prefix": "10.0.0.0/28"}}, flattenDelegatedPrefixes([]*compute.IpamCidr{{IpamCidrId: "cidr", Prefix: "10.0.0.0/28"}}))
}

func TestPrefixDelegationRequiresRecreation(t *testing.T) {
	resource := &schema.Resource{Schema: map[string]*schema.Schema{"network_interface": ResourceYandexComputeInstance().Schema["network_interface"]}}
	static := []interface{}{map[string]interface{}{"ipam_cidr_id": "cidr"}}
	changedStatic := []interface{}{map[string]interface{}{"ipam_cidr_id": "other-cidr"}}
	dynamic := []interface{}{map[string]interface{}{"source_ipam_cidr_id": "source", "prefix_length": 28}}
	changedSource := []interface{}{map[string]interface{}{"source_ipam_cidr_id": "other-source", "prefix_length": 28}}
	changedDynamic := []interface{}{map[string]interface{}{"source_ipam_cidr_id": "source", "prefix_length": 29}}
	for _, family := range []string{"ipv4", "ipv6"} {
		for _, tc := range []struct {
			name          string
			before, after []interface{}
		}{
			{"add static", nil, static},
			{"change static", static, changedStatic},
			{"clear static", static, []interface{}{}},
			{"add dynamic", nil, dynamic},
			{"change source", dynamic, changedSource},
			{"change length", dynamic, changedDynamic},
			{"static to dynamic", static, dynamic},
			{"dynamic to static", dynamic, static},
			{"clear dynamic", dynamic, []interface{}{}},
		} {
			t.Run(family+"/"+tc.name, func(t *testing.T) {
				nic := func(prefixes []interface{}) map[string]interface{} {
					return map[string]interface{}{"subnet_id": "subnet", "ipv4": true, "ipv6": family == "ipv6", family + "_prefix_delegation": prefixes}
				}
				old := schema.TestResourceDataRaw(t, resource.Schema, map[string]interface{}{"network_interface": []interface{}{nic(tc.before)}})
				old.SetId("instance")
				diff, err := resource.Diff(context.Background(), old.State(), terraform.NewResourceConfigRaw(map[string]interface{}{"network_interface": []interface{}{nic(tc.after)}}), nil)
				require.NoError(t, err)
				require.NotNil(t, diff)
				require.True(t, diff.RequiresNew(), "changing prefix delegation must recreate the instance")
			})
		}
	}
}

func TestPrefixDelegationOnPrimaryAddressReplacement(t *testing.T) {
	nic := func(v4, v6 string) map[string]interface{} {
		return map[string]interface{}{
			"subnet_id":              "subnet",
			"ipv4":                   true,
			"ip_address":             v4,
			"ipv6":                   true,
			"ipv6_address":           v6,
			"ipv4_prefix_delegation": []interface{}{map[string]interface{}{"ipam_cidr_id": "cidr"}},
			"ipv6_prefix_delegation": []interface{}{map[string]interface{}{"source_ipam_cidr_id": "source", "prefix_length": 80}},
		}
	}
	before := nic("10.0.0.1", "2001:db8::1")
	created, err := expandNetworkInterfaceSpec(before)
	require.NoError(t, err)
	require.Len(t, created.PrimaryV4AddressSpec.GetDelegatedPrefixSpecs(), 1)
	require.Len(t, created.PrimaryV6AddressSpec.GetDelegatedPrefixSpecs(), 1)

	after := nic("10.0.0.2", "2001:db8::2")
	d := schema.TestResourceDataRaw(t, ResourceYandexComputeInstance().Schema, map[string]interface{}{"network_interface": []interface{}{before}})
	d.SetId("instance")
	reqs, _, err := getSpecsForUpdateNetworkInterfaces(d, "network_interface", []interface{}{before}, []interface{}{after})
	require.NoError(t, err)
	require.Len(t, reqs, 1)
	require.ElementsMatch(t, []string{"primary_v4_address_spec", "primary_v6_address_spec"}, reqs[0].UpdateMask.Paths)
	v4 := reqs[0].PrimaryV4AddressSpec.GetDelegatedPrefixSpecs()
	v6 := reqs[0].PrimaryV6AddressSpec.GetDelegatedPrefixSpecs()
	require.Equal(t, created.PrimaryV4AddressSpec.DelegatedPrefixSpecs, v4)
	require.Equal(t, created.PrimaryV6AddressSpec.DelegatedPrefixSpecs, v6)
	require.Equal(t, "cidr", v4[0].GetIpamCidrId())
	require.Equal(t, "source", v6[0].GetPrefixLenSpec().GetSourceIpamCidrId())
	require.Equal(t, int64(80), v6[0].GetPrefixLenSpec().GetPrefixLength())

	after["ipv6"] = false
	after["ipv6_address"] = ""
	_, _, err = getSpecsForUpdateNetworkInterfaces(d, "network_interface", []interface{}{before}, []interface{}{after})
	require.ErrorContains(t, err, "ipv6_prefix_delegation requires IPv6")
}

func TestPreserveDynamicPrefixDelegationOnRefresh(t *testing.T) {
	configured := []interface{}{map[string]interface{}{"ipv4_prefix_delegation": []interface{}{map[string]interface{}{"source_ipam_cidr_id": "source", "prefix_length": 28}}}}
	actual := []map[string]interface{}{{"ipv4_delegated_prefixes": []map[string]interface{}{{"ipam_cidr_id": "allocated", "prefix": "10.0.0.0/28"}}}}
	preservePrefixDelegationSpecs(actual, configured)
	require.Equal(t, configured[0].(map[string]interface{})["ipv4_prefix_delegation"], actual[0]["ipv4_prefix_delegation"])
	expanded, err := expandPrefixDelegation(actual[0]["ipv4_prefix_delegation"], 32)
	require.NoError(t, err)
	require.Equal(t, "source", expanded[0].GetPrefixLenSpec().GetSourceIpamCidrId())
	require.Equal(t, "", expanded[0].GetIpamCidrId())
}
