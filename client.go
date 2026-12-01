package deepl

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

// Version is the SDK version, reported in the User-Agent.
const Version = "1.0.1"

const (
	freeServerURL = "https://api-free.deepl.com"
	proServerURL  = "https://api.deepl.com"

	defaultMaxRetries = 5
	defaultTimeout    = 10 * time.Second
)

// Client is a DeepL API client. It is safe for concurrent use; create one with
// [New] and share it.
type Client struct {
	httpClient *http.Client
	serverURL  string
	authKey    authKey
	userAgent  string
	headers    map[string]string
	maxRetries int
	timeout    time.Duration

	// Test seams; production uses real time and the B4 initial backoff.
	sleep          func(context.Context, time.Duration) error
	backoffInitial time.Duration
	jitter         func() float64 // nil: math/rand
	now            func() time.Time
}

// Option configures a [Client]. Pass options to [New].
type Option func(*clientConfig) error

type clientConfig struct {
	serverURL          string
	headers            map[string]string
	maxRetries         int
	timeout            time.Duration
	proxy              string
	sendPlatformInfo   bool
	appName            string
	appVersion         string
	httpClient         *http.Client
	insecureSkipVerify bool
}

// WithServerURL overrides the API server URL, for example to use a mock server
// or a regional endpoint. It must be an absolute http or https URL with a host;
// a path prefix is kept.
func WithServerURL(rawURL string) Option {
	return func(c *clientConfig) error {
		c.serverURL = rawURL
		return nil
	}
}

// WithHeaders adds HTTP headers to every DeepL API request. On a clash with a
// header the SDK sets, the caller's value wins, Authorization and User-Agent
// included; Content-Type, Content-Length, Transfer-Encoding and Host keep the
// SDK's value.
func WithHeaders(headers map[string]string) Option {
	return func(c *clientConfig) error {
		c.headers = make(map[string]string, len(headers))
		for k, v := range headers {
			c.headers[k] = v
		}
		return nil
	}
}

// WithMaxRetries sets the number of retries after the first attempt (default 5,
// so up to 6 attempts). 0 disables retries.
func WithMaxRetries(n int) Option {
	return func(c *clientConfig) error {
		if n < 0 {
			return newArgumentError("max retries must not be negative")
		}
		c.maxRetries = n
		return nil
	}
}

// WithTimeout sets the timeout of each attempt (default 10 s). The effective
// timeout is the larger of this value and the time until the next retry would
// start. For a streamed download it covers the time until the response headers
// arrive, not the body copy.
func WithTimeout(d time.Duration) Option {
	return func(c *clientConfig) error {
		if d <= 0 {
			return newArgumentError("timeout must be positive")
		}
		c.timeout = d
		return nil
	}
}

// WithProxy routes requests through an HTTP or HTTPS proxy, given as an
// absolute URL with a host. Without it, the standard proxy environment variables
// (HTTPS_PROXY, NO_PROXY) apply.
func WithProxy(rawURL string) Option {
	return func(c *clientConfig) error {
		c.proxy = rawURL
		return nil
	}
}

// WithSendPlatformInfo controls whether the User-Agent includes the operating
// system and Go version. Defaults to true.
func WithSendPlatformInfo(send bool) Option {
	return func(c *clientConfig) error {
		c.sendPlatformInfo = send
		return nil
	}
}

// WithAppInfo identifies the integrating application in the User-Agent as
// "<appName>/<appVersion>".
func WithAppInfo(appName, appVersion string) Option {
	return func(c *clientConfig) error {
		c.appName = appName
		c.appVersion = appVersion
		return nil
	}
}

// WithHTTPClient supplies the [*http.Client] used for requests. Retries and
// [WithTimeout] still apply; [WithInsecureSkipVerify] and the SDK's proxy handling
// do not ([WithProxy] is only validated).
func WithHTTPClient(hc *http.Client) Option {
	return func(c *clientConfig) error {
		if hc == nil {
			return newArgumentError("HTTP client must not be nil")
		}
		c.httpClient = hc
		return nil
	}
}

