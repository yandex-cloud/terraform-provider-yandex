package sdkcommon

import (
	"fmt"
	"strings"
)

func ConstructResourceId(clusterID string, resourceName string) string {
	return fmt.Sprintf("%s:%s", clusterID, resourceName)
}

func DeconstructResourceId(resourceID string) (string, string, error) {
	parts := strings.SplitN(resourceID, ":", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid resource id format: %q", resourceID)
	}

	clusterID := parts[0]
	resourceName := parts[1]
	return clusterID, resourceName, nil
}
