package pluginsdk_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/cdn/v1"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/endpoint"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/operation"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/acceptanceenv"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
	svc_cdn "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/cdn/pluginsdk"
)

type fakeRawLogsServer struct {
	cdn.UnimplementedRawLogsServiceServer

	mu           sync.Mutex
	activateFn   func(context.Context, *cdn.ActivateRawLogsRequest) (*operation.Operation, error)
	deactivateFn func(context.Context, *cdn.DeactivateRawLogsRequest) (*operation.Operation, error)
	getFn        func(context.Context, *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error)
	updateFn     func(context.Context, *cdn.UpdateRawLogsRequest) (*operation.Operation, error)
	activateReqs []*cdn.ActivateRawLogsRequest
	deactReqs    []*cdn.DeactivateRawLogsRequest
	getReqs      []*cdn.GetRawLogsRequest
	updateReqs   []*cdn.UpdateRawLogsRequest
}

func (f *fakeRawLogsServer) Activate(ctx context.Context, req *cdn.ActivateRawLogsRequest) (*operation.Operation, error) {
	f.mu.Lock()
	f.activateReqs = append(f.activateReqs, req)
	fn := f.activateFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "Activate not mocked")
}

func (f *fakeRawLogsServer) Deactivate(ctx context.Context, req *cdn.DeactivateRawLogsRequest) (*operation.Operation, error) {
	f.mu.Lock()
	f.deactReqs = append(f.deactReqs, req)
	fn := f.deactivateFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "Deactivate not mocked")
}

func (f *fakeRawLogsServer) Get(ctx context.Context, req *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
	f.mu.Lock()
	f.getReqs = append(f.getReqs, req)
	fn := f.getFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "Get not mocked")
}

func (f *fakeRawLogsServer) Update(ctx context.Context, req *cdn.UpdateRawLogsRequest) (*operation.Operation, error) {
	f.mu.Lock()
	f.updateReqs = append(f.updateReqs, req)
	fn := f.updateFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "Update not mocked")
}

type fakeOperationServer struct {
	operation.UnimplementedOperationServiceServer

	mu    sync.Mutex
	getFn func(context.Context, *operation.GetOperationRequest) (*operation.Operation, error)
	calls int
}

func (f *fakeOperationServer) Get(ctx context.Context, req *operation.GetOperationRequest) (*operation.Operation, error) {
	f.mu.Lock()
	f.calls++
	fn := f.getFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, req)
	}
	return nil, status.Error(codes.NotFound, "operation not found")
}

func mustDoneOperation(t *testing.T, id string, metadata, resp proto.Message) *operation.Operation {
	t.Helper()
	metaAny, err := anypb.New(metadata)
	require.NoError(t, err)
	respAny, err := anypb.New(resp)
	require.NoError(t, err)
	return &operation.Operation{
		Id:       id,
		Done:     true,
		Metadata: metaAny,
		Result:   &operation.Operation_Response{Response: respAny},
	}
}

func mustPendingOperation(t *testing.T, id string, metadata proto.Message) *operation.Operation {
	t.Helper()
	metaAny, err := anypb.New(metadata)
	require.NoError(t, err)
	return &operation.Operation{
		Id:       id,
		Done:     false,
		Metadata: metaAny,
	}
}

func newRawLogsTestConfig(t *testing.T, rawLogs *fakeRawLogsServer, ops *fakeOperationServer) *providerconfig.Config {
	t.Helper()

	grpcServer := grpc.NewServer()
	endpointServer := &acceptanceenv.EndpointServer{}
	endpoint.RegisterApiEndpointServiceServer(grpcServer, endpointServer)
	cdn.RegisterRawLogsServiceServer(grpcServer, rawLogs)
	if ops != nil {
		operation.RegisterOperationServiceServer(grpcServer, ops)
	}

	listener := acceptanceenv.LoopbackListener(t)
	addr := listener.Addr().String()
	endpointServer.Endpoints = []*endpoint.ApiEndpoint{
		{Id: "endpoint", Address: addr},
		{Id: "iam", Address: addr},
		{Id: "cdn", Address: addr},
		{Id: "operation", Address: addr},
	}
	go func() { _ = grpcServer.Serve(listener) }()
	t.Cleanup(grpcServer.Stop)

	config := &providerconfig.Config{
		Endpoint:  addr,
		Token:     "t1.a.b",
		Plaintext: true,
	}
	require.NoError(t, config.InitAndValidate(context.Background(), acceptanceenv.TerraformVersion, false))
	return config
}