// WithInsecureSkipVerify disables TLS certificate verification. Only for testing
// against a server with a self-signed certificate, never in production.
func WithInsecureSkipVerify(skip bool) Option {
	return func(c *clientConfig) error {
		c.insecureSkipVerify = skip
		return nil
	}
}

// IsFreeAccountAuthKey reports whether authKey is a DeepL API Free key (it ends
// with ":fx").
func IsFreeAccountAuthKey(authKey string) bool {
	return strings.HasSuffix(strings.TrimSpace(authKey), ":fx")
}

// New constructs a [Client]. Without [WithServerURL], a Free key (see
// [IsFreeAccountAuthKey]) selects https://api-free.deepl.com and any other key
// https://api.deepl.com. It returns an [*ArgumentError] for an empty auth key,
// an invalid server or proxy URL, or an invalid option value.
func New(rawAuthKey string, opts ...Option) (*Client, error) {
	return newClient(rawAuthKey, "auth key", func(key string) string {
		if IsFreeAccountAuthKey(key) {
			return freeServerURL
		}
		return proServerURL
	}, opts)
}

// newClient builds a client; defaultServer picks the server URL from the
// trimmed key when [WithServerURL] is not given. keyName names the key in errors.
func newClient(rawKey, keyName string, defaultServer func(key string) string, opts []Option) (*Client, error) {
	key := strings.TrimSpace(rawKey)
	if key == "" {
		return nil, newArgumentError(keyName + " must not be empty")
	}
	cfg := clientConfig{maxRetries: defaultMaxRetries, timeout: defaultTimeout, sendPlatformInfo: true}
	for _, opt := range opts {
		if err := opt(&cfg); err != nil {
			return nil, err
		}
	}

	serverURL := cfg.serverURL
	if serverURL == "" {
		serverURL = defaultServer(key)
	} else if _, err := parseAbsoluteURL(serverURL, "server URL"); err != nil {
		return nil, err
	}

	httpClient, err := buildHTTPClient(&cfg)
	if err != nil {
		return nil, err
	}

	return &Client{
		httpClient:     httpClient,
		serverURL:      strings.TrimRight(serverURL, "/"),
		authKey:        authKey{raw: key},
		userAgent:      userAgent(cfg.sendPlatformInfo, cfg.appName, cfg.appVersion),
		headers:        cfg.headers,
		maxRetries:     cfg.maxRetries,
		timeout:        cfg.timeout,
		sleep:          realSleep,
		backoffInitial: backoffInitial,
		now:            time.Now,
	}, nil
}

// parseAbsoluteURL accepts an absolute http or https URL with a host.
func parseAbsoluteURL(raw, what string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, newArgumentError("invalid " + what + ": " + err.Error())
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, newArgumentError(what + " must be an absolute http or https URL with a host")
	}
	return u, nil
}

func buildHTTPClient(cfg *clientConfig) (*http.Client, error) {
	var proxyURL *url.URL
	if cfg.proxy != "" {
		u, err := parseAbsoluteURL(cfg.proxy, "proxy URL")
		if err != nil {
			return nil, err
		}
		proxyURL = u
	}
	if cfg.httpClient != nil {
		return cfg.httpClient, nil
	}
	// Clone the default transport to keep its dial and TLS handshake timeouts.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.OnProxyConnectResponse = onProxyConnectResponse
	if proxyURL != nil {
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	if cfg.insecureSkipVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // documented opt-in for testing
	}
	return &http.Client{Transport: transport}, nil
}

// userAgent builds the B3 User-Agent.
func userAgent(sendPlatformInfo bool, appName, appVersion string) string {
	ua := "deepl-go/" + Version
	if sendPlatformInfo {
		ua += " (" + runtime.GOOS + ") go/" + strings.TrimPrefix(runtime.Version(), "go")
	}
	if appName != "" || appVersion != "" {
		ua += " " + appName + "/" + appVersion
	}
	return ua
}

// realSleep waits for d, returning the context error if ctx ends first.
func realSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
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
