package kit

import (
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/tui/theme"
)

func TestModalWrapsWhatDoesNotFit(t *testing.T) {
	long := theme.DangerText().Render("rename failed: bad member name, use lowercase letters, digits and dashes only")
	rows := strings.Split((&Modal{Title: "rename", Lines: []string{"new  api", long}, MaxWidth: 40}).View(), "\n")
	for _, r := range rows {
		if w := runeWidth(r); w != 40 {
			t.Errorf("row is %d wide: %q", w, r)
		}
	}
	if out := strings.Join(rows, "\n"); !strings.Contains(out, "only") {
		t.Errorf("the end of the message is missing:\n%s", out)
	}
}
