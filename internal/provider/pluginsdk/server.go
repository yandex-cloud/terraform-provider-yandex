package pluginsdk

import (
	"fmt"
	"maps"
	"slices"

	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

var resourceAdapters = make(map[string]func(tfprotov5.ProviderServer, *schema.Resource) tfprotov5.ProviderServer)

// RegisterResourceAdapter registers a protocol adapter during package
// initialization. The adapter must pass through requests for other resources.
func RegisterResourceAdapter(resourceType string, adapter func(tfprotov5.ProviderServer, *schema.Resource) tfprotov5.ProviderServer) {
	if _, exists := resourceAdapters[resourceType]; exists {
		panic(fmt.Sprintf("protocol adapter already registered for %q", resourceType))
	}
	resourceAdapters[resourceType] = adapter
}

// NewServer installs adapters for the resources present in the SDK provider.
func NewServer(provider *schema.Provider) tfprotov5.ProviderServer {
	server := provider.GRPCProvider()
	for _, resourceType := range slices.Sorted(maps.Keys(resourceAdapters)) {
		if resource := provider.ResourcesMap[resourceType]; resource != nil {
			server = resourceAdapters[resourceType](server, resource)
		}
	}
	return server
}
