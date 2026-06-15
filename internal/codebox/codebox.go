// Package codebox runs user "code" blocks in a sandboxed JavaScript VM (goja,
// pure Go). The VM has no IO, no require/module system and no host bindings
// beyond the two objects we inject — so a block can only transform variables,
// never touch the filesystem, network or process. Network access stays behind
// the http_request node. A timeout (via VM interrupt) bounds runaway scripts.
package codebox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dop251/goja"
)

// DefaultTimeout bounds a single code block. Generous for local (Free) use;
// production multi-tenant execution will tighten this (and add memory caps).
const DefaultTimeout = time.Second

var errTimeout = errors.New("code: execution timed out")

// Run executes src as a JS function body. The script reads/writes the injected
// `vars` object (mirrored back into the vars map) and reads `user`; its
// `return` value becomes the boolean outcome. vars is mutated in place.
func Run(ctx context.Context, src string, vars, user map[string]string, timeout time.Duration) (bool, error) {
	vm := goja.New()

	jsVars := vm.NewObject()
	for k, v := range vars {
		_ = jsVars.Set(k, v)
	}
	jsUser := vm.NewObject()
	for k, v := range user {
		_ = jsUser.Set(k, v)
	}
	_ = vm.Set("vars", jsVars)
	_ = vm.Set("user", jsUser)

	// Interrupt the VM on timeout or context cancellation.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			vm.Interrupt(ctx.Err())
		case <-time.After(timeout):
			vm.Interrupt(errTimeout)
		case <-done:
		}
	}()

	// Wrap in a function so `return` is valid and locals don't leak to global.
	res, err := vm.RunString("(function(){\n" + src + "\n})()")
	if err != nil {
		var ie *goja.InterruptedError
		if errors.As(err, &ie) {
			return false, errTimeout
		}
		return false, fmt.Errorf("code: %w", err)
	}

	// Mirror the (possibly mutated) vars object back into the Go map.
	for _, k := range jsVars.Keys() {
		vars[k] = stringify(jsVars.Get(k))
	}
	return res.ToBoolean(), nil
}

// stringify renders a JS value as the string we persist; null/undefined → "".
func stringify(v goja.Value) string {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return ""
	}
	return v.String()
}
