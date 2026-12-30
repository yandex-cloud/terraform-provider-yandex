package config

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/mitchellh/go-homedir"
	ycsdkv2 "github.com/yandex-cloud/go-sdk/v2"
	"github.com/yandex-cloud/go-sdk/v2/credentials"
	"github.com/yandex-cloud/go-sdk/v2/pkg/endpoints"
	iamkeyv2 "github.com/yandex-cloud/go-sdk/v2/pkg/iamkey"
	"github.com/yandex-cloud/go-sdk/v2/pkg/options"
	"github.com/yandex-cloud/go-sdk/v2/pkg/options/retry"
	"github.com/yandex-cloud/go-sdk/v2/pkg/transport/middleware/idempotency"
	"github.com/yandex-cloud/go-sdk/v2/pkg/transport/middleware/requestid"
	"github.com/yandex-cloud/terraform-provider-yandex/version"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/yandex-cloud/terraform-provider-yandex/pkg/config"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/logging"
)

const (
	DefaultTimeout = 30 * time.Minute
)

type State struct {
	Endpoint                       types.String `tfsdk:"endpoint"`
	FolderID                       types.String `tfsdk:"folder_id"`
	CloudID                        types.String `tfsdk:"cloud_id"`
	OrganizationID                 types.String `tfsdk:"organization_id"`
	Zone                           types.String `tfsdk:"zone"`
	Token                          types.String `tfsdk:"token"`
	ServiceAccountKeyFileOrContent types.String `tfsdk:"service_account_key_file"`
	Plaintext                      types.Bool   `tfsdk:"plaintext"`
	Insecure                       types.Bool   `tfsdk:"insecure"`
	MaxRetries                     types.Int64  `tfsdk:"max_retries"`
	Region                         types.String `tfsdk:"region_id"`
}

// TODO: remove yandex.Config when it is not used
type iamToken struct {
	Token     string
	expiresAt time.Time
}

func (t iamToken) IsValid() bool {
	return t.Token != "" && t.expiresAt.After(time.Now())
}

type DiscoverEndpoints func(context.Context, string, bool, bool) (endpoints.EndpointsResolver, error)

type Config struct {
	DiscoverEndpoints DiscoverEndpoints

	ProviderState State

	UserAgent types.String
	SDKv2     *ycsdkv2.SDK
	iamToken  *iamToken
	// ServiceData is supplied by provider assembly; the core does not interpret it.
	ServiceData any
}

// AcceptanceSDK is supplied only by the internal acceptance binary,
// before running the provider factories. That binary owns its lifetime.
var AcceptanceSDK *ycsdkv2.SDK

