package balancer

import (
	"fmt"
	"slices"

	postgresql "github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
)

var PortTypes = []string{
	postgresql.PortType_MASTER.String(),
	postgresql.PortType_ALL_REPLICAS.String(),
	postgresql.PortType_CASCADE_REPLICAS.String(),
	postgresql.PortType_ALL_REPLICAS_LAG.String(),
}

const (
	RoundRobin          = "ROUND_ROBIN"
	Leastconn           = "LEASTCONN"
	LocalizedRoundRobin = "LOCALIZED_ROUND_ROBIN"
	enabledPath         = "config_spec.balancer_config.enabled"
	portsPath           = "config_spec.balancer_config.port_config"
)

const (
	ConfigDescription     = "PostgreSQL load balancer settings. Apply changes to the balancer separately from other cluster settings."
	EnabledDescription    = "Whether the load balancer is enabled."
	PortConfigDescription = "Subset of ports managed by Terraform. Removing a port from this list leaves its settings unchanged on the server. To disable the replication lag check, set `max_lag = 0` and apply the change before removing the port."
	PortTypeDescription   = "Type of connections routed to this port. Supported values are `MASTER`, `ALL_REPLICAS`, `CASCADE_REPLICAS` and `ALL_REPLICAS_LAG`. Each port type can be specified only once."
	PolicyDescription     = "Balancing policy. Supported values are `ROUND_ROBIN`, `LEASTCONN` and `LOCALIZED_ROUND_ROBIN`."
	MaxLagDescription     = "Maximum replication lag in seconds for replica ports. Zero disables the lag check."
	PortDescription       = "Port number assigned by the service."
)

var Policies = []string{RoundRobin, Leastconn, LocalizedRoundRobin}

func Port(portType, policy string) (*postgresql.PortConfig, error) {
	if !slices.Contains(PortTypes, portType) {
		return nil, fmt.Errorf("unsupported balancer port type %q", portType)
	}
	out := &postgresql.PortConfig{PortType: postgresql.PortType(postgresql.PortType_value[portType])}
	switch policy {
	case RoundRobin:
		out.BalancingPolicy = &postgresql.PortConfig_RoundRobinBalancingPolicy{
			RoundRobinBalancingPolicy: &postgresql.RoundRobinBalancingPolicy{},
		}
	case Leastconn:
		out.BalancingPolicy = &postgresql.PortConfig_LeastconnBalancingPolicy{
			LeastconnBalancingPolicy: &postgresql.LeastconnBalancingPolicy{},
		}
	case LocalizedRoundRobin:
		out.BalancingPolicy = localizedRoundRobinPolicy()
	default:
		return nil, fmt.Errorf("unsupported balancing policy %q", policy)
	}
	return out, nil
}

func localizedRoundRobinPolicy() *postgresql.PortConfig_LocalizedRoundRobinBalancingPolicy {
	return &postgresql.PortConfig_LocalizedRoundRobinBalancingPolicy{
		LocalizedRoundRobinBalancingPolicy: &postgresql.LocalizedRoundRobinBalancingPolicy{},
	}
}

func Policy(port *postgresql.PortConfig) string {
	switch port.GetBalancingPolicy().(type) {
	case *postgresql.PortConfig_RoundRobinBalancingPolicy:
		return RoundRobin
	case *postgresql.PortConfig_LeastconnBalancingPolicy:
		return Leastconn
	case *postgresql.PortConfig_LocalizedRoundRobinBalancingPolicy:
		return LocalizedRoundRobin
	default:
		return ""
	}
}

func ValidatePortTypes(types []string) error {
	seen := make(map[string]bool, len(types))
	for _, portType := range types {
		if seen[portType] {
			return fmt.Errorf("duplicate PostgreSQL balancer port type %q", portType)
		}
		seen[portType] = true
	}
	return nil
}

func portByType(config *postgresql.BalancerConfig, portType postgresql.PortType) *postgresql.PortConfig {
	for _, port := range config.GetPortConfig() {
		if port.GetPortType() == portType {
			return port
		}
	}
	return nil
}

