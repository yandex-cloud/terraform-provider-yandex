package pluginsdk

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/serverless/functions/v1"
	functionssdk "github.com/yandex-cloud/go-sdk/v2/services/serverless/functions/v1"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

func ResourceYandexFunctionScalingPolicy() *schema.Resource {
	return &schema.Resource{
		Description: "Allows management of [Yandex Cloud Function Scaling Policies](https://yandex.cloud/docs/functions/).",

		Create: resourceYandexFunctionScalingPolicyCreate,
		Read:   resourceYandexFunctionScalingPolicyRead,
		Update: resourceYandexFunctionScalingPolicyUpdate,
		Delete: resourceYandexFunctionScalingPolicyDelete,
		Importer: &schema.ResourceImporter{
			State: resourceYandexFunctionScalingPolicyImporterFunc,
		},

		SchemaVersion: 0,

		Schema: map[string]*schema.Schema{
			"function_id": {
				Type:        schema.TypeString,
				Description: "Yandex Cloud Function id used to define function.",
				Required:    true,
				ForceNew:    true,
			},

			"policy": {
				Type:        schema.TypeSet,
				Description: "List definition for Yandex Cloud Function scaling policies.",
				Optional:    true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"tag": {
							Type:        schema.TypeString,
							Description: "Yandex Cloud Function version tag for Yandex Cloud Function scaling policy.",
							Required:    true,
						},
						"zone_requests_limit": {
							Type:        schema.TypeInt,
							Description: "Max number of requests in one zone for Yandex Cloud Function with tag.",
							Optional:    true,
							Default:     0,
						},
						"zone_instances_limit": {
							Type:        schema.TypeInt,
							Description: "Max number of instances in one zone for Yandex Cloud Function with tag.",
							Optional:    true,
							Default:     0,
						},
					},
				},
			},
		},
	}
}

func resourceYandexFunctionScalingPolicyCreate(d *schema.ResourceData, meta interface{}) error {
	err := compareAndUpdateFunctionScalingPolicies(nil, d.Get("policy").(*schema.Set), d, meta)
	if err != nil {
		return err
	}

	functionID := d.Get("function_id").(string)
	d.SetId(functionID)

	return resourceYandexFunctionScalingPolicyRead(d, meta)
}

func resourceYandexFunctionScalingPolicyRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)
	ctx := config.Context()
	functionID := d.Get("function_id").(string)

	policies, err := FetchFunctionScalingPolicies(ctx, config, functionID)
	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("Yandex Cloud Function %s Scaling Policy", functionID))
	}

	return flattenYandexFunctionScalingPolicy(d, policies)
}

func resourceYandexFunctionScalingPolicyUpdate(d *schema.ResourceData, meta interface{}) error {
	if d.HasChange("policy") {
		o, n := d.GetChange("policy")
		err := compareAndUpdateFunctionScalingPolicies(o.(*schema.Set), n.(*schema.Set), d, meta)
		if err != nil {
			return err
		}
	}

	return resourceYandexFunctionScalingPolicyRead(d, meta)
}

func resourceYandexFunctionScalingPolicyDelete(d *schema.ResourceData, meta interface{}) error {
	return compareAndUpdateFunctionScalingPolicies(d.Get("policy").(*schema.Set), nil, d, meta)
}

func resourceYandexFunctionScalingPolicyImporterFunc(d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
	d.Set("function_id", d.Id())

	return []*schema.ResourceData{d}, nil
}

func FetchFunctionScalingPolicies(ctx context.Context, config *providerconfig.Config, functionID string) ([]*functions.ScalingPolicy, error) {
	var policies []*functions.ScalingPolicy
	var nextPageToken = ""
	client := functionssdk.NewFunctionClient(config.SDK)

	for {
		req := &functions.ListScalingPoliciesRequest{
			FunctionId: functionID,
			PageToken:  nextPageToken,
		}

		resp, err := client.ListScalingPolicies(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("Cannot fetch Yandex Cloud Function Scaling Policies: %s", err)
		}

		policies = append(policies, resp.ScalingPolicies...)

		nextPageToken = resp.NextPageToken
		if nextPageToken == "" {
			break
		}
	}

	return policies, nil
}

func expandFunctionScalingPolicies(set *schema.Set) (*map[string]*functions.ScalingPolicy, error) {
	policies := make(map[string]*functions.ScalingPolicy)

	if set != nil {
		for _, element := range set.List() {
			policy := element.(map[string]interface{})
			tag := policy["tag"].(string)
			_, ok := policies[tag]
			if ok {
				return nil, fmt.Errorf("Duplicated Yandex Cloud Function Scaling Policy with tag %s", tag)
			}
			policies[tag] = &functions.ScalingPolicy{
				ZoneRequestsLimit:  int64(policy["zone_requests_limit"].(int)),
				ZoneInstancesLimit: int64(policy["zone_instances_limit"].(int)),
			}
		}
	}

	return &policies, nil
}

func flattenYandexFunctionScalingPolicy(d *schema.ResourceData, scalingPolicies []*functions.ScalingPolicy) error {
	var policies []map[string]interface{}
	for _, policy := range scalingPolicies {
		m := make(map[string]interface{})
		m["tag"] = policy.Tag
		m["zone_requests_limit"] = policy.ZoneRequestsLimit
		m["zone_instances_limit"] = policy.ZoneInstancesLimit
		policies = append(policies, m)
	}
	return d.Set("policy", policies)
}

func compareAndUpdateFunctionScalingPolicies(oldPoliciesSet *schema.Set, newPoliciesSet *schema.Set, d *schema.ResourceData, meta interface{}) error {
	newPolicies, err := expandFunctionScalingPolicies(newPoliciesSet)
	if err != nil {
		return err
	}
	oldPolicies, err := expandFunctionScalingPolicies(oldPoliciesSet)
	if err != nil {
		return err
	}

	config := meta.(*providerconfig.Config)
	ctx, cancel := config.ContextWithTimeout(d.Timeout(schema.TimeoutCreate))
	defer cancel()

	functionID := d.Get("function_id").(string)
	client := functionssdk.NewFunctionClient(config.SDK)

	for tag, newPolicy := range *newPolicies {
		oldPolicy := (*oldPolicies)[tag]
		if oldPolicy != newPolicy {
			req := &functions.SetScalingPolicyRequest{
				FunctionId:         functionID,
				Tag:                tag,
				ZoneInstancesLimit: newPolicy.ZoneInstancesLimit,
				ZoneRequestsLimit:  newPolicy.ZoneRequestsLimit,
			}

			op, err := client.SetScalingPolicy(ctx, req)
			if err == nil {
				_, err = op.Wait(ctx)
			}
			if err != nil {
				return fmt.Errorf("Error while requesting API to set Yandex Cloud Function Scaling Policy: %s", err)
			}
		}
	}

	for tag := range *oldPolicies {
		_, ok := (*newPolicies)[tag]
		if !ok {
			req := &functions.RemoveScalingPolicyRequest{
				FunctionId: functionID,
				Tag:        tag,
			}

			op, err := client.RemoveScalingPolicy(ctx, req)
			if err == nil {
				_, err = op.Wait(ctx)
			}
			if err != nil {
				return fmt.Errorf("Error while requesting API to remove Yandex Cloud Function Scaling Policy: %s", err)
			}
		}
	}

	return nil
}