func TestResourceYandexCDNRawLogsSchema(t *testing.T) {
	t.Parallel()

	res := svc_cdn.ResourceYandexCDNRawLogs()
	require.NoError(t, res.InternalValidate(nil, true))

	assert.Contains(t, svc_cdn.Resources(), "yandex_cdn_raw_logs")
	assert.True(t, res.Schema["resource_id"].Required)
	assert.True(t, res.Schema["resource_id"].ForceNew)
	assert.True(t, res.Schema["bucket_name"].Required)
	assert.True(t, res.Schema["file_prefix"].Optional)
	assert.Equal(t, "", res.Schema["file_prefix"].Default)
	assert.True(t, res.Schema["bucket_region"].Optional)
	assert.Equal(t, "", res.Schema["bucket_region"].Default)
	assert.True(t, res.Schema["status"].Computed)
	assert.NotNil(t, res.Importer)
	assert.NotNil(t, res.Timeouts)

	validationCases := []struct {
		field string
		value string
		valid bool
	}{
		{"resource_id", "", false},
		{"resource_id", "cdn-res-1", true},
		{"resource_id", strings.Repeat("a", 50), true},
		{"resource_id", strings.Repeat("a", 51), false},
		{"bucket_name", "", false},
		{"bucket_name", "my-bucket", true},
		{"bucket_name", strings.Repeat("b", 1024), true},
		{"bucket_name", strings.Repeat("b", 1025), false},
		{"file_prefix", "", true},
		{"file_prefix", "logs", true},
		{"file_prefix", "logs/", false},
		{"file_prefix", strings.Repeat("p", 50), true},
		{"file_prefix", strings.Repeat("p", 51), false},
		{"bucket_region", "", true},
		{"bucket_region", strings.Repeat("r", 50), true},
		{"bucket_region", strings.Repeat("r", 51), false},
	}

	for _, tc := range validationCases {
		t.Run(tc.field+"_"+tc.value[:min(len(tc.value), 8)], func(t *testing.T) {
			t.Parallel()
			diags := res.Schema[tc.field].ValidateDiagFunc(tc.value, cty.GetAttrPath(tc.field))
			if tc.valid {
				assert.Empty(t, diags)
			} else {
				assert.True(t, diags.HasError())
			}
		})
	}
}

func TestResourceYandexCDNRawLogsCreate(t *testing.T) {
	t.Parallel()

	rawLogs := &fakeRawLogsServer{}
	ops := &fakeOperationServer{}

	rawLogs.activateFn = func(_ context.Context, req *cdn.ActivateRawLogsRequest) (*operation.Operation, error) {
		return mustPendingOperation(t, "op-activate", &cdn.ActivateRawLogsMetadata{
			ResourceId: req.GetResourceId(),
		}), nil
	}
	ops.getFn = func(_ context.Context, req *operation.GetOperationRequest) (*operation.Operation, error) {
		assert.Equal(t, "op-activate", req.GetOperationId())
		return mustDoneOperation(t, "op-activate",
			&cdn.ActivateRawLogsMetadata{ResourceId: "res-123"},
			&cdn.ActivateRawLogsResponse{
				Status: cdn.RawLogsStatus_RAW_LOGS_STATUS_PENDING,
				Settings: &cdn.RawLogsSettings{
					BucketName:   "my-logs-bucket",
					BucketRegion: "ru-central1",
					FilePrefix:   "logs",
				},
			},
		), nil
	}
	rawLogs.getFn = func(_ context.Context, req *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
		return &cdn.GetRawLogsResponse{
			Status: cdn.RawLogsStatus_RAW_LOGS_STATUS_OK,
			Settings: &cdn.RawLogsSettings{
				BucketName:   "my-logs-bucket",
				BucketRegion: "ru-central1",
				FilePrefix:   "logs",
			},
		}, nil
	}

	config := newRawLogsTestConfig(t, rawLogs, ops)
	res := svc_cdn.ResourceYandexCDNRawLogs()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"resource_id":   "res-123",
		"bucket_name":   "my-logs-bucket",
		"bucket_region": "ru-central1",
		"file_prefix":   "logs",
	})

	diags := res.CreateContext(context.Background(), d, config)
	assert.Empty(t, diags)

	require.Len(t, rawLogs.activateReqs, 1)
	assert.Equal(t, "res-123", rawLogs.activateReqs[0].GetResourceId())
	assert.Equal(t, "my-logs-bucket", rawLogs.activateReqs[0].GetSettings().GetBucketName())
	assert.Equal(t, "ru-central1", rawLogs.activateReqs[0].GetSettings().GetBucketRegion())
	assert.Equal(t, "logs", rawLogs.activateReqs[0].GetSettings().GetFilePrefix())
	assert.Equal(t, 1, ops.calls)
	assert.Len(t, rawLogs.getReqs, 1)

	assert.Equal(t, "res-123", d.Id())
	assert.Equal(t, "res-123", d.Get("resource_id"))
	assert.Equal(t, "my-logs-bucket", d.Get("bucket_name"))
	assert.Equal(t, "ru-central1", d.Get("bucket_region"))
	assert.Equal(t, "logs", d.Get("file_prefix"))
	assert.Equal(t, cdn.RawLogsStatus_RAW_LOGS_STATUS_OK.String(), d.Get("status"))
}