// Client configures and returns a fully initialized Yandex Cloud SDK
func (c *Config) InitAndValidate(ctx context.Context, terraformVersion string, sweeper bool, diags diag.Diagnostics) diag.Diagnostics {
	ctx = requestid.ContextWithClientTraceID(ctx, uuid.New().String())

	credentialsV2, err := c.Credentials(ctx)
	if err != nil {
		diags.AddError("Failed to configure", err.Error())
		return diags
	}

	c.UserAgent = types.StringValue(config.BuildUserAgent(terraformVersion, sweeper))

	headerMD := metadata.Pairs("user-agent", c.UserAgent.ValueString())

	requestIDInterceptor := requestid.Interceptor()
	idempotencyIntepceptor := idempotency.Interceptor()

	var interceptors = []grpc.UnaryClientInterceptor{
		idempotencyIntepceptor,
		requestIDInterceptor,
	}

	if os.Getenv("TF_ENABLE_API_LOGGING") != "" {
		log.Print("[INFO] API logging has been requested, turning on")
		interceptors = append(interceptors, logging.NewAPILoggingUnaryInterceptor())
	}

	retryOptions, err := retry.RetryDialOption(
		retry.WithRetries(retry.DefaultNameConfig(), int(c.ProviderState.MaxRetries.ValueInt64())),
		retry.WithThrottlingMode(retry.ThrottlingModeTemporary),
	)
	if err != nil {
		diags.AddError("Failed to configure", err.Error())
		return diags
	}

	grpcOptions := []grpc.DialOption{
		grpc.WithUserAgent(c.UserAgent.ValueString()),
		grpc.WithDefaultCallOptions(grpc.Header(&headerMD)),
		grpc.WithChainUnaryInterceptor(interceptors...),
		retryOptions,
	}

	opts := []options.Option{
		options.WithCredentials(credentialsV2),
		options.WithDiscoveryEndpoint(c.ProviderState.Endpoint.ValueString()),
		options.WithCustomDialOptions(grpcOptions...),
	}
	if c.ProviderState.Plaintext.ValueBool() {
		opts = append(opts, options.WithPlaintext())
	}
	if c.ProviderState.Insecure.ValueBool() {
		opts = append(opts, options.WithTLSConfig(&tls.Config{InsecureSkipVerify: c.ProviderState.Insecure.ValueBool()}))
	}
	if c.DiscoverEndpoints != nil {
		resolver, err := c.DiscoverEndpoints(ctx, c.ProviderState.Endpoint.ValueString(),
			c.ProviderState.Plaintext.ValueBool(), c.ProviderState.Insecure.ValueBool())
		if err != nil {
			diags.AddError("Failed to configure", fmt.Sprintf("failed to get endpointsResolver: %v", err))
			return diags
		}
		opts = append(opts, options.WithEndpointsResolver(resolver))
	}
	c.SDKv2, err = ycsdkv2.Build(ctx, opts...)
	if err != nil {
		diags.AddError("Failed to configure", err.Error())
		return diags
	}

	// diags.Append(c.initYcTool(ctx, terraformVersion, version.ProviderVersion)...)
	if diags.HasError() {
		return diags
	}

	return diags
}

