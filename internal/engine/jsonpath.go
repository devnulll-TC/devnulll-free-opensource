package engine

import (
	"encoding/json"
	"strconv"
	"strings"
)

// ExtractJSON parses body as JSON and pulls each dotted path in saveTo into the
// returned map under its variable name (e.g. {"data.id": "order"} -> {"order": …}).
// Non-JSON bodies, empty saveTo and missing paths yield an empty/partial map — it
// never errors. Shared by the HTTP-request block (response) and the webhook
// trigger (incoming body) so JSON-path mapping behaves identically.
func ExtractJSON(body []byte, saveTo map[string]string) map[string]string {
	out := map[string]string{}
	if len(saveTo) == 0 || len(body) == 0 {
		return out
	}
	var parsed any
	if json.Unmarshal(body, &parsed) != nil {
		return out
	}
	for path, name := range saveTo {
		if v, ok := jsonGet(parsed, path); ok {
			out[name] = v
		}
	}
	return out
}

// jsonGet walks a dotted path (e.g. "data.id") through decoded JSON.
func jsonGet(v any, path string) (string, bool) {
	cur := v
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return "", false
		}
		cur, ok = m[part]
		if !ok {
			return "", false
		}
	}
	switch x := cur.(type) {
	case string:
		return x, true
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	case bool:
		return strconv.FormatBool(x), true
	case nil:
		return "", true
	default:
		b, _ := json.Marshal(x)
		return string(b), true
	}
}