func TestResourceYandexCDNRawLogsCreateConflict(t *testing.T) {
	t.Parallel()

	for _, code := range []codes.Code{codes.AlreadyExists, codes.FailedPrecondition} {
		t.Run(code.String(), func(t *testing.T) {
			t.Parallel()

			rawLogs := &fakeRawLogsServer{
				activateFn: func(_ context.Context, _ *cdn.ActivateRawLogsRequest) (*operation.Operation, error) {
					return nil, status.Error(code, "raw logs already activated")
				},
			}
			config := newRawLogsTestConfig(t, rawLogs, nil)
			res := svc_cdn.ResourceYandexCDNRawLogs()
			d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
				"resource_id": "res-conflict",
				"bucket_name": "my-logs-bucket",
			})

			diags := res.CreateContext(context.Background(), d, config)
			require.True(t, diags.HasError())
			assert.Contains(t, diags[0].Summary, "terraform import")
			assert.Empty(t, d.Id())
			assert.Empty(t, rawLogs.updateReqs)
			assert.Empty(t, rawLogs.getReqs)
		})
	}
}

func TestResourceYandexCDNRawLogsRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		getFn          func(context.Context, *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error)
		wantID         string
		wantStatus     string
		wantBucket     string
		wantRegion     string
		wantPrefix     string
		wantHasError   bool
		wantHasWarning bool
	}{
		{
			name: "ok",
			getFn: func(_ context.Context, _ *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
				return &cdn.GetRawLogsResponse{
					Status: cdn.RawLogsStatus_RAW_LOGS_STATUS_OK,
					Settings: &cdn.RawLogsSettings{
						BucketName:   "bucket-a",
						BucketRegion: "ru-central1",
						FilePrefix:   "cdn",
					},
				}, nil
			},
			wantID:     "res-1",
			wantStatus: cdn.RawLogsStatus_RAW_LOGS_STATUS_OK.String(),
			wantBucket: "bucket-a",
			wantRegion: "ru-central1",
			wantPrefix: "cdn",
		},
		{
			name: "pending",
			getFn: func(_ context.Context, _ *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
				return &cdn.GetRawLogsResponse{
					Status: cdn.RawLogsStatus_RAW_LOGS_STATUS_PENDING,
					Settings: &cdn.RawLogsSettings{
						BucketName: "bucket-a",
					},
				}, nil
			},
			wantID:     "res-1",
			wantStatus: cdn.RawLogsStatus_RAW_LOGS_STATUS_PENDING.String(),
			wantBucket: "bucket-a",
		},
		{
			name: "failed_returns_warning",
			getFn: func(_ context.Context, _ *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
				return &cdn.GetRawLogsResponse{
					Status: cdn.RawLogsStatus_RAW_LOGS_STATUS_FAILED,
					Settings: &cdn.RawLogsSettings{
						BucketName: "bucket-a",
					},
				}, nil
			},
			wantID:         "res-1",
			wantStatus:     cdn.RawLogsStatus_RAW_LOGS_STATUS_FAILED.String(),
			wantBucket:     "bucket-a",
			wantHasWarning: true,
		},
		{
			name: "not_activated_clears_id",
			getFn: func(_ context.Context, _ *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
				return &cdn.GetRawLogsResponse{
					Status: cdn.RawLogsStatus_RAW_LOGS_STATUS_NOT_ACTIVATED,
				}, nil
			},
			wantID: "",
		},
		{
			name: "unspecified_and_nil_settings",
			getFn: func(_ context.Context, _ *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
				return &cdn.GetRawLogsResponse{
					Status:   cdn.RawLogsStatus_RAW_LOGS_STATUS_UNSPECIFIED,
					Settings: nil,
				}, nil
			},
			wantID:     "res-1",
			wantStatus: cdn.RawLogsStatus_RAW_LOGS_STATUS_UNSPECIFIED.String(),
		},
		{
			name: "not_found_clears_id",
			getFn: func(_ context.Context, _ *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
				return nil, status.Error(codes.NotFound, "resource not found")
			},
			wantID: "",
		},
		{
			name: "permission_denied_returns_error",
			getFn: func(_ context.Context, _ *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
				return nil, status.Error(codes.PermissionDenied, "denied")
			},
			wantID:       "res-1",
			wantHasError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rawLogs := &fakeRawLogsServer{getFn: tc.getFn}
			config := newRawLogsTestConfig(t, rawLogs, nil)
			res := svc_cdn.ResourceYandexCDNRawLogs()
			d := res.TestResourceData()
			d.SetId("res-1")
			if tc.name == "unspecified_and_nil_settings" {
				require.NoError(t, d.Set("bucket_name", "stale-bucket"))
				require.NoError(t, d.Set("bucket_region", "ru-central1"))
				require.NoError(t, d.Set("file_prefix", "stale-prefix"))
			}

			diags := res.ReadContext(context.Background(), d, config)
			assert.Equal(t, tc.wantHasError, diags.HasError())
			hasWarning := false
			for _, dg := range diags {
				if dg.Severity == diag.Warning {
					hasWarning = true
				}
			}
			assert.Equal(t, tc.wantHasWarning, hasWarning)
			assert.Equal(t, tc.wantID, d.Id())

			if tc.wantID != "" && !tc.wantHasError {
				assert.Equal(t, tc.wantID, d.Get("resource_id"))
				assert.Equal(t, tc.wantStatus, d.Get("status"))
				assert.Equal(t, tc.wantBucket, d.Get("bucket_name"))
				assert.Equal(t, tc.wantRegion, d.Get("bucket_region"))
				assert.Equal(t, tc.wantPrefix, d.Get("file_prefix"))
			}
		})
	}
}

