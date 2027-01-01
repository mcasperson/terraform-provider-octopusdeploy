package octopusdeploy_framework

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// startupDocumentCache answers the requests the provider makes to configure itself from memory. Every terraform command of
// a test step configures the provider again, which was most of the requests of a test run. Everything else goes to the
// server.
type startupDocumentCache struct {
	base   http.RoundTripper
	server *url.URL

	lock    sync.Mutex
	answers map[string]cachedAnswer
	// writes counts the requests that can change a document, so that an answer from before a write isn't kept after it.
	writes int
}

type cachedAnswer struct {
	response http.Response
	body     []byte
}

// startupDocuments are the paths to cache, below the address of the server.
var startupDocuments = []string{"/api/", "/api/spaces", "/api/configuration/feature-toggles"}

func cacheStartupDocuments(address string) error {
	server, err := url.Parse(address)
	if err != nil {
		return err
	}
	http.DefaultTransport = &startupDocumentCache{base: http.DefaultTransport, server: server, answers: map[string]cachedAnswer{}}
	return nil
}

func (c *startupDocumentCache) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Host != c.server.Host {
		return c.base.RoundTrip(request)
	}

	path := "/" + strings.TrimPrefix(strings.TrimPrefix(request.URL.Path, strings.TrimSuffix(c.server.Path, "/")), "/")
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		// Writes to a space don't change these documents. Forget them before the write and again after it, because a
		// request that runs at the same time can read either version.
		if !strings.HasPrefix(path, "/api/Spaces-") {
			c.forget()
			defer c.forget()
		}
		return c.base.RoundTrip(request)
	}

	cacheable := false
	for _, document := range startupDocuments {
		cacheable = cacheable || (request.Method == http.MethodGet && path == document && request.URL.RawQuery == "")
	}
	if !cacheable {
		return c.base.RoundTrip(request)
	}

	// The answer depends on who asks, and is compressed for a client that says it can decompress it itself.
	headers := request.Header
	key := strings.Join([]string{path, headers.Get("X-Octopus-ApiKey"), headers.Get("Authorization"), headers.Get("Accept-Encoding")}, "\n")
	c.lock.Lock()
	answer, found := c.answers[key]
	writes := c.writes
	c.lock.Unlock()
	if found {
		return answer.reply(request), nil
	}

	response, err := c.base.RoundTrip(request)
	if err != nil || response.StatusCode != http.StatusOK {
		return response, err
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		return nil, err
	}
	answer = cachedAnswer{response: *response, body: body}
	c.lock.Lock()
	if c.writes == writes {
		c.answers[key] = answer
	}
	c.lock.Unlock()
	return answer.reply(request), nil
}

func (c *startupDocumentCache) forget() {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.writes++
	clear(c.answers)
}

func (a cachedAnswer) reply(request *http.Request) *http.Response {
	response := a.response
	response.Header = a.response.Header.Clone()
	response.Body = io.NopCloser(bytes.NewReader(a.body))
	response.Request = request
	return &response
}

func TestStartupDocumentCache(t *testing.T) {
	requests := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests[r.Method+" "+r.URL.RequestURI()]++
		_, _ = io.WriteString(w, r.URL.Path+r.Header.Get("X-Octopus-ApiKey"))
	}))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	client := &http.Client{Transport: &startupDocumentCache{base: http.DefaultTransport, server: address, answers: map[string]cachedAnswer{}}}

	send := func(method, path, key string) string {
		request, err := http.NewRequest(method, server.URL+path, nil)
		require.NoError(t, err)
		request.Header.Set("X-Octopus-ApiKey", key)
		response, err := client.Do(request)
		require.NoError(t, err)
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		return string(body)
	}

	for range 3 {
		require.Equal(t, "/api/spacesA", send(http.MethodGet, "/api/spaces", "A"))
		require.Equal(t, "/api/spacesB", send(http.MethodGet, "/api/spaces", "B"))
		send(http.MethodGet, "/api/spaces?name=x", "A")
		send(http.MethodGet, "/api/Spaces-1/projects", "A")
	}
	require.Equal(t, map[string]int{"GET /api/spaces": 2, "GET /api/spaces?name=x": 3, "GET /api/Spaces-1/projects": 3}, requests)

	compressed, err := http.NewRequest(http.MethodGet, server.URL+"/api/spaces", nil)
	require.NoError(t, err)
	compressed.Header.Set("X-Octopus-ApiKey", "A")
	compressed.Header.Set("Accept-Encoding", "gzip")
	response, err := client.Do(compressed)
	require.NoError(t, err)
	response.Body.Close()
	require.Equal(t, 3, requests["GET /api/spaces"], "a compressed answer is a different one")

	send(http.MethodPost, "/api/Spaces-1/projects", "A")
	send(http.MethodGet, "/api/spaces", "A")
	require.Equal(t, 3, requests["GET /api/spaces"], "a write to a space keeps the documents")

	send(http.MethodPost, "/api/spaces", "A")
	send(http.MethodGet, "/api/spaces", "A")
	require.Equal(t, 4, requests["GET /api/spaces"], "a write to the server drops the documents")
}
