package deepl

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

// Version is the SDK version, reported in the User-Agent.
const Version = "2.0.0"

const (
	freeServerURL = "https://api-free.deepl.com"
	proServerURL  = "https://api.deepl.com"

	defaultMaxRetries = 5
	defaultTimeout    = 10 * time.Second
)

// Client is a DeepL API client. It is safe for concurrent use; create one with
// [New] and share it. The zero Client is not usable.
type Client struct {
	httpClient *http.Client
	serverURL  string
	authKey    authKey
	userAgent  string
	headers    map[string]string
	maxRetries int
	timeout    time.Duration

	// Test seams; production uses real time and the initial backoff.
	sleep          func(context.Context, time.Duration) error
	backoffInitial time.Duration
	jitter         func() float64 // nil: math/rand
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
func New(authKey string, opts ...ClientOption) (*Client, error) {
	return newClient(authKey, "auth key", func(key string) string {
		if IsFreeAccountAuthKey(key) {
			return freeServerURL
		}
		return proServerURL
	}, opts)
}

// newClient builds a client; defaultServer picks the server URL from the
// trimmed key when [WithServerURL] is not given. keyName names the key in errors.
func newClient(rawKey, keyName string, defaultServer func(key string) string, opts []ClientOption) (*Client, error) {
	key := strings.TrimSpace(rawKey)
	if key == "" {
		return nil, newArgumentError(keyName + " must not be empty")
	}
	cfg := clientConfig{maxRetries: defaultMaxRetries, timeout: defaultTimeout, sendPlatformInfo: true}
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt.applyClient(&cfg); err != nil {
			return nil, err
		}
	}

	serverURL := cfg.serverURL
	if serverURL == "" {
		serverURL = defaultServer(key)
	} else if u, err := parseAbsoluteURL(serverURL, "server URL"); err != nil {
		return nil, err
	} else if u.User != nil || strings.ContainsAny(serverURL, "?#") {
		return nil, newArgumentError("server URL must not have a query, a fragment or user information")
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

// defaultTransport clones http.DefaultTransport to keep its dial and TLS
// handshake timeouts. When the program replaced it with another RoundTripper, it
// builds a transport with net/http's defaults.
func defaultTransport() *http.Transport {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		return t.Clone()
	}
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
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
		if cfg.proxy != "" {
			return nil, newArgumentError("WithHTTPClient cannot be combined with WithProxy: set the proxy on the HTTP client's transport")
		}
		if cfg.insecureSkipVerify {
			return nil, newArgumentError("WithHTTPClient cannot be combined with WithInsecureSkipVerify: set TLS options on the HTTP client's transport")
		}
		return cfg.httpClient, nil
	}
	transport := defaultTransport()
	transport.OnProxyConnectResponse = onProxyConnectResponse
	if proxyURL != nil {
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	if cfg.insecureSkipVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // documented opt-in for testing
	}
	return &http.Client{Transport: transport}, nil
}

// userAgent builds the User-Agent.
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
