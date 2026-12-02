package deepl

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ClientOption configures a [Client] or an [AdminClient]. Pass options to [New]
// or [NewAdminClient]. [WithHeaders], [WithMaxRetries] and [WithRequestTimeout] are also
// [RequestOption] values; the others apply to the client only. Only this
// package defines options.
type ClientOption interface {
	applyClient(*clientConfig) error
}

// RequestOption configures a single call. Pass options after the arguments of
// any network method. [WithHeaders], [WithMaxRetries] and [WithRequestTimeout] override
// the client's values for the call; [WithExtraBodyParameters] applies to calls
// only. Only this package defines options.
type RequestOption interface {
	applyRequest(*requestConfig) error
}

// Option is accepted both by [New] and by every method: it sets a default on
// the client and overrides it for one call. A []Option cannot be passed to New
// or to a method, because Go does not convert slices of interfaces: declare a
// []ClientOption or a []RequestOption instead.
type Option interface {
	ClientOption
	RequestOption
}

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

// requestConfig is the resolved configuration of one call: the client's values
// with the call's options applied.
type requestConfig struct {
	headers    map[string]string
	timeout    time.Duration
	maxRetries int
	extraBody  map[string]any
	// extraUsed is set once a request body took extraBody.
	extraUsed bool
}

type clientOptionFunc func(*clientConfig) error

func (f clientOptionFunc) applyClient(c *clientConfig) error { return f(c) }

type requestOptionFunc func(*requestConfig) error

func (f requestOptionFunc) applyRequest(r *requestConfig) error { return f(r) }

type bothOption struct {
	client  func(*clientConfig) error
	request func(*requestConfig) error
}

func (o bothOption) applyClient(c *clientConfig) error   { return o.client(c) }
func (o bothOption) applyRequest(r *requestConfig) error { return o.request(r) }

// newRequestConfig resolves the client's defaults and reqOpts into the
// configuration of one call.
func (c *Client) newRequestConfig(reqOpts []RequestOption) (*requestConfig, error) {
	rc := &requestConfig{headers: c.headers, timeout: c.timeout, maxRetries: c.maxRetries}
	for _, o := range reqOpts {
		if o == nil {
			continue
		}
		if err := o.applyRequest(rc); err != nil {
			return nil, err
		}
	}
	return rc, nil
}

// jsonBody marshals body with the call's extra body parameters merged in.
func (rc *requestConfig) jsonBody(body any) ([]byte, error) {
	rc.extraUsed = true
	return encodeJSONBody(body, rc.extraBody)
}

// formFields applies the call's extra body parameters to a form or multipart
// body.
func (rc *requestConfig) formFields(fields []formField) []formField {
	rc.extraUsed = true
	return mergeFormFields(fields, rc.extraBody)
}

// checkExtraUsed rejects extra body parameters that no request body took, so a
// call without a body (a GET, a DELETE, a storage transfer) never ignores them.
func (rc *requestConfig) checkExtraUsed() error {
	if len(rc.extraBody) > 0 && !rc.extraUsed {
		return newArgumentError("WithExtraBodyParameters has no request body to add to in this call")
	}
	return nil
}

// withoutExtra returns the config for the follow-up requests of a composite
// method: the extra body parameters belong to the request that creates the
// resource only.
func (rc *requestConfig) withoutExtra() *requestConfig {
	cp := *rc
	cp.extraBody = nil
	cp.extraUsed = false
	return &cp
}

func checkMaxRetries(n int) error {
	if n < 0 {
		return newArgumentError("max retries must not be negative")
	}
	return nil
}

func checkTimeout(d time.Duration) error {
	if d <= 0 {
		return newArgumentError("timeout must be positive")
	}
	return nil
}

// WithServerURL overrides the API server URL, for example to use a mock server
// or a regional endpoint. It must be an absolute http or https URL with a host;
// a path prefix is kept. A query, a fragment or user information is an
// [*ArgumentError].
func WithServerURL(rawURL string) ClientOption {
	return clientOptionFunc(func(c *clientConfig) error {
		c.serverURL = rawURL
		return nil
	})
}

// WithHeaders adds HTTP headers to DeepL API requests: to every request of a
// client, merged with those of earlier options, or to one call, where they are
// merged over the client's headers. On a
// clash with a header the SDK sets, the caller's value wins, Authorization and
// User-Agent included; Content-Type, Content-Length, Transfer-Encoding and Host
// keep the SDK's value. A header name that is not an HTTP token, or a value
// with a control character other than tab, is an [*ArgumentError].
func WithHeaders(headers map[string]string) Option {
	return bothOption{
		client: func(c *clientConfig) error {
			if err := checkHeaders(headers); err != nil {
				return err
			}
			c.headers = mergeHeaders(c.headers, headers)
			return nil
		},
		request: func(r *requestConfig) error {
			if err := checkHeaders(headers); err != nil {
				return err
			}
			r.headers = mergeHeaders(r.headers, headers)
			return nil
		},
	}
}

