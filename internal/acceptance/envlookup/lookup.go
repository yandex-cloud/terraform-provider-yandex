// Package envlookup loads shared acceptance environment names and identities through the SDK.
package envlookup

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/yandex-cloud/go-genproto/yandex/cloud/iam/v1"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/resourcemanager/v1"
	ycsdk "github.com/yandex-cloud/go-sdk/v2"
	"github.com/yandex-cloud/go-sdk/v2/pkg/options"
	iamsdk "github.com/yandex-cloud/go-sdk/v2/services/iam/v1"
	resourcemanagersdk "github.com/yandex-cloud/go-sdk/v2/services/resourcemanager/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/internal/provider/framework/config"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/status"
)

// NewEnvironmentSDK builds a client for the ordinary acceptance environment.
func (transport Transport) NewEnvironmentSDK(ctx context.Context) (*ycsdk.SDK, error) {
	state := config.State{
		Token:                          types.StringValue(os.Getenv("YC_TOKEN")),
		ServiceAccountKeyFileOrContent: types.StringValue(os.Getenv("YC_SERVICE_ACCOUNT_KEY_FILE")),
	}
	credentials, err := config.Credentials(ctx, state)
	if err != nil {
		return nil, err
	}
	resolver, err := transport.endpoints(ctx)
	if err != nil {
		return nil, err
	}
	opts := append(transport.options(), options.WithCredentials(credentials), options.WithEndpointsResolver(resolver))
	return ycsdk.Build(ctx, opts...)
}

func CloudNameByID(sdk *ycsdk.SDK, cloudID string) string {
	cloud, err := resourcemanagersdk.NewCloudClient(sdk).Get(context.Background(), &resourcemanager.GetCloudRequest{
		CloudId: cloudID,
	})
	if err != nil {
		log.Printf("could not get cloud name for %s: %s", cloudID, err)
		if reqID, ok := requestID(err); ok {
			log.Printf("[DEBUG] request ID is %s\n", reqID)
		}
		return "no cloud name detected"
	}
	return cloud.Name
}

type folderKey struct {
	transport     Transport
	cloud, folder string
}

var folders resultCache[folderKey, *resourcemanager.Folder]

// FolderByID shares successful folder lookups between the example getters and
// the preflight check. The caller owns a supplied SDK; a nil client is opened
// only on a cache miss.
func (transport Transport) FolderByID(ctx context.Context, client *ycsdk.SDK, cloudID, folderID string) (*resourcemanager.Folder, error) {
	key := folderKey{transport.normalized(), cloudID, folderID}
	lookup := func() (*resourcemanager.Folder, error) {
		if client == nil {
			var err error
			client, err = transport.NewEnvironmentSDK(ctx)
			if err != nil {
				return nil, err
			}
			defer client.Shutdown(ctx)
		}
		folder, err := resourcemanagersdk.NewFolderClient(client).Get(ctx, &resourcemanager.GetFolderRequest{
			FolderId: folderID,
		})
		if err != nil {
			log.Printf("could not get folder name for %s: %s", folderID, err)
			if reqID, ok := requestID(err); ok {
				log.Printf("[DEBUG] request ID is %s\n", reqID)
			}
			// Historically, an unavailable lookup did not reject the test.
			return nil, nil
		}
		if cloudID != "" && cloudID != folder.GetCloudId() {
			return nil, fmt.Errorf("invalid cloud id: %s != %s", cloudID, folder.GetCloudId())
		}
		return folder, nil
	}
	if config.AcceptanceSDK != nil {
		return lookup()
	}
	return folders.get(key, lookup)
}

func UserIDByLogin(sdk *ycsdk.SDK, loginName string) (userID string) {
	account, err := iamsdk.NewYandexPassportUserAccountClient(sdk).GetByLogin(context.Background(), &iam.GetUserAccountByLoginRequest{
		Login: loginName,
	})
	if err != nil {
		log.Printf("could not get user Id for %s: %s", loginName, err)
		if reqID, ok := requestID(err); ok {
			log.Printf("[DEBUG] request ID is %s\n", reqID)
		}
		return "not initialized"
	}
	return account.Id
}

func requestID(err error) (string, bool) {
	st, ok := status.FromError(err)
	if ok {
		for _, d := range st.Details() {
			if reqInfo, ok := d.(*errdetails.RequestInfo); ok {
				return reqInfo.RequestId, true
			}
		}
	}
	return "", false
}
