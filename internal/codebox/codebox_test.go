package codebox

import (
	"context"
	"testing"
	"time"
)

func run(t *testing.T, src string, vars map[string]string) (bool, error) {
	t.Helper()
	if vars == nil {
		vars = map[string]string{}
	}
	return Run(context.Background(), src, vars, map[string]string{}, DefaultTimeout)
}

func TestReadWriteVarsAndReturn(t *testing.T) {
	vars := map[string]string{"cart_total": "1500"}
	ok, err := run(t, `
		let total = Number(vars.cart_total || 0);
		if (total > 1000) {
			vars.discount = Math.round(total * 0.1);
			vars.final = total - vars.discount;
			return true;
		}
		return false;
	`, vars)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected true outcome")
	}
	if vars["discount"] != "150" || vars["final"] != "1350" {
		t.Fatalf("vars mirrored wrong: %+v", vars)
	}
}

func TestUserIsReadable(t *testing.T) {
	vars := map[string]string{}
	ok, err := Run(context.Background(), `vars.greeting = "Hi " + user.first_name; return true`,
		vars, map[string]string{"first_name": "Лена"}, DefaultTimeout)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if vars["greeting"] != "Hi Лена" {
		t.Fatalf("greeting: %q", vars["greeting"])
	}
}

func TestSyntaxErrorReturnsError(t *testing.T) {
	if _, err := run(t, `this is not js`, nil); err == nil {
		t.Fatal("expected a syntax error")
	}
}

func TestTimeoutInterruptsInfiniteLoop(t *testing.T) {
	start := time.Now()
	_, err := Run(context.Background(), `while (true) {}`, map[string]string{}, map[string]string{}, 100*time.Millisecond)
	if err != errTimeout {
		t.Fatalf("expected timeout error, got %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("interrupt took too long: %v", time.Since(start))
	}
}

func TestNoFilesystemOrRequire(t *testing.T) {
	// require/process/fs must be undefined in the sandbox.
	ok, err := run(t, `return typeof require === "undefined" && typeof process === "undefined"`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("sandbox leaked host bindings (require/process)")
	}
}

func TestUndefinedVarBecomesEmpty(t *testing.T) {
	vars := map[string]string{}
	if _, err := run(t, `vars.x = undefined; return true`, vars); err != nil {
		t.Fatal(err)
	}
	if vars["x"] != "" {
		t.Fatalf("expected empty string for undefined, got %q", vars["x"])
	}
}
