package options

import (
	"context"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/status"

	sdkerrors "github.com/yandex-cloud/go-sdk/v2/pkg/errors"
)

// WithDialTimeout bounds the wait for a ready gRPC connection without limiting
// the RPC or stream itself. A non-positive value preserves gRPC's lazy dialing.
func WithDialTimeout(timeout time.Duration) Option {
	return func(o *Options) { o.DialTimeout = timeout }
}

type dialTimeout time.Duration

// grpc.NewClient ignores grpc.WithTimeout. Wait on the shared connection so
// that one caller timing out does not close it for other RPCs.
func (d dialTimeout) ready(ctx context.Context, cc *grpc.ClientConn) error {
	state := cc.GetState()
	if state == connectivity.Ready {
		return nil
	}
	wait, cancel := context.WithTimeout(ctx, time.Duration(d))
	defer cancel()
	for state != connectivity.Ready {
		switch state {
		case connectivity.Shutdown:
			return sdkerrors.ErrConnContextClosed
		case connectivity.Idle:
			cc.Connect()
		}
		if !cc.WaitForStateChange(wait, state) {
			if ctx.Err() != nil {
				return status.FromContextError(ctx.Err()).Err()
			}
			return &sdkerrors.DialError{Addr: cc.Target(), Err: wait.Err()}
		}
		state = cc.GetState()
	}
	return nil
}

func (d dialTimeout) unary(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	if err := d.ready(ctx, cc); err != nil {
		return err
	}
	return invoke(ctx, method, req, reply, cc, opts...)
}

func (d dialTimeout) stream(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, stream grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
	if err := d.ready(ctx, cc); err != nil {
		return nil, err
	}
	return stream(ctx, desc, cc, method, opts...)
}