func TestResourceYandexCDNRawLogsUpdateSendsAllSettings(t *testing.T) {
	t.Parallel()

	rawLogs := &fakeRawLogsServer{
		updateFn: func(_ context.Context, req *cdn.UpdateRawLogsRequest) (*operation.Operation, error) {
			return mustDoneOperation(t, "op-update",
				&cdn.UpdateRawLogsMetadata{ResourceId: req.GetResourceId()},
				&cdn.UpdateRawLogsResponse{
					Status:   cdn.RawLogsStatus_RAW_LOGS_STATUS_OK,
					Settings: req.GetSettings(),
				},
			), nil
		},
		getFn: func(_ context.Context, _ *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
			return &cdn.GetRawLogsResponse{
				Status: cdn.RawLogsStatus_RAW_LOGS_STATUS_OK,
				Settings: &cdn.RawLogsSettings{
					BucketName:   "existing-bucket",
					BucketRegion: "ru-central1",
					FilePrefix:   "new-prefix",
				},
			}, nil
		},
	}

	config := newRawLogsTestConfig(t, rawLogs, nil)
	res := svc_cdn.ResourceYandexCDNRawLogs()

	instanceState := &terraform.InstanceState{
		ID: "res-123",
		Attributes: map[string]string{
			"resource_id":   "res-123",
			"bucket_name":   "existing-bucket",
			"bucket_region": "ru-central1",
			"file_prefix":   "old-prefix",
			"status":        cdn.RawLogsStatus_RAW_LOGS_STATUS_OK.String(),
		},
	}
	instanceDiff := &terraform.InstanceDiff{
		Attributes: map[string]*terraform.ResourceAttrDiff{
			"file_prefix": {
				Old: "old-prefix",
				New: "new-prefix",
			},
		},
	}
	newState, diags := res.Apply(context.Background(), instanceState, instanceDiff, config)
	assert.Empty(t, diags)

	require.Len(t, rawLogs.updateReqs, 1)
	assert.Equal(t, "res-123", rawLogs.updateReqs[0].GetResourceId())
	assert.Equal(t, "existing-bucket", rawLogs.updateReqs[0].GetSettings().GetBucketName())
	assert.Equal(t, "ru-central1", rawLogs.updateReqs[0].GetSettings().GetBucketRegion())
	assert.Equal(t, "new-prefix", rawLogs.updateReqs[0].GetSettings().GetFilePrefix())
	assert.Len(t, rawLogs.getReqs, 1)
	require.NotNil(t, newState)
	assert.Equal(t, "new-prefix", newState.Attributes["file_prefix"])
}

