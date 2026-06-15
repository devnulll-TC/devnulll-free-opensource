package transport

import (
	"context"
	"io"
	"net/http"
	"strings"

	"devnulll/internal/engine"
)

// DoHTTP performs an http_request node: issues the request and extracts SaveTo
// variables via dotted JSON paths from the response. ok reports a 2xx status.
// Shared by all transports so behaviour is identical online and in the sandbox.
// The JSON-path mapping itself lives in engine.ExtractJSON (also used by the
// webhook trigger), so both behave identically.
func DoHTTP(ctx context.Context, client *http.Client, req engine.HTTPRequestData) (bool, map[string]string, error) {
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}
	var body io.Reader
	if req.Body != "" {
		body = strings.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, req.URL, body)
	if err != nil {
		return false, nil, err
	}
	for k, v := range req.Headers {
		httpReq.Header.Set(k, v)
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return false, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	ok := resp.StatusCode >= 200 && resp.StatusCode < 300
	return ok, engine.ExtractJSON(raw, req.SaveTo), nil
}
