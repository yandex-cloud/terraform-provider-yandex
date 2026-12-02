package s3

import (
	"context"
	"fmt"
	"log"
)

// ClientProvider retains the default client configured for one provider instance.
type ClientProvider struct {
	defaultClient *Client
}

func (p *ClientProvider) Initialize(ctx context.Context, endpoint, accessKey, secretKey string, shared *SharedCredentials, token func(context.Context) (string, error)) error {
	if endpoint == "" {
		return nil
	}
	if shared != nil && (accessKey == "" || secretKey == "") {
		accessKey, secretKey = shared.StorageAccessKey, shared.StorageSecretKey
	}
	iamToken, err := token(ctx)
	if err != nil {
		log.Println("[WARN] Failed to get IAM token for default storage client:", err)
		iamToken = ""
	}
	if (accessKey == "" || secretKey == "") && iamToken == "" {
		return nil
	}
	p.defaultClient, err = NewClient(ctx, accessKey, secretKey, iamToken, endpoint)
	return err
}

func (p *ClientProvider) Default() *Client {
	if p == nil {
		return nil
	}
	return p.defaultClient
}

func (p *ClientProvider) Get(ctx context.Context, accessKey, secretKey, endpoint string) (*Client, error) {
	if accessKey == "" || secretKey == "" {
		if p.Default() == nil {
			return nil, fmt.Errorf("failed to get default storage client")
		}
		return p.Default(), nil
	}
	// Resource credentials always select a separate client without an IAM token.
	return NewClient(ctx, accessKey, secretKey, "", endpoint)
}