func TestResourceYandexCDNRawLogsDelete(t *testing.T) {
	t.Parallel()

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		rawLogs := &fakeRawLogsServer{
			deactivateFn: func(_ context.Context, req *cdn.DeactivateRawLogsRequest) (*operation.Operation, error) {
				return mustDoneOperation(t, "op-deactivate",
					&cdn.DeactivateRawLogsMetadata{ResourceId: req.GetResourceId()},
					&emptypb.Empty{},
				), nil
			},
		}
		config := newRawLogsTestConfig(t, rawLogs, nil)
		res := svc_cdn.ResourceYandexCDNRawLogs()
		d := res.TestResourceData()
		d.SetId("res-123")

		diags := res.DeleteContext(context.Background(), d, config)
		assert.Empty(t, diags)
		require.Len(t, rawLogs.deactReqs, 1)
		assert.Equal(t, "res-123", rawLogs.deactReqs[0].GetResourceId())
	})

	t.Run("not_found_is_idempotent", func(t *testing.T) {
		t.Parallel()

		rawLogs := &fakeRawLogsServer{
			deactivateFn: func(_ context.Context, _ *cdn.DeactivateRawLogsRequest) (*operation.Operation, error) {
				return nil, status.Error(codes.NotFound, "not found")
			},
		}
		config := newRawLogsTestConfig(t, rawLogs, nil)
		res := svc_cdn.ResourceYandexCDNRawLogs()
		d := res.TestResourceData()
		d.SetId("res-123")

		diags := res.DeleteContext(context.Background(), d, config)
		assert.Empty(t, diags)
		assert.Empty(t, d.Id())
	})

	t.Run("permission_denied_returns_error", func(t *testing.T) {
		t.Parallel()

		rawLogs := &fakeRawLogsServer{
			deactivateFn: func(_ context.Context, _ *cdn.DeactivateRawLogsRequest) (*operation.Operation, error) {
				return nil, status.Error(codes.PermissionDenied, "denied")
			},
		}
		config := newRawLogsTestConfig(t, rawLogs, nil)
		res := svc_cdn.ResourceYandexCDNRawLogs()
		d := res.TestResourceData()
		d.SetId("res-123")

		diags := res.DeleteContext(context.Background(), d, config)
		assert.True(t, diags.HasError())
		assert.Equal(t, "res-123", d.Id())
	})
}

func TestResourceYandexCDNRawLogsImport(t *testing.T) {
	t.Parallel()

	res := svc_cdn.ResourceYandexCDNRawLogs()
	d := res.TestResourceData()
	d.SetId("res-import-123")

	imported, err := res.Importer.StateContext(context.Background(), d, nil)
	require.NoError(t, err)
	require.Len(t, imported, 1)
	assert.Equal(t, "res-import-123", imported[0].Id())
}

