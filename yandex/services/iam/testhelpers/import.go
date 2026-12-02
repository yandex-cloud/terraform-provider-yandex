package testhelpers

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func ImportIamBindingIdFunc(resourceName, role string) func(*terraform.State) (string, error) {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("can't find %s in state", resourceName)
		}
		tflog.Error(context.Background(), rs.Primary.ID)
		return fmt.Sprintf("%s,%s", rs.Primary.ID, role), nil
	}
}
