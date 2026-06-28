package deepl

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"time"
)

// Version is the SDK version, reported in the default User-Agent.
const Version = "0.0.1"

const (
	freeAPIURL = "https://api-free.deepl.com"
	proAPIURL  = "https://api.deepl.com"
)

// Client is a DeepL API client. It is safe for concurrent use; create one with
// [New] and share it.
type Client struct {
	httpClient *http.Client
	baseURL    string
	authKey    authKey
	userAgent  string
	policy     retryPolicy

	// sleep and clock are seams swapped out in tests; production uses real time.
	sleep func(context.Context, time.Duration) error
	clock func() time.Time
}

// Option configures a [Client]. Pass options to [New].
type Option func(*clientConfig) error

type clientConfig struct {
	baseURL            string
	httpClient         *http.Client
	timeout            time.Duration
	proxy              string
	userAgent          string
	sendPlatformInfo   bool
	insecureSkipVerify bool
}

// WithBaseURL overrides the API base URL — used to point the client at a mock or
// on-prem server. A non-https URL to a non-loopback host is rejected by [New].
func WithBaseURL(rawURL string) Option {
	return func(c *clientConfig) error {
		c.baseURL = rawURL
		return nil
	}
}

// WithHTTPClient supplies a custom [*http.Client] (the advanced escape hatch for
// transport tuning). When set, [WithTimeout], [WithProxy], and
// [WithInsecureSkipVerify] are ignored.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *clientConfig) error {
		if hc == nil {
			return newConfigError("WithHTTPClient: client must not be nil")
		}
		c.httpClient = hc
		return nil
	}
}

// WithTimeout sets a per-request timeout on the default HTTP client.
func WithTimeout(d time.Duration) Option {
	return func(c *clientConfig) error {
		c.timeout = d
		return nil
	}
}

// WithProxy routes requests through an HTTP/HTTPS proxy.
func WithProxy(rawURL string) Option {
	return func(c *clientConfig) error {
		c.proxy = rawURL
		return nil
	}
}

// WithUserAgent overrides the User-Agent header entirely (suppressing the
// default token and platform info).
func WithUserAgent(ua string) Option {
	return func(c *clientConfig) error {
		c.userAgent = ua
		return nil
	}
}

// WithSendPlatformInfo controls whether the default User-Agent appends platform
// info (OS and architecture). Defaults to true. Ignored when [WithUserAgent] is
// set.
func WithSendPlatformInfo(send bool) Option {
	return func(c *clientConfig) error {
		c.sendPlatformInfo = send
		return nil
	}
}

// WithInsecureSkipVerify disables TLS certificate verification. DANGEROUS — only
// for testing against a server with a self-signed certificate, never in
// production. Enabling it emits a runtime warning to stderr.
func WithInsecureSkipVerify(skip bool) Option {
	return func(c *clientConfig) error {
		c.insecureSkipVerify = skip
		return nil
	}
}

// New constructs a [Client], auto-detecting the Free vs Pro endpoint from the
// auth key (a ":fx" suffix denotes a Free-tier key). With no options it is the
// zero-config constructor; options cover base URL, timeout, proxy, TLS, and
// User-Agent. It returns a [*ConfigError] for invalid configuration (e.g. a
// non-https base URL to a remote host, or a malformed proxy URL).
func New(authKeyStr string, opts ...Option) (*Client, error) {
	key := newAuthKey(authKeyStr)
	cfg := clientConfig{sendPlatformInfo: true}
	for _, opt := range opts {
		if err := opt(&cfg); err != nil {
			return nil, err
		}
	}

	baseURL := cfg.baseURL
	if baseURL == "" {
		if key.isFree() {
			baseURL = freeAPIURL
		} else {
			baseURL = proAPIURL
		}
	}
	if err := validateBaseURL(baseURL); err != nil {
		return nil, err
	}

	httpClient, err := buildHTTPClient(&cfg)
	if err != nil {
		return nil, err
	}

	userAgent := cfg.userAgent
	if userAgent == "" {
		userAgent = defaultUserAgent(cfg.sendPlatformInfo)
	}

	return &Client{
		httpClient: httpClient,
		baseURL:    baseURL,
		authKey:    key,
		userAgent:  userAgent,
		policy:     defaultRetryPolicy(),
		sleep:      realSleep,
		clock:      time.Now,
	}, nil
}

func buildHTTPClient(cfg *clientConfig) (*http.Client, error) {
	if cfg.httpClient != nil {
		return cfg.httpClient, nil
	}
	transport := &http.Transport{}
	if cfg.proxy != "" {
		proxyURL, err := url.Parse(cfg.proxy)
		if err != nil {
			return nil, newConfigError("invalid proxy URL: " + err.Error())
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	if cfg.insecureSkipVerify {
		fmt.Fprintln(os.Stderr, "deepl: WARNING: TLS certificate verification is DISABLED "+
			"(WithInsecureSkipVerify) — this defeats MITM protection; use only for local testing")
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // documented dangerous opt-in
	}
	return &http.Client{Timeout: cfg.timeout, Transport: transport}, nil
}

func defaultUserAgent(sendPlatformInfo bool) string {
	base := "deepl-go/" + Version
	if sendPlatformInfo {
		return base + " (" + runtime.GOOS + "; " + runtime.GOARCH + ")"
	}
	return base
}

// realSleep waits for d, returning early with the context error if the context
// is cancelled first.
func realSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
