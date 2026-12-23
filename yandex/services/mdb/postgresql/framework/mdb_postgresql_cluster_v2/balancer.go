package mdb_postgresql_cluster_v2

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	postgresql "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/postgresql/internal/balancer"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type balancerConfig struct {
	Enabled types.Bool `tfsdk:"enabled"`
	Ports   types.List `tfsdk:"port_config"`
}

type balancerPort struct {
	Type   types.String `tfsdk:"port_type"`
	Policy types.String `tfsdk:"balancing_policy"`
	Port   types.Int64  `tfsdk:"port"`
	MaxLag types.Int64  `tfsdk:"max_lag"`
}

var balancerPortType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"port_type":        types.StringType,
	"balancing_policy": types.StringType,
	"port":             types.Int64Type,
	"max_lag":          types.Int64Type,
}}

var balancerConfigType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"enabled":     types.BoolType,
	"port_config": types.ListType{ElemType: balancerPortType},
}}

func balancerSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: balancer.ConfigDescription,
		Optional:    true,
		Computed:    true,
		Attributes: map[string]schema.Attribute{
			"enabled": schema.BoolAttribute{Description: balancer.EnabledDescription, Optional: true, Computed: true},
			"port_config": schema.ListNestedAttribute{
				Description: balancer.PortConfigDescription,
				Optional:    true,
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"port_type": schema.StringAttribute{
						Description: balancer.PortTypeDescription,
						Required:    true,
						Validators:  []validator.String{stringvalidator.OneOf(balancer.PortTypes...)},
					},
					"balancing_policy": schema.StringAttribute{
						Description: balancer.PolicyDescription,
						Required:    true,
						Validators:  []validator.String{stringvalidator.OneOf(balancer.Policies...)},
					},
					"max_lag": schema.Int64Attribute{
						Description: balancer.MaxLagDescription,
						Optional:    true,
						Computed:    true,
						Validators:  []validator.Int64{int64validator.AtLeast(0)},
					},
					"port": schema.Int64Attribute{Description: balancer.PortDescription, Computed: true},
				}},
			},
		},
	}
}

func balancerModel(ctx context.Context, value types.Object, diags *diag.Diagnostics) (balancerConfig, []balancerPort) {
	var config balancerConfig
	var ports []balancerPort
	if value.IsNull() || value.IsUnknown() {
		return config, nil
	}
	diags.Append(value.As(ctx, &config, basetypes.ObjectAsOptions{})...)
	if !config.Ports.IsNull() && !config.Ports.IsUnknown() {
		for _, element := range config.Ports.Elements() {
			if element.IsNull() || element.IsUnknown() {
				continue
			}
			var port balancerPort
			diags.Append(element.(types.Object).As(ctx, &port, basetypes.ObjectAsOptions{})...)
			ports = append(ports, port)
		}
	}
	return config, ports
}

func validateBalancerPorts(ports []balancerPort) error {
	portTypes := make([]string, 0, len(ports))
	for _, port := range ports {
		if !port.Type.IsNull() && !port.Type.IsUnknown() {
			portTypes = append(portTypes, port.Type.ValueString())
		}
	}
	return balancer.ValidatePortTypes(portTypes)
}

func expandBalancerConfig(ctx context.Context, value types.Object, diags *diag.Diagnostics) *postgresql.BalancerConfig {
	config, ports := balancerModel(ctx, value, diags)
	out := &postgresql.BalancerConfig{}
	if !config.Enabled.IsNull() && !config.Enabled.IsUnknown() {
		out.Enabled = wrapperspb.Bool(config.Enabled.ValueBool())
	}
	if err := validateBalancerPorts(ports); err != nil {
		diags.AddError("Invalid PostgreSQL balancer settings", err.Error())
		return nil
	}
	for _, entry := range ports {
		port, err := balancer.Port(entry.Type.ValueString(), entry.Policy.ValueString())
		if err != nil {
			diags.AddError("Invalid PostgreSQL balancer settings", err.Error())
			continue
		}
		if !entry.MaxLag.IsNull() && !entry.MaxLag.IsUnknown() {
			port.MaxLag = wrapperspb.Int64(entry.MaxLag.ValueInt64())
		}
		out.PortConfig = append(out.PortConfig, port)
	}
	if out.Enabled == nil && len(out.PortConfig) == 0 {
		return nil
	}
	return out
}

func flattenBalancerConfig(ctx context.Context, state types.Object, config *postgresql.BalancerConfig, diags *diag.Diagnostics) types.Object {
	if config == nil {
		return types.ObjectNull(balancerConfigType.AttrTypes)
	}
	prior, priorPorts := balancerModel(ctx, state, diags)
	var selected []string
	if !prior.Ports.IsNull() && !prior.Ports.IsUnknown() {
		selected = make([]string, 0, len(priorPorts))
		for _, port := range priorPorts {
			selected = append(selected, port.Type.ValueString())
		}
	}
	ports := make([]balancerPort, 0, len(config.GetPortConfig()))
	for _, entry := range balancer.PortsForState(config, selected) {
		port := balancerPort{
			Type:   types.StringValue(entry.GetPortType().String()),
			Policy: types.StringValue(balancer.Policy(entry)),
		}
		if entry.GetPort() != nil {
			port.Port = types.Int64Value(entry.GetPort().GetValue())
		}
		if entry.GetMaxLag() != nil {
			port.MaxLag = types.Int64Value(entry.GetMaxLag().GetValue())
		}
		ports = append(ports, port)
	}
	out := balancerConfig{Ports: types.ListNull(balancerPortType)}
	if selected != nil || len(ports) > 0 {
		portList, d := types.ListValueFrom(ctx, balancerPortType, ports)
		diags.Append(d...)
		out.Ports = portList
	}
	if config.GetEnabled() != nil {
		out.Enabled = types.BoolValue(config.GetEnabled().GetValue())
	}
	value, d := types.ObjectValueFrom(ctx, balancerConfigType.AttrTypes, out)
	diags.Append(d...)
	return value
}
