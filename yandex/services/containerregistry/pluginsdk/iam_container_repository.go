package pluginsdk

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/access"
	iamsdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/sdkcommon"

	containerregistrysdk "github.com/yandex-cloud/go-sdk/v2/services/containerregistry/v1"

	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"

	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

const yandexIAMContainerRepositoryDefaultTimeout = 1 * time.Minute
const yandexIAMContainerRepositoryUpdateAccessBindingsBatchSize = 1000

var IamContainerRepositorySchema = map[string]*schema.Schema{
	"repository_id": {
		Type:        schema.TypeString,
		Required:    true,
		ForceNew:    true,
		Description: "The [Yandex Container Repository](https://yandex.cloud/docs/container-registry/concepts/repository) ID to apply a binding to.",
	},
}

type ContainerRepositoryIamUpdater struct {
	repositoryID string
	Config       *providerconfig.Config
}

func newContainerRepositoryIamUpdater(d *schema.ResourceData, config *providerconfig.Config) (iamsdkcommon.ResourceIamUpdater, error) {
	return &ContainerRepositoryIamUpdater{
		repositoryID: d.Get("repository_id").(string),
		Config:       config,
	}, nil
}

func containerRepositoryIDParseFunc(d *schema.ResourceData, _ *providerconfig.Config) error {
	d.Set("repository_id", d.Id())
	return nil
}

func (u *ContainerRepositoryIamUpdater) GetResourceIamPolicy(ctx context.Context) (*iamsdkcommon.Policy, error) {
	bindings, err := GetContainerRepositoryAccessBindings(ctx, u.Config, u.GetResourceID())
	if err != nil {
		return nil, err
	}
	return &iamsdkcommon.Policy{bindings}, nil
}

func (u *ContainerRepositoryIamUpdater) SetResourceIamPolicy(ctx context.Context, policy *iamsdkcommon.Policy) error {
	req := &access.SetAccessBindingsRequest{
		ResourceId:     u.repositoryID,
		AccessBindings: policy.Bindings,
	}

	ctx, cancel := context.WithTimeout(ctx, yandexIAMContainerRepositoryDefaultTimeout)
	defer cancel()

	client := containerregistrysdk.NewRepositoryClient(u.Config.SDK)

	op, err := client.SetAccessBindings(ctx, req)
	if err != nil {
		return fmt.Errorf("Error setting access bindings of %s: %w", u.DescribeResource(), err)
	}

	if _, err = op.Wait(ctx); err != nil {
		return fmt.Errorf("Error setting access bindings of %s: %w", u.DescribeResource(), err)
	}

	return nil
}

func (u *ContainerRepositoryIamUpdater) UpdateResourceIamPolicy(ctx context.Context, policy *iamsdkcommon.PolicyDelta) error {
	bSize := yandexIAMContainerRepositoryUpdateAccessBindingsBatchSize
	deltas := policy.Deltas
	dLen := len(deltas)
	client := containerregistrysdk.NewRepositoryClient(u.Config.SDK)

	for i := 0; i < sdkcommon.CountBatches(dLen, bSize); i++ {
		req := &access.UpdateAccessBindingsRequest{
			ResourceId:          u.repositoryID,
			AccessBindingDeltas: deltas[i*bSize : sdkcommon.Min((i+1)*bSize, dLen)],
		}

		op, err := client.UpdateAccessBindings(ctx, req)
		if err != nil {
			if reqID, ok := sdkcommon.IsRequestIDPresent(err); ok {
				log.Printf("[DEBUG] request ID is %s\n", reqID)
			}
			return fmt.Errorf("Error updating access bindings of %s: %w", u.DescribeResource(), err)
		}

		if _, err = op.Wait(ctx); err != nil {
			return fmt.Errorf("Error updating access bindings of %s: %w", u.DescribeResource(), err)
		}
	}

	return nil
}

func (u *ContainerRepositoryIamUpdater) GetResourceID() string {
	return u.repositoryID
}

func (u *ContainerRepositoryIamUpdater) GetMutexKey() string {
	return fmt.Sprintf("iam-container-repository-%s", u.repositoryID)
}

func (u *ContainerRepositoryIamUpdater) DescribeResource() string {
	return fmt.Sprintf("Container Repository '%s'", u.repositoryID)
}

func GetContainerRepositoryAccessBindings(ctx context.Context, config *providerconfig.Config, repositoryID string) ([]*access.AccessBinding, error) {
	bindings := []*access.AccessBinding{}
	pageToken := ""
	client := containerregistrysdk.NewRepositoryClient(config.SDK)

	for {
		resp, err := client.ListAccessBindings(ctx, &access.ListAccessBindingsRequest{
			ResourceId: repositoryID,
			PageSize:   sdkcommon.DefaultListSize,
			PageToken:  pageToken,
		})

		if err != nil {
			return nil, fmt.Errorf("Error retrieving access bindings of Container Repository %s: %w", repositoryID, err)
		}

		bindings = append(bindings, resp.AccessBindings...)

		if resp.NextPageToken == "" {
			break
		}

		pageToken = resp.NextPageToken
	}
	return bindings, nil
}
