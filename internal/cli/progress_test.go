package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"findbooks/internal/index"
)

// One book may have several problems: the heading counts files, the list
// below it has a line per problem.
func TestRunScanCountsProblemFiles(t *testing.T) {
	root := t.TempDir()
	for i := range 8 {
		dir := filepath.Join(root, fmt.Sprint(i))
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"Книга.fb2", "metadata.opf", "cover.jpg"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("bad"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	st, err := index.Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	lib, err := st.AddLibrary("Тест", "VOL", "Disk", ".")
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&stderr)
	cmd.SetContext(t.Context())
	if err := runScan(cmd, st, lib, root); err != nil {
		t.Fatal(err)
	}
	out := stderr.String()
	if !strings.Contains(out, "Проблемні файли (8):") || !strings.Contains(out, "…та ще 4") ||
		strings.Count(out, "Книга.fb2: ") != maxReportedErrors {
		t.Errorf("output:\n%s", out)
	}
}
