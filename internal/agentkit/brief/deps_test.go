package brief

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDependencies(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(a, "go.mod"), []byte("module x.io/y\n\ngo 1.26\n\nrequire github.com/one/line v1.0.0\n\nrequire (\n\tgithub.com/stripe/stripe-go/v79 v79.1.0\n\tgolang.org/x/sys v0.1.0 // indirect\n)\n"), 0o644)
	os.WriteFile(filepath.Join(b, "package.json"), []byte(`{"dependencies":{"react":"19"},"devDependencies":{"@playwright/test":"1"}}`), 0o644)
	os.WriteFile(filepath.Join(b, "requirements.txt"), []byte("# deps\nfastapi>=0.1\nuvicorn[standard]==0.3\nredis\n-r other.txt\n"), 0o644)
	got := strings.Join(Dependencies([]string{a, b, t.TempDir()}), " ")
	if want := "@playwright/test fastapi github.com/one/line github.com/stripe/stripe-go/v79 react redis uvicorn"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