func (c *Config) initYcTool(ctx context.Context, terraformVersion string, providerVersion string) diag.Diagnostics {
	const (
		toolName = "yc-terraform"
		tfUrl    = "https://www.terraform.io"
		// initializationSilenceEnv disables the call to the YC tool initialization
		// (version control) service. Useful in isolated environments without network
		// access to the service. Mirrors YC_CLI_INITIALIZATION_SILENCE in the yc CLI.
		initializationSilenceEnv = "YC_TERRAFORM_INITIALIZATION_SILENCE"
	)
	diags := diag.Diagnostics{}

	if os.Getenv(initializationSilenceEnv) == "true" {
		tflog.Debug(ctx, fmt.Sprintf("Skipping YC tool initialization: %s is set", initializationSilenceEnv))
		return diags
	}

	iamToken, err := c.GetIAMToken(ctx)
	if err != nil {
		diags.AddError("cannot get iam token", err.Error())
		return diags
	}

	userAgent := fmt.Sprintf("Terraform/%s (%s) terraform-provider-yc/%s (%s; %s)",
		terraformVersion,
		tfUrl,
		providerVersion,
		runtime.GOOS,
		runtime.GOARCH,
	)

	client, err := NewVersionControlClient(iamToken, userAgent)
	if err != nil {
		tflog.Error(ctx, fmt.Sprintf("failed to create version control client: %v", err))
		return nil
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	res, err := client.Init(ctx, &InitRequest{
		Version:  version.ProviderVersion,
		ToolName: toolName,
	})

	if err != nil {
		if st, ok := status.FromError(err); ok {
			switch st.Code() {
			case codes.DeadlineExceeded:
				diags.AddWarning(
					fmt.Sprintf(
						"Cannot connect to YC tool initialization service. "+
							"Network connectivity to the service is required for provider version control.\n",
					),
					"",
				)

				return diags
			case codes.FailedPrecondition:
				diags.AddError(
					fmt.Sprintf(
						"version v%s of the terraform-provider-yandex is blocked.\n"+
							"Please use another version: update your provider or downgrade.\n\n",
						version.ProviderVersion),
					"",
				)

				return diags
			default:
				tflog.Error(ctx, fmt.Sprintf("Cannot initialize provider via YCVC: %v", err))
				return nil
			}
		}

		tflog.Error(ctx, fmt.Sprintf("Cannot initialize provider via YCVC: %v", err))
		return nil
	}

	if res != nil && res.DeprecationWarning != nil {
		diags.AddWarning(
			fmt.Sprintf(
				"version v%s of the terraform-provider-yandex is deprecated and will soon no longer be in use.\n"+
					"Please use another version: update your provider or downgrade.\n",
				version.ProviderVersion),
			"",
		)
		return diags
	}

	return nil
}

func (c *Config) Credentials(ctx context.Context) (credentials.Credentials, error) {
	return Credentials(ctx, c.ProviderState)
}

// Credentials reads native provider settings without modifying the configuration.
func Credentials(ctx context.Context, state State) (credentials.Credentials, error) {
	if state.ServiceAccountKeyFileOrContent.ValueString() != "" {
		contents, _, err := pathOrContents(state.ServiceAccountKeyFileOrContent.ValueString())
		if err != nil {
			return nil, fmt.Errorf("Error loading Credentials: %s", err)
		}

		key, err := iamKeyV2FromJSONContent(contents)
		if err != nil {
			return nil, err
		}
		return credentials.ServiceAccountKey(key)
	}

	if state.Token.ValueString() != "" {
		if strings.HasPrefix(
			state.Token.ValueString(), "t1.",
		) && strings.Count(
			state.Token.ValueString(), ".",
		) == 2 {
			return credentials.IAMToken(state.Token.ValueString()), nil
		}
		return credentials.OAuthToken(state.Token.ValueString()), nil
	}

	if sa := credentials.InstanceServiceAccount(); checkServiceAccountAvailable(ctx, sa) {
		return sa, nil
	}

	return nil, fmt.Errorf("one of 'token' or 'service_account_key_file' should be specified;" +
		" if you are inside compute instance, you can attach service account to it in order to " +
		"authenticate via instance service account")
}

func (c *Config) GetIAMToken(ctx context.Context) (string, error) {
	if c.iamToken != nil && c.iamToken.IsValid() {
		return c.iamToken.Token, nil
	}

	resp, err := c.SDKv2.CreateIAMToken(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get IAM token: %w", err)
	}

	c.iamToken = &iamToken{
		Token:     resp.GetIamToken(),
		expiresAt: resp.GetExpiresAt(),
	}

	return c.iamToken.Token, nil
}

func iamKeyV2FromJSONContent(content string) (*iamkeyv2.Key, error) {
	key := &iamkeyv2.Key{}
	err := json.Unmarshal([]byte(content), key)
	if err != nil {
		return nil, fmt.Errorf("key unmarshal fail: %s", err)
	}
	return key, nil
}

func checkServiceAccountAvailable(ctx context.Context, sa credentials.NonExchangeableCredentials) bool {
	dialer := net.Dialer{Timeout: 50 * time.Millisecond}
	conn, err := dialer.Dial("tcp", net.JoinHostPort(credentials.InstanceMetadataAddr, "80"))
	if err != nil {
		return false
	}
	_ = conn.Close()
	_, err = sa.IAMToken(ctx)
	return err == nil
}

// copy of github.com/hashicorp/terraform-plugin-SDK/helper/pathorcontents.Read()
func pathOrContents(poc string) (string, bool, error) {
	if len(poc) == 0 {
		return poc, false, nil
	}

	path := poc
	if path[0] == '~' {
		var err error
		path, err = homedir.Expand(path)
		if err != nil {
			return path, true, err
		}
	}

	if _, err := os.Stat(path); err == nil {
		contents, err := ioutil.ReadFile(path)
		return string(contents), true, err
	}

	return poc, false, nil
}