func TestResourceYandexCDNRawLogsCreateRetriesNotFound(t *testing.T) {
	t.Parallel()

	attempts := 0
	rawLogs := &fakeRawLogsServer{}
	rawLogs.activateFn = func(_ context.Context, req *cdn.ActivateRawLogsRequest) (*operation.Operation, error) {
		attempts++
		if attempts == 1 {
			return nil, status.Error(codes.NotFound, "entity not found")
		}
		return mustDoneOperation(t, "op-activate",
			&cdn.ActivateRawLogsMetadata{ResourceId: req.GetResourceId()},
			&cdn.ActivateRawLogsResponse{
				Status:   cdn.RawLogsStatus_RAW_LOGS_STATUS_OK,
				Settings: req.GetSettings(),
			},
		), nil
	}
	rawLogs.getFn = func(_ context.Context, _ *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
		return &cdn.GetRawLogsResponse{
			Status: cdn.RawLogsStatus_RAW_LOGS_STATUS_OK,
			Settings: &cdn.RawLogsSettings{
				BucketName: "my-logs-bucket",
				FilePrefix: "logs",
			},
		}, nil
	}

	config := newRawLogsTestConfig(t, rawLogs, nil)
	res := svc_cdn.ResourceYandexCDNRawLogs()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"resource_id": "res-retry",
		"bucket_name": "my-logs-bucket",
		"file_prefix": "logs",
	})

	diags := res.CreateContext(context.Background(), d, config)
	assert.Empty(t, diags)
	assert.Equal(t, 2, attempts)
	assert.Len(t, rawLogs.activateReqs, 2)
	assert.Equal(t, "res-retry", d.Id())
}

func TestResourceYandexCDNRawLogsUpdateClearsFilePrefix(t *testing.T) {
	t.Parallel()

	rawLogs := &fakeRawLogsServer{
		activateFn: func(_ context.Context, req *cdn.ActivateRawLogsRequest) (*operation.Operation, error) {
			return mustDoneOperation(t, "op-activate",
				&cdn.ActivateRawLogsMetadata{ResourceId: req.GetResourceId()},
				&cdn.ActivateRawLogsResponse{
					Status:   cdn.RawLogsStatus_RAW_LOGS_STATUS_OK,
					Settings: req.GetSettings(),
				},
			), nil
		},
		getFn: func(_ context.Context, _ *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
			return &cdn.GetRawLogsResponse{
				Status: cdn.RawLogsStatus_RAW_LOGS_STATUS_OK,
				Settings: &cdn.RawLogsSettings{
					BucketName:   "existing-bucket",
					BucketRegion: "ru-central1",
				},
			}, nil
		},
	}

	config := newRawLogsTestConfig(t, rawLogs, nil)
	res := svc_cdn.ResourceYandexCDNRawLogs()

	instanceState := &terraform.InstanceState{
		ID: "res-123",
		Attributes: map[string]string{
			"resource_id":   "res-123",
			"bucket_name":   "existing-bucket",
			"bucket_region": "ru-central1",
			"file_prefix":   "old-prefix",
			"status":        cdn.RawLogsStatus_RAW_LOGS_STATUS_OK.String(),
		},
	}
	instanceDiff := &terraform.InstanceDiff{
		Attributes: map[string]*terraform.ResourceAttrDiff{
			"file_prefix": {
				Old: "old-prefix",
				New: "",
			},
		},
	}
	newState, diags := res.Apply(context.Background(), instanceState, instanceDiff, config)
	assert.Empty(t, diags)

	assert.Empty(t, rawLogs.updateReqs)
	require.Len(t, rawLogs.activateReqs, 1)
	assert.Equal(t, "res-123", rawLogs.activateReqs[0].GetResourceId())
	assert.Equal(t, "existing-bucket", rawLogs.activateReqs[0].GetSettings().GetBucketName())
	assert.Equal(t, "ru-central1", rawLogs.activateReqs[0].GetSettings().GetBucketRegion())
	assert.Equal(t, "", rawLogs.activateReqs[0].GetSettings().GetFilePrefix())
	require.Len(t, rawLogs.getReqs, 1)
	require.NotNil(t, newState)
	assert.Equal(t, "", newState.Attributes["file_prefix"])
}

