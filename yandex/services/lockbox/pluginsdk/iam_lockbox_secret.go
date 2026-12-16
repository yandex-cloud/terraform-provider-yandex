package pluginsdk

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/access"
	iamsdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/sdkcommon"

	lockboxsdk "github.com/yandex-cloud/go-sdk/v2/services/lockbox/v1"

	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"

	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

const yandexIAMLockboxDefaultTimeout = 1 * time.Minute
const yandexIAMLockboxUpdateAccessBindingsBatchSize = 1000

var IamLockboxSecretSchema = map[string]*schema.Schema{
	"secret_id": {
		Type:        schema.TypeString,
		Required:    true,
		ForceNew:    true,
		Description: "The [Yandex Lockbox Secret](https://yandex.cloud/docs/lockbox/) Secret ID to apply a binding to.",
	},
}

type LockboxSecretIamUpdater struct {
	secretId string
	Config   *providerconfig.Config
}

func newLockboxSecretIamUpdater(d *schema.ResourceData, config *providerconfig.Config) (iamsdkcommon.ResourceIamUpdater, error) {
	return &LockboxSecretIamUpdater{
		secretId: d.Get("secret_id").(string),
		Config:   config,
	}, nil
}

func LockboxSecretIDParseFunc(d *schema.ResourceData, _ *providerconfig.Config) error {
	err := d.Set("secret_id", d.Id())
	if err != nil {
		return err
	}
	return nil
}

func (u *LockboxSecretIamUpdater) GetResourceIamPolicy(ctx context.Context) (*iamsdkcommon.Policy, error) {
	bindings, err := GetLockboxSecretAccessBindings(ctx, u.Config, u.GetResourceID())
	if err != nil {
		return nil, err
	}
	return &iamsdkcommon.Policy{bindings}, nil
}

func (u *LockboxSecretIamUpdater) SetResourceIamPolicy(ctx context.Context, policy *iamsdkcommon.Policy) error {
	req := &access.SetAccessBindingsRequest{
		ResourceId:     u.secretId,
		AccessBindings: policy.Bindings,
	}

	ctx, cancel := context.WithTimeout(ctx, yandexIAMLockboxDefaultTimeout)
	defer cancel()

	client := lockboxsdk.NewSecretClient(u.Config.SDK)

	op, err := client.SetAccessBindings(ctx, req)
	if err != nil {
		return fmt.Errorf("error setting access bindings of %s: %w", u.DescribeResource(), err)
	}

	if _, err = op.Wait(ctx); err != nil {
		return fmt.Errorf("error setting access bindings of %s: %w", u.DescribeResource(), err)
	}

	return nil
}

func (u *LockboxSecretIamUpdater) UpdateResourceIamPolicy(ctx context.Context, policy *iamsdkcommon.PolicyDelta) error {
	bSize := yandexIAMLockboxUpdateAccessBindingsBatchSize
	deltas := policy.Deltas
	dLen := len(deltas)
	client := lockboxsdk.NewSecretClient(u.Config.SDK)

	for i := 0; i < sdkcommon.CountBatches(dLen, bSize); i++ {
		req := &access.UpdateAccessBindingsRequest{
			ResourceId:          u.secretId,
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

func (u *LockboxSecretIamUpdater) GetResourceID() string {
	return u.secretId
}

func (u *LockboxSecretIamUpdater) GetMutexKey() string {
	return fmt.Sprintf("iam-lockbox-secret-%s", u.secretId)
}

func (u *LockboxSecretIamUpdater) DescribeResource() string {
	return fmt.Sprintf("Lockbox secret '%s'", u.secretId)
}

func GetLockboxSecretAccessBindings(ctx context.Context, config *providerconfig.Config, secretId string) ([]*access.AccessBinding, error) {
	var bindings []*access.AccessBinding
	pageToken := ""
	client := lockboxsdk.NewSecretClient(config.SDK)

	for {
		resp, err := client.ListAccessBindings(ctx, &access.ListAccessBindingsRequest{
			ResourceId: secretId,
			PageSize:   sdkcommon.DefaultListSize,
			PageToken:  pageToken,
		})

		if err != nil {
			return nil, fmt.Errorf("error retrieving access bindings of Lockbox secret %s: %w", secretId, err)
		}

		bindings = append(bindings, resp.AccessBindings...)

		if resp.NextPageToken == "" {
			break
		}

		pageToken = resp.NextPageToken
	}
	return bindings, nil
}
