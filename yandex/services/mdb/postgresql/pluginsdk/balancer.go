package pluginsdk

import (
	"fmt"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	postgresql "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/mdbcommon"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/postgresql/internal/balancer"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

const (
	pgBalancerConfigPath = "config.0.balancer_config"
	pgBalancerPortsPath  = pgBalancerConfigPath + ".0.port_config"
)

func pgBalancerSchema() *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeList,
		Description: balancer.ConfigDescription,
		Optional:    true,
		Computed:    true,
		MaxItems:    1,
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"enabled": {
				Type:        schema.TypeBool,
				Description: balancer.EnabledDescription,
				Optional:    true,
				Computed:    true,
			},
			"port_config": {
				Type:        schema.TypeList,
				Description: balancer.PortConfigDescription,
				Optional:    true,
				Computed:    true,
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"port_type": {
						Type:         schema.TypeString,
						Description:  balancer.PortTypeDescription,
						Required:     true,
						ValidateFunc: validation.StringInSlice(balancer.PortTypes, false),
					},
					"balancing_policy": {
						Type:         schema.TypeString,
						Description:  balancer.PolicyDescription,
						Required:     true,
						ValidateFunc: validation.StringInSlice(balancer.Policies, false),
					},
					"max_lag": {
						Type:         schema.TypeInt,
						Description:  balancer.MaxLagDescription,
						Optional:     true,
						Computed:     true,
						ValidateFunc: validation.IntAtLeast(0),
					},
					"port": {
						Type:        schema.TypeInt,
						Description: balancer.PortDescription,
						Computed:    true,
					},
				}},
			},
		}},
	}
}

func pgBalancerDataSourceSchema() *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeList,
		Description: balancer.ConfigDescription,
		Computed:    true,
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"enabled": {
				Type:        schema.TypeBool,
				Description: balancer.EnabledDescription,
				Computed:    true,
			},
			"port_config": {
				Type:        schema.TypeList,
				Description: balancer.PortConfigDescription,
				Computed:    true,
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"port_type": {
						Type:        schema.TypeString,
						Description: balancer.PortTypeDescription,
						Computed:    true,
					},
					"balancing_policy": {
						Type:        schema.TypeString,
						Description: balancer.PolicyDescription,
						Computed:    true,
					},
					"max_lag": {
						Type:        schema.TypeInt,
						Description: balancer.MaxLagDescription,
						Computed:    true,
					},
					"port": {
						Type:        schema.TypeInt,
						Description: balancer.PortDescription,
						Computed:    true,
					},
				}},
			},
		}},
	}
}

func customizePGBalancerDiff(d *schema.ResourceDiff) error {
	ports, ok := mdbcommon.LookupRawConfigPath(d, pgBalancerPortsPath)
	if !ok {
		return nil
	}
	var portTypes []string
	for it := ports.ElementIterator(); it.Next(); {
		_, entry := it.Element()
		if !entry.IsKnown() || entry.IsNull() {
			continue
		}
		if t := entry.GetAttr("port_type"); t.IsKnown() && !t.IsNull() {
			portTypes = append(portTypes, t.AsString())
		}
	}
	return balancer.ValidatePortTypes(portTypes)
}

func expandPGBalancerConfig(d *schema.ResourceData) (*postgresql.BalancerConfig, error) {
	if _, ok := mdbcommon.LookupRawConfigPath(d, pgBalancerConfigPath+".0"); !ok {
		return nil, nil
	}
	// Use HCL for presence and the effective plan for values, including ignore_changes.
	target, err := pgBalancerConfigFromValue(d.GetRawPlan())
	if err != nil || target == nil {
		return nil, err
	}
	if _, ok := mdbcommon.LookupRawConfigPath(d, pgBalancerConfigPath+".0.enabled"); !ok {
		target.Enabled = nil
	}
	if _, ok := mdbcommon.LookupRawConfigPath(d, pgBalancerPortsPath); !ok {
		target.PortConfig = nil
	}
	// List indexes can carry over another port's computed lag. An ignored
	// lag also belongs to state and must not be sent with a policy change.
	for i, port := range target.PortConfig {
		lag, ok := mdbcommon.LookupRawConfigPath(d, fmt.Sprintf("%s.%d.max_lag", pgBalancerPortsPath, i))
		if !ok || !lag.RawEquals(cty.NumberIntVal(port.GetMaxLag().GetValue())) {
			port.MaxLag = nil
		}
	}
	if target.Enabled == nil && len(target.PortConfig) == 0 {
		return nil, nil
	}
	return target, nil
}