// ChangedConfig keeps only planned changes. ReconcileUpdate fills in the
// required policy from Get when only max_lag changes.
func ChangedConfig(prior, target *postgresql.BalancerConfig) (*postgresql.BalancerConfig, []string) {
	if target == nil {
		return nil, nil
	}
	patch := &postgresql.BalancerConfig{}
	var paths []string
	if enabled := target.GetEnabled(); enabled != nil && enabled.GetValue() != prior.GetEnabled().GetValue() {
		patch.Enabled = enabled
		paths = append(paths, enabledPath)
	}

	for _, port := range target.GetPortConfig() {
		old := portByType(prior, port.GetPortType())
		change := &postgresql.PortConfig{PortType: port.GetPortType()}
		if port.GetBalancingPolicy() != nil && Policy(old) != Policy(port) {
			change.BalancingPolicy = port.GetBalancingPolicy()
		}
		if lag, prev := port.GetMaxLag(), old.GetMaxLag(); lag != nil && (prev == nil || prev.GetValue() != lag.GetValue()) {
			change.MaxLag = lag
		}
		if change.BalancingPolicy != nil || change.MaxLag != nil {
			patch.PortConfig = append(patch.PortConfig, change)
		}
	}
	if len(patch.PortConfig) > 0 {
		paths = append(paths, portsPath)
	}
	if len(paths) == 0 {
		return nil, nil
	}
	return patch, paths
}

// Before a balancer config is stored, Get returns no ports but Update
// compares policies against LOCALIZED_ROUND_ROBIN. Only apply this to Get.
func withDefaultPolicies(config *postgresql.BalancerConfig) *postgresql.BalancerConfig {
	if config.GetEnabled() == nil || config.GetEnabled().GetValue() || len(config.GetPortConfig()) != 0 {
		return config
	}
	out := &postgresql.BalancerConfig{Enabled: config.GetEnabled()}
	for _, portType := range PortTypes {
		out.PortConfig = append(out.PortConfig, &postgresql.PortConfig{
			PortType:        postgresql.PortType(postgresql.PortType_value[portType]),
			BalancingPolicy: localizedRoundRobinPolicy(),
		})
	}
	return out
}

// ReconcileUpdate skips changes already present on the server, including
// newly managed ports that were outside the subset in state.
func ReconcileUpdate(req *postgresql.UpdateClusterRequest, current *postgresql.BalancerConfig) error {
	return ReconcilePlannedUpdate(req, current, nil)
}

// Framework must return the known policy from the saved plan. A lag-only
// update cannot overwrite a concurrent policy change or adopt it in state.
func ReconcilePlannedUpdate(req *postgresql.UpdateClusterRequest, current, planned *postgresql.BalancerConfig) error {
	target := req.GetConfigSpec().GetBalancerConfig()
	if target == nil {
		return nil
	}
	current = withDefaultPolicies(current)
	if planned != nil {
		for _, port := range target.GetPortConfig() {
			if port.GetMaxLag() == nil || port.GetBalancingPolicy() != nil {
				continue
			}
			expected := Policy(portByType(planned, port.GetPortType()))
			if expected != "" && Policy(portByType(current, port.GetPortType())) != expected {
				return fmt.Errorf("balancing policy for PostgreSQL port %s no longer matches %s in the saved plan. Run terraform plan again before applying", port.GetPortType(), expected)
			}
		}
	}
	patch, paths := ChangedConfig(current, target)
	for _, port := range patch.GetPortConfig() {
		if port.GetBalancingPolicy() != nil {
			continue
		}
		port.BalancingPolicy = portByType(current, port.GetPortType()).GetBalancingPolicy()
		if port.GetBalancingPolicy() == nil {
			return fmt.Errorf("missing current balancing policy for PostgreSQL port type %s", port.GetPortType())
		}
	}
	req.ConfigSpec.BalancerConfig = patch
	req.UpdateMask.Paths = slices.DeleteFunc(req.UpdateMask.Paths, func(path string) bool {
		return path == enabledPath || path == portsPath
	})
	req.UpdateMask.Paths = append(req.UpdateMask.Paths, paths...)
	return nil
}

// PortsForState keeps the order and subset selected in Terraform.
func PortsForState(config *postgresql.BalancerConfig, selected []string) []*postgresql.PortConfig {
	if selected == nil {
		return config.GetPortConfig()
	}
	ports := withDefaultPolicies(config).GetPortConfig()
	byType := make(map[string]*postgresql.PortConfig, len(ports))
	for _, port := range ports {
		byType[port.GetPortType().String()] = port
	}
	out := make([]*postgresql.PortConfig, 0, len(selected))
	for _, portType := range selected {
		if port := byType[portType]; port != nil {
			out = append(out, port)
		}
	}
	return out
}
