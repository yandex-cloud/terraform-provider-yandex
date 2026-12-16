// Package envlookup loads shared acceptance environment names and identities through the SDK.
package envlookup

import (
	"context"
	"log"

	"github.com/yandex-cloud/go-genproto/yandex/cloud/iam/v1"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/resourcemanager/v1"
	ycsdk "github.com/yandex-cloud/go-sdk/v2"
	iamsdk "github.com/yandex-cloud/go-sdk/v2/services/iam/v1"
	resourcemanagersdk "github.com/yandex-cloud/go-sdk/v2/services/resourcemanager/v1"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/status"
)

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

func FolderByID(sdk *ycsdk.SDK, folderID string) *resourcemanager.Folder {
	folder, err := resourcemanagersdk.NewFolderClient(sdk).Get(context.Background(), &resourcemanager.GetFolderRequest{
		FolderId: folderID,
	})
	if err != nil {
		log.Printf("could not get folder name for %s: %s", folderID, err)
		if reqID, ok := requestID(err); ok {
			log.Printf("[DEBUG] request ID is %s\n", reqID)
		}
		return nil
	}
	return folder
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
