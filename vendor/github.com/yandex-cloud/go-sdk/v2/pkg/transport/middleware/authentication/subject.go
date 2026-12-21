package authentication

import (
	"context"
	"fmt"

	"google.golang.org/grpc"

	"github.com/yandex-cloud/go-sdk/v2/pkg/authentication"
)

// authSubject defines an interface for entities capable of creating IAM tokens and providing a singleflight key.
type authSubject interface {
	createIAMToken(ctx context.Context, a authentication.Authenticator) (authentication.IamToken, error)
	flightKey() string
}

// userAccount represents an entity for authenticated user actions, including generating IAM tokens and managing identity.
type userAccount struct{}

// serviceAccount represents a service account used for IAM token delegation.
type serviceAccount struct {
	id string
}

// createIAMToken generates an IAM token using the provided Authenticator and context, returning the token or an error.
func (s userAccount) createIAMToken(ctx context.Context, a authentication.Authenticator) (authentication.IamToken, error) {
	return a.CreateIAMToken(ctx)
}

func (userAccount) flightKey() string {
	return "user"
}

// createIAMToken generates an IAM token for the current service account using the provided authenticator.
func (s serviceAccount) createIAMToken(ctx context.Context, a authentication.Authenticator) (authentication.IamToken, error) {
	return a.CreateIAMTokenForServiceAccount(ctx, s.id)
}

func (s serviceAccount) flightKey() string {
	return "service-account:" + s.id
}

// SAGetter is a function type that retrieves a service account ID from the given context and may return an error.
type SAGetter func(ctx context.Context) (string, error)

// WithAuthAsServiceAccount requests a token for the specified service account for this RPC.
func WithAuthAsServiceAccount(id string) grpc.CallOption {
	return WithAuthAsServiceAccounts(func(context.Context) (string, error) { return id, nil })
}

// WithAuthAsServiceAccounts selects a service account from each RPC's context.
// A per-call option overrides an account set with grpc.WithDefaultCallOptions.
func WithAuthAsServiceAccounts(get SAGetter) grpc.CallOption {
	return &withServiceAccountID{serviceAccountIDGet: get}
}

// withServiceAccountID is a gRPC call option containing logic to retrieve and use a service account ID for delegation.
type withServiceAccountID struct {
	grpc.EmptyCallOption
	serviceAccountIDGet SAGetter
}

// callAuthSubject resolves and returns an authSubject depending on the context and provided options.
func callAuthSubject(ctx context.Context, originalSubject bool, os []grpc.CallOption) (authSubject, error) {
	if originalSubject {
		return userAccount{}, nil
	}

	var saOpt *withServiceAccountID

	for _, o := range os {
		o, ok := o.(*withServiceAccountID)
		if ok {
			saOpt = o
		}
	}

	var subject authSubject = userAccount{}

	if saOpt != nil {
		if saOpt.serviceAccountIDGet == nil {
			return nil, fmt.Errorf("service account getter is required")
		}
		sa, err := saOpt.serviceAccountIDGet(ctx)
		if err != nil {
			return nil, fmt.Errorf("get service account for delegation: %w", err)
		}
		if sa == "" {
			return nil, fmt.Errorf("service account ID is required for delegation")
		}

		subject = serviceAccount{
			id: sa,
		}
	}

	return subject, nil
}
