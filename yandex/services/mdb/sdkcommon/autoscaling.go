package sdkcommon

import (
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// doesn't show change disk_size on decreasing if enabled autoscaling disk limit
// Example for `autoscalingPath` = disk_size_autoscaling.0.disk_size_limit
func SuppressDiskSizeChangeOnAutoscaling(autoscalingPath string) schema.SchemaDiffSuppressFunc {
	return func(_, old, new string, d *schema.ResourceData) bool {
		autoscaling := d.Get(autoscalingPath).(int)

		newInt, err := strconv.Atoi(new)
		if err != nil {
			return false
		}

		oldInt, err := strconv.Atoi(old)
		if err != nil {
			return false
		}

		if oldInt > newInt && autoscaling > 0 {
			return true
		}

		return false
	}
}
