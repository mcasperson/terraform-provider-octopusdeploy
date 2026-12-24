package errors

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// NewErrorBodyHTTPClient returns a copy of client that gives every failed response a body.
//
// The Octopus client reads the failure from the body of the response. When there is no body it does not look at the
// status code either: a read answers an entity without any values, and a delete succeeds. Load balancers and proxies do
// answer like that, for instance with a 503 while Octopus restarts.
func NewErrorBodyHTTPClient(client *http.Client) *http.Client {
	result := *client
	result.Transport = errorBodyTransport{base: client.Transport}
	return &result
}

type errorBodyTransport struct {
	base http.RoundTripper
}

func (t errorBodyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}

	resp, err := base.RoundTrip(req)
	if err != nil || resp.StatusCode < http.StatusBadRequest || resp.ContentLength != 0 || req.Method == http.MethodHead {
		return resp, err
	}

	body, err := json.Marshal(map[string]string{
		"ErrorMessage": fmt.Sprintf("%s %s was answered with status %d (%s) and no further details.",
			req.Method, req.URL.Path, resp.StatusCode, http.StatusText(resp.StatusCode)),
	})
	if err != nil {
		return resp, nil
	}

	_ = resp.Body.Close()
	resp.Body = io.NopCloser(strings.NewReader(string(body)))
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Type", "application/json")
	resp.Header.Del("Content-Length")
	return resp, nil
}
