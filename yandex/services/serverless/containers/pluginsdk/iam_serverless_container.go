package pluginsdk

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/access"
	iamsdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/sdkcommon"

	containerssdk "github.com/yandex-cloud/go-sdk/v2/services/serverless/containers/v1"

	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"

	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

const yandexIAMServerlessContainerDefaultTimeout = 1 * time.Minute
const yandexIAMServerlessContainerUpdateAccessBindingsBatchSize = 1000

var IamServerlessContainerSchema = map[string]*schema.Schema{
	"container_id": {
		Type:        schema.TypeString,
		Required:    true,
		ForceNew:    true,
		Description: "The [Yandex Serverless Container](https://yandex.cloud/docs/serverless-containers/) ID to apply a binding to.",
	},
}

type ServerlessContainerIamUpdater struct {
	containerID string
	Config      *providerconfig.Config
}

func newServerlessContainerIamUpdater(d *schema.ResourceData, config *providerconfig.Config) (iamsdkcommon.ResourceIamUpdater, error) {
	return &ServerlessContainerIamUpdater{
		containerID: d.Get("container_id").(string),
		Config:      config,
	}, nil
}

func serverlessContainerIDParseFunc(d *schema.ResourceData, _ *providerconfig.Config) error {
	d.Set("container_id", d.Id())
	return nil
}

func (u *ServerlessContainerIamUpdater) GetResourceIamPolicy(ctx context.Context) (*iamsdkcommon.Policy, error) {
	bindings, err := GetServerlessContainerAccessBindings(ctx, u.Config, u.GetResourceID())
	if err != nil {
		return nil, err
	}
	return &iamsdkcommon.Policy{bindings}, nil
}

func (u *ServerlessContainerIamUpdater) SetResourceIamPolicy(ctx context.Context, policy *iamsdkcommon.Policy) error {
	req := &access.SetAccessBindingsRequest{
		ResourceId:     u.containerID,
		AccessBindings: policy.Bindings,
	}

	ctx, cancel := context.WithTimeout(ctx, yandexIAMServerlessContainerDefaultTimeout)
	defer cancel()

	client := containerssdk.NewContainerClient(u.Config.SDK)

	op, err := client.SetAccessBindings(ctx, req)
	if err != nil {
		return fmt.Errorf("Error setting access bindings of %s: %w", u.DescribeResource(), err)
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error setting access bindings of %s: %w", u.DescribeResource(), err)
	}

	return nil
}

func (u *ServerlessContainerIamUpdater) UpdateResourceIamPolicy(ctx context.Context, policy *iamsdkcommon.PolicyDelta) error {
	bSize := yandexIAMServerlessContainerUpdateAccessBindingsBatchSize
	deltas := policy.Deltas
	dLen := len(deltas)

	for i := 0; i < sdkcommon.CountBatches(dLen, bSize); i++ {
		req := &access.UpdateAccessBindingsRequest{
			ResourceId:          u.containerID,
			AccessBindingDeltas: deltas[i*bSize : sdkcommon.Min((i+1)*bSize, dLen)],
		}

		client := containerssdk.NewContainerClient(u.Config.SDK)

		op, err := client.UpdateAccessBindings(ctx, req)
		if err != nil {
			if reqID, ok := sdkcommon.IsRequestIDPresent(err); ok {
				log.Printf("[DEBUG] request ID is %s\n", reqID)
			}
			return fmt.Errorf("Error updating access bindings of %s: %w", u.DescribeResource(), err)
		}

		_, err = op.Wait(ctx)
		if err != nil {
			return fmt.Errorf("Error updating access bindings of %s: %w", u.DescribeResource(), err)
		}
	}

	return nil
}

func (u *ServerlessContainerIamUpdater) GetResourceID() string {
	return u.containerID
}

func (u *ServerlessContainerIamUpdater) GetMutexKey() string {
	return fmt.Sprintf("iam-container-%s", u.containerID)
}

func (u *ServerlessContainerIamUpdater) DescribeResource() string {
	return fmt.Sprintf("container '%s'", u.containerID)
}

func GetServerlessContainerAccessBindings(ctx context.Context, config *providerconfig.Config, containerID string) ([]*access.AccessBinding, error) {
	bindings := []*access.AccessBinding{}
	pageToken := ""
	client := containerssdk.NewContainerClient(config.SDK)

	for {
		resp, err := client.ListAccessBindings(ctx, &access.ListAccessBindingsRequest{
			ResourceId: containerID,
			PageSize:   sdkcommon.DefaultListSize,
			PageToken:  pageToken,
		})

		if err != nil {
			return nil, fmt.Errorf("Error retrieving access bindings of container %s: %w", containerID, err)
		}

		bindings = append(bindings, resp.AccessBindings...)

		if resp.NextPageToken == "" {
			break
		}

		pageToken = resp.NextPageToken
	}
	return bindings, nil
}
