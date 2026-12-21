package retry

import (
	"strconv"
	"time"

	"google.golang.org/grpc/codes"
)

type RetryConfig struct {
	mc              map[nameConfig]*methodConfig
	retryThrottling *retryThrottling
}

type RetryOption func(c *RetryConfig)

type grpcRetryPolicy struct {
	MethodConfig    []*methodConfig `json:"methodConfig"`
	RetryThrottling retryThrottling `json:"retryThrottling"`
}

type methodConfig struct {
	NameConfig   []nameConfig `json:"name"`
	RetryPolicy  retryPolicy  `json:"retryPolicy"`
	WaitForReady bool         `json:"waitForReady"`
}

type nameConfig struct {
	Service string `json:"service,omitempty"`
	Method  string `json:"method,omitempty"`
}

type retryPolicy struct {
	MaxAttempts          int      `json:"maxAttempts"`
	InitialBackoff       Duration `json:"initialBackoff"`
	MaxBackoff           Duration `json:"maxBackoff"`
	BackoffMultiplier    float64  `json:"backoffMultiplier"`
	RetryableStatusCodes []string `json:"retryableStatusCodes"`
}

type retryThrottling struct {
	MaxTokens  int     `json:"maxTokens"`
	TokenRatio float64 `json:"tokenRatio"`
}

type GRPCKeepAliveConfig struct {
	Time                time.Duration `yaml:"time" validate:"required"`
	Timeout             time.Duration `yaml:"timeout" validate:"required"`
	PermitWithoutStream bool          `yaml:"permit_without_stream"`
}

// ThrottlingMode provides the mode SDK will retry request.
type ThrottlingMode string

const (
	// ThrottlingModePersistent model provides retry attempts and budget for persistent environments.
	// This mode is suitable when you use SDK in your server application, or any long-lived applications.
	ThrottlingModePersistent ThrottlingMode = "persistent"

	// ThrottlingModeTemporary model provides retry attempts and budget for temporary environments.
	// This mode is suitable when you use SDK in some CI scripts, or any short-lived applications.
	ThrottlingModeTemporary ThrottlingMode = "temporary"
)

func parseThrottlingMode(v string) ThrottlingMode {
	switch v {
	case "persistent":
		return ThrottlingModePersistent
	case "temporary":
		return ThrottlingModeTemporary
	default:
		return ThrottlingModeTemporary
	}
}

func DefaultRetryConfig() *RetryConfig {
	return defaultRetryConfig()
}

func DefaultNameConfig() nameConfig {
	return nameConfig{}
}

func NewNameConfig(service, method string) nameConfig {
	return nameConfig{
		Service: service,
		Method:  method,
	}
}

func WithDefaultRetryConfig() RetryOption {
	return func(c *RetryConfig) {
		if c != nil {
			*c = *defaultRetryConfig()
		}
	}
}

func configure(change func(*RetryConfig)) RetryOption {
	return func(c *RetryConfig) {
		if c == nil {
			return
		}
		if c.mc == nil {
			*c = *defaultRetryConfig()
		}
		change(c)
	}
}

func (c *RetryConfig) policy(name nameConfig) *retryPolicy {
	if _, ok := c.mc[name]; !ok {
		c.mc[name] = defaultMethodConfig()
		c.mc[name].NameConfig = []nameConfig{name}
	}
	return &c.mc[name].RetryPolicy
}

func WithRetries(nm nameConfig, n int) RetryOption {
	return configure(func(c *RetryConfig) {
		c.policy(nm).MaxAttempts = n
	})
}

func WithRetryableStatusCodes(nm nameConfig, codes ...codes.Code) RetryOption {
	return configure(func(c *RetryConfig) {
		names := make([]string, len(codes))
		for i, code := range codes {
			names[i] = canonicalString(code)
		}
		c.policy(nm).RetryableStatusCodes = names
	})
}

func WithThrottlingMode(mode ThrottlingMode) RetryOption {
	return configure(func(c *RetryConfig) {
		c.retryThrottling = defaultRetryThrottling(parseThrottlingMode(string(mode)))
	})
}

func canonicalString(c codes.Code) string {
	switch c {
	case codes.OK:
		return "OK"
	case codes.Canceled:
		return "CANCELLED"
	case codes.Unknown:
		return "UNKNOWN"
	case codes.InvalidArgument:
		return "INVALID_ARGUMENT"
	case codes.DeadlineExceeded:
		return "DEADLINE_EXCEEDED"
	case codes.NotFound:
		return "NOT_FOUND"
	case codes.AlreadyExists:
		return "ALREADY_EXISTS"
	case codes.PermissionDenied:
		return "PERMISSION_DENIED"
	case codes.ResourceExhausted:
		return "RESOURCE_EXHAUSTED"
	case codes.FailedPrecondition:
		return "FAILED_PRECONDITION"
	case codes.Aborted:
		return "ABORTED"
	case codes.OutOfRange:
		return "OUT_OF_RANGE"
	case codes.Unimplemented:
		return "UNIMPLEMENTED"
	case codes.Internal:
		return "INTERNAL"
	case codes.Unavailable:
		return "UNAVAILABLE"
	case codes.DataLoss:
		return "DATA_LOSS"
	case codes.Unauthenticated:
		return "UNAUTHENTICATED"
	default:
		return "CODE(" + strconv.FormatInt(int64(c), 10) + ")"
	}
}