func pgBalancerConfigFromValue(value cty.Value) (*postgresql.BalancerConfig, error) {
	if value.IsNull() || !value.IsKnown() {
		return nil, nil
	}
	config, err := cty.GetAttrPath("config").Apply(value)
	if err != nil {
		return nil, err
	}
	if config.IsNull() || !config.IsKnown() || config.LengthInt() == 0 {
		return nil, nil
	}
	blocks, err := cty.IndexIntPath(0).GetAttr("balancer_config").Apply(config)
	if err != nil {
		return nil, err
	}
	if blocks.IsNull() || !blocks.IsKnown() || blocks.LengthInt() == 0 {
		return nil, nil
	}
	block := blocks.Index(cty.NumberIntVal(0))
	if block.IsNull() || !block.IsKnown() {
		return nil, nil
	}
	out := &postgresql.BalancerConfig{}
	if enabled := block.GetAttr("enabled"); enabled.IsKnown() && !enabled.IsNull() {
		out.Enabled = wrapperspb.Bool(enabled.True())
	}
	ports := block.GetAttr("port_config")
	if !ports.IsKnown() || ports.IsNull() {
		return out, nil
	}
	var portTypes []string
	for it := ports.ElementIterator(); it.Next(); {
		_, entry := it.Element()
		if entry.IsNull() || !entry.IsKnown() {
			return nil, fmt.Errorf("expected a balancer port configuration")
		}
		portType, policy := entry.GetAttr("port_type"), entry.GetAttr("balancing_policy")
		if !portType.IsKnown() || portType.IsNull() || !policy.IsKnown() || policy.IsNull() {
			return nil, fmt.Errorf("expected a port type and balancing policy for each port")
		}
		port, err := balancer.Port(portType.AsString(), policy.AsString())
		if err != nil {
			return nil, err
		}
		if lag := entry.GetAttr("max_lag"); lag.IsKnown() && !lag.IsNull() {
			seconds, _ := lag.AsBigFloat().Int64()
			port.MaxLag = wrapperspb.Int64(seconds)
		}
		portTypes = append(portTypes, portType.AsString())
		out.PortConfig = append(out.PortConfig, port)
	}
	if err := balancer.ValidatePortTypes(portTypes); err != nil {
		return nil, err
	}
	return out, nil
}

func changedPGBalancerConfig(d *schema.ResourceData, target *postgresql.BalancerConfig) (*postgresql.BalancerConfig, []string, error) {
	if target == nil {
		return nil, nil, nil
	}
	prior, err := pgBalancerConfigFromValue(d.GetRawState())
	if err != nil {
		return nil, nil, fmt.Errorf("error reading config.balancer_config from state: %w", err)
	}
	patch, paths := balancer.ChangedConfig(prior, target)
	return patch, paths, nil
}

func pgBalancerPortTypes(d *schema.ResourceData) []string {
	var selected []string
	for _, port := range d.Get(pgBalancerPortsPath).([]interface{}) {
		selected = append(selected, port.(map[string]interface{})["port_type"].(string))
	}
	return selected
}

func flattenPGBalancerConfig(config *postgresql.BalancerConfig, selected []string) []interface{} {
	if config == nil {
		return nil
	}
	out := map[string]interface{}{}
	if enabled := config.GetEnabled(); enabled != nil {
		out["enabled"] = enabled.GetValue()
	}
	ports := make([]interface{}, 0, len(config.GetPortConfig()))
	for _, port := range balancer.PortsForState(config, selected) {
		entry := map[string]interface{}{
			"port_type":        port.GetPortType().String(),
			"balancing_policy": balancer.Policy(port),
		}
		if port.GetPort() != nil {
			entry["port"] = port.GetPort().GetValue()
		}
		if port.GetMaxLag() != nil {
			entry["max_lag"] = port.GetMaxLag().GetValue()
		}
		ports = append(ports, entry)
	}
	out["port_config"] = ports
	return []interface{}{out}
}
