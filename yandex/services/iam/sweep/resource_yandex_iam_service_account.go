package sweep

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/hashicorp/go-multierror"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/access"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/iam/v1"
	iamsdk "github.com/yandex-cloud/go-sdk/v2/services/iam/v1"
	resourcemanagersdk "github.com/yandex-cloud/go-sdk/v2/services/resourcemanager/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	sweep "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sweep"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
	svc_iam "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/pluginsdk"
	svc_resource_manager "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/resourcemanager/pluginsdk"
	"google.golang.org/grpc/codes"
)

// NOTE(dxan): function may return non-empty string and non-nil error. Example:
// Resource is successfully created, but wait fails: the function returns id and wait error
func CreateIAMServiceAccountForSweeper(conf *providerconfig.Config) (string, error) {
	ctx, cancel := conf.ContextWithTimeout(svc_iam.YandexIAMServiceAccountDefaultTimeout)
	defer cancel()
	client := iamsdk.NewServiceAccountClient(conf.SDK)

	op, err := client.Create(ctx, &iam.CreateServiceAccountRequest{
		FolderId:    conf.FolderID,
		Name:        acctest.RandomWithPrefix("sweeper"),
		Description: "created by sweeper",
	})
	if err != nil {
		return "", fmt.Errorf("failed to create service account: %v", err)
	}

	md := op.Metadata()
	id := md.ServiceAccountId

	_, err = op.Wait(ctx)
	if err != nil {
		return id, fmt.Errorf("error while waiting for create service account operation: %v", err)
	}

	err = assignEditorRoleToSweeperServiceAccount(conf, id)
	if err != nil {
		return id, err
	}

	return md.ServiceAccountId, nil
}

func assignEditorRoleToSweeperServiceAccount(conf *providerconfig.Config, saID string) error {
	ctx, cancel := conf.ContextWithTimeout(svc_resource_manager.YandexResourceManagerFolderDefaultTimeout)
	defer cancel()
	const role_EDITOR = "editor"
	client := resourcemanagersdk.NewFolderClient(conf.SDK)

	op, err := client.UpdateAccessBindings(ctx, &access.UpdateAccessBindingsRequest{
		ResourceId: conf.FolderID,
		AccessBindingDeltas: []*access.AccessBindingDelta{
			{
				Action: access.AccessBindingAction_ADD,
				AccessBinding: &access.AccessBinding{
					RoleId: role_EDITOR,
					Subject: &access.Subject{
						Id:   saID,
						Type: "serviceAccount",
					},
				},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("failed to assign '%s' role to the service account %q: %v", role_EDITOR, saID, err)
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("error while waiting for grant access bindings operation '%q': %v", op.ID(), err)
	}

	sweep.DebugLog("Service account '%s' was granted role '%s' to folder ID '%s'", saID, role_EDITOR, conf.FolderID)

	return nil
}

func SweepIAMServiceAccount(conf *providerconfig.Config, id string) bool {
	if err := sweepIAMServiceAccount(conf, id, false); err != nil {
		log.Printf("[ERROR] %v", err)
		return false
	}
	return true
}

func sweepIAMServiceAccount(conf *providerconfig.Config, id string, allowPending bool) error {
	client := iamsdk.NewServiceAccountClient(conf.SDK)
	if conf.MaxRetries <= 0 {
		return fmt.Errorf("no deletion attempts configured for IAM service account %q", id)
	}
	var lastErr error
	for attempt := range conf.MaxRetries {
		if attempt > 0 {
			sweep.DebugLog("Retrying IAM service account deletion after: %v", lastErr)
			select {
			case <-conf.Context().Done():
				return fmt.Errorf("retrying deletion of IAM service account %q: %w: %w", id, conf.Context().Err(), lastErr)
			case <-time.After(sweep.SweepRetryTimeout):
			}
		}

		ctx, cancel := conf.ContextWithTimeout(time.Minute)
		op, err := client.Delete(ctx, &iam.DeleteServiceAccountRequest{ServiceAccountId: id})
		cancel()
		if sdkcommon.IsStatusWithCode(err, codes.NotFound) {
			return nil
		}
		if err != nil {
			lastErr = fmt.Errorf("deleting IAM service account %q: %w", id, err)
			continue
		}

		err = waitIAMServiceAccountDeletion(conf, id, op, allowPending)
		if err == nil {
			return nil
		}
		lastErr = fmt.Errorf("waiting for deletion of IAM service account %q (operation %q): %w", id, op.ID(), err)
		if !op.Done() || !sdkcommon.IsStatusWithCode(err, codes.Unavailable) {
			return lastErr
		}
	}
	return lastErr
}

func waitIAMServiceAccountDeletion(conf *providerconfig.Config, id string, op *iamsdk.ServiceAccountDeleteOperation, allowPending bool) error {
	ctx, cancel := conf.ContextWithTimeout(time.Minute)
	defer cancel()
	for {
		_, err := op.Wait(ctx)
		if op.Done() || err == nil {
			return err
		}
		if sdkcommon.IsStatusWithCode(err, codes.Unavailable) {
			deadline, _ := ctx.Deadline()
			var nextPoll <-chan time.Time
			if time.Until(deadline) > time.Second {
				nextPoll = time.After(time.Second)
			}
			select {
			case <-nextPoll:
				if ctx.Err() == nil {
					continue
				}
			case <-ctx.Done():
			}
			return fmt.Errorf("%w: %w", ctx.Err(), err)
		}
		if !allowPending || ctx.Err() != context.DeadlineExceeded || conf.Context().Err() != nil {
			return err
		}
		if !errors.Is(err, context.DeadlineExceeded) && !sdkcommon.IsStatusWithCode(err, codes.DeadlineExceeded) {
			return err
		}
		break
	}

	checkCtx, stop := conf.ContextWithTimeout(time.Minute)
	defer stop()
	if err := op.PollOnce(checkCtx); err != nil {
		return fmt.Errorf("checking pending deletion: %w", err)
	}
	if op.Done() {
		return op.Error()
	}
	log.Printf("[WARN] IAM service account %q is still DELETING (operation %q)", id, op.ID())
	return nil
}

func registerResourceYandexIamServiceAccount(add func(string, *resource.Sweeper)) {
	add("yandex_iam_service_account", &resource.Sweeper{
		Name: "yandex_iam_service_account",
		F:    sweepAllIAMServiceAccounts,
		Dependencies: []string{
			"yandex_dataproc_cluster",
			"yandex_kubernetes_cluster",
			"yandex_compute_instance_group",
			"yandex_audit_trails_trail",
			"yandex_mdb_opensearch_cluster",
		},
	})
}

func sweepAllIAMServiceAccounts(_ string) error {
	conf, err := sweep.ConfigForSweepers()
	if err != nil {
		return fmt.Errorf("error getting client: %s", err)
	}

	req := &iam.ListServiceAccountsRequest{FolderId: conf.FolderID}
	client := iamsdk.NewServiceAccountClient(conf.SDK)

	it := client.Iterator(conf.Context(), req)
	result := &multierror.Error{}
	for it.Next() {
		id := it.Value().GetId()
		if it.Value().GetStatus() == iam.ServiceAccount_DELETING {
			log.Printf("[WARN] IAM service account %q is already DELETING, skipping deletion", id)
			continue
		}
		if err := sweepIAMServiceAccount(conf, id, true); err != nil {
			result = multierror.Append(result, err)
		}
	}

	if err := it.Error(); err != nil {
		result = multierror.Append(result, fmt.Errorf("listing IAM service accounts: %w", err))
	}
	return result.ErrorOrNil()
}