func TestCDNRawLogsCreateDoesNotRetryOperationNotFound(t *testing.T) {
	t.Parallel()

	meta, err := anypb.New(&cdn.ActivateRawLogsMetadata{ResourceId: "res-missing-bucket"})
	require.NoError(t, err)

	attempts := 0
	rawLogs := &fakeRawLogsServer{
		activateFn: func(_ context.Context, _ *cdn.ActivateRawLogsRequest) (*operation.Operation, error) {
			attempts++
			return &operation.Operation{
				Id:       "op-failed",
				Done:     true,
				Metadata: meta,
				Result: &operation.Operation_Error{
					Error: status.New(codes.NotFound, "bucket not found").Proto(),
				},
			}, nil
		},
	}

	config := newRawLogsTestConfig(t, rawLogs, nil)
	res := svc_cdn.ResourceYandexCDNRawLogs()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"resource_id": "res-missing-bucket",
		"bucket_name": "missing-bucket",
		"file_prefix": "logs",
	})

	diags := res.CreateContext(context.Background(), d, config)
	require.True(t, diags.HasError())
	assert.Contains(t, diags[0].Summary, "bucket not found")
	assert.Equal(t, 1, attempts)
	assert.Len(t, rawLogs.activateReqs, 1)
	assert.Empty(t, d.Id())
}

func TestResourceYandexCDNRawLogsCreateRetriesOperationEntityNotFound(t *testing.T) {
	t.Parallel()

	activateAttempts := 0
	rawLogs := &fakeRawLogsServer{}
	rawLogs.activateFn = func(_ context.Context, req *cdn.ActivateRawLogsRequest) (*operation.Operation, error) {
		activateAttempts++
		return mustPendingOperation(t, "op-activate", &cdn.ActivateRawLogsMetadata{
			ResourceId: req.GetResourceId(),
		}), nil
	}

	meta, err := anypb.New(&cdn.ActivateRawLogsMetadata{ResourceId: "res-retry-operation"})
	require.NoError(t, err)

	opAttempts := 0
	ops := &fakeOperationServer{}
	ops.getFn = func(_ context.Context, _ *operation.GetOperationRequest) (*operation.Operation, error) {
		opAttempts++
		if opAttempts == 1 {
			return &operation.Operation{
				Id:       "op-activate",
				Done:     true,
				Metadata: meta,
				Result: &operation.Operation_Error{
					Error: status.New(codes.NotFound, "entity not found").Proto(),
				},
			}, nil
		}
		return mustDoneOperation(t, "op-activate",
			&cdn.ActivateRawLogsMetadata{ResourceId: "res-retry-operation"},
			&cdn.ActivateRawLogsResponse{
				Status: cdn.RawLogsStatus_RAW_LOGS_STATUS_OK,
				Settings: &cdn.RawLogsSettings{
					BucketName: "my-logs-bucket",
					FilePrefix: "logs",
				},
			},
		), nil
	}

	rawLogs.getFn = func(_ context.Context, _ *cdn.GetRawLogsRequest) (*cdn.GetRawLogsResponse, error) {
		return &cdn.GetRawLogsResponse{
			Status: cdn.RawLogsStatus_RAW_LOGS_STATUS_OK,
			Settings: &cdn.RawLogsSettings{
				BucketName: "my-logs-bucket",
				FilePrefix: "logs",
			},
		}, nil
	}

	config := newRawLogsTestConfig(t, rawLogs, ops)
	res := svc_cdn.ResourceYandexCDNRawLogs()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
		"resource_id": "res-retry-operation",
		"bucket_name": "my-logs-bucket",
		"file_prefix": "logs",
	})

	diags := res.CreateContext(context.Background(), d, config)
	assert.Empty(t, diags)
	assert.Equal(t, 2, activateAttempts)
	assert.Equal(t, 2, opAttempts)
	assert.Len(t, rawLogs.activateReqs, 2)
	assert.Equal(t, "res-retry-operation", d.Id())
}