// checkHeaders rejects a header name that is not an HTTP token and a value with
// a control character other than tab, as net/http does: such a request could
// never be sent. The message leaves out the value, which may be a secret.
func checkHeaders(headers map[string]string) error {
	for k, v := range headers {
		if k == "" || strings.IndexFunc(k, func(r rune) bool { return !isTokenRune(r) }) >= 0 {
			return newArgumentError("invalid header name " + strconv.Quote(k))
		}
		for i := 0; i < len(v); i++ {
			if b := v[i]; (b < ' ' && b != '\t') || b == 0x7f {
				return newArgumentError("header " + strconv.Quote(k) + " has an invalid value: control character")
			}
		}
	}
	return nil
}

// isTokenRune reports an RFC 7230 token character.
func isTokenRune(r rune) bool {
	if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
		return true
	}
	return r < 0x80 && strings.ContainsRune("!#$%&'*+-.^_`|~", r)
}

// mergeHeaders returns a copy of base with over added; a key that differs only
// in case replaces the one in base.
func mergeHeaders(base, over map[string]string) map[string]string {
	out := make(map[string]string, len(base)+len(over))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		for existing := range out {
			if http.CanonicalHeaderKey(existing) == http.CanonicalHeaderKey(k) {
				delete(out, existing)
			}
		}
		out[k] = v
	}
	return out
}

// WithMaxRetries sets the number of retries after the first attempt (default 5,
// so up to 6 attempts), for a client or for one call. 0 disables retries.
func WithMaxRetries(n int) Option {
	return bothOption{
		client: func(c *clientConfig) error {
			if err := checkMaxRetries(n); err != nil {
				return err
			}
			c.maxRetries = n
			return nil
		},
		request: func(r *requestConfig) error {
			if err := checkMaxRetries(n); err != nil {
				return err
			}
			r.maxRetries = n
			return nil
		},
	}
}

// WithRequestTimeout sets the timeout of each attempt of a request (default
// 10 s), for a client or for one call. It bounds one attempt, not the whole
// call: the context bounds the whole call, with all retries and waits. While
// retries remain, an attempt may run until its backoff wait ends, so the
// timeout is never shorter than that wait. An attempt that times out is retried
// like any connection failure, so a translate or write request that timed out
// is sent again and may be billed again.
//
// For a streamed download, the timeout is an idle timeout: it covers the wait
// for the response headers and every wait for more body data, not the whole
// copy. An attempt that times out matches [ErrConnection] and
// [context.DeadlineExceeded], never [context.Canceled].
func WithRequestTimeout(d time.Duration) Option {
	return bothOption{
		client: func(c *clientConfig) error {
			if err := checkTimeout(d); err != nil {
				return err
			}
			c.timeout = d
			return nil
		},
		request: func(r *requestConfig) error {
			if err := checkTimeout(d); err != nil {
				return err
			}
			r.timeout = d
			return nil
		},
	}
}

// WithExtraBodyParameters adds fields to the request body of one call. They are
// added last and replace SDK fields with the same key. In a JSON body a
// nil value is sent as null; in a form or multipart body it removes the field.
// A call that sends no request body returns an [*ArgumentError].
func WithExtraBodyParameters(params map[string]any) RequestOption {
	return requestOptionFunc(func(r *requestConfig) error {
		if len(params) == 0 {
			return nil
		}
		extra := make(map[string]any, len(r.extraBody)+len(params))
		for k, v := range r.extraBody {
			extra[k] = v
		}
		for k, v := range params {
			extra[k] = v
		}
		r.extraBody = extra
		return nil
	})
}

// WithProxy routes requests through an HTTP or HTTPS proxy, given as an
// absolute URL with a host. Without it, the standard proxy environment variables
// (HTTPS_PROXY, NO_PROXY) apply. It cannot be combined with [WithHTTPClient].
func WithProxy(rawURL string) ClientOption {
	return clientOptionFunc(func(c *clientConfig) error {
		c.proxy = rawURL
		return nil
	})
}

// WithSendPlatformInfo controls whether the User-Agent includes the operating
// system and Go version. Defaults to true.
func WithSendPlatformInfo(send bool) ClientOption {
	return clientOptionFunc(func(c *clientConfig) error {
		c.sendPlatformInfo = send
		return nil
	})
}

// WithAppInfo identifies the integrating application in the User-Agent as
// "<appName>/<appVersion>".
func WithAppInfo(appName, appVersion string) ClientOption {
	return clientOptionFunc(func(c *clientConfig) error {
		c.appName = appName
		c.appVersion = appVersion
		return nil
	})
}

// WithHTTPClient supplies the [*http.Client] used for requests. Retries and
// [WithRequestTimeout] still apply. The SDK's own proxy and TLS handling does not, so
// combining it with [WithProxy] or [WithInsecureSkipVerify] returns an
// [*ArgumentError].
func WithHTTPClient(hc *http.Client) ClientOption {
	return clientOptionFunc(func(c *clientConfig) error {
		if hc == nil {
			return newArgumentError("HTTP client must not be nil")
		}
		c.httpClient = hc
		return nil
	})
}

// WithInsecureSkipVerify disables TLS certificate verification. Only for testing
// against a server with a self-signed certificate, never in production.
func WithInsecureSkipVerify(skip bool) ClientOption {
	return clientOptionFunc(func(c *clientConfig) error {
		c.insecureSkipVerify = skip
		return nil
	})
}
