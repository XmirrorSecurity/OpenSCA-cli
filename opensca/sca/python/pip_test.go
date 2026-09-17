package python

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/model"
)

// A Pipfile is TOML. Every entry form the format allows has to survive the
// decode, or the packages it declares are absent from the graph rather than
// merely unresolved.
func TestParsePipfile(t *testing.T) {
	const pipfile = `[[source]]
url = "https://pypi.org/simple"
verify_ssl = true
name = "pypi"

[packages]
requests = "==2.25.1"
flask = "*"
django = {version = "==3.2.4", extras = ["bcrypt"]}
somelib = {git = "https://example.com/somelib.git"}

[dev-packages]
pytest = "==6.2.4"

[requires]
python_version = "3.9"
`

	dir := t.TempDir()
	path := filepath.Join(dir, "Pipfile")
	if err := os.WriteFile(path, []byte(pipfile), 0o644); err != nil {
		t.Fatal(err)
	}

	root := ParsePipfile(model.NewFile(path, "Pipfile"))
	if root == nil {
		t.Fatal("ParsePipfile returned nil")
	}

	got := map[string]string{}
	develop := map[string]bool{}
	root.ForEachNode(func(_, n *model.DepGraph) bool {
		if n != root {
			got[n.Name] = n.Version
			develop[n.Name] = n.Develop
		}
		return true
	})

	want := map[string]string{
		"requests": "2.25.1",
		"flask":    "*",
		"django":   "3.2.4",
		"somelib":  "",
		"pytest":   "6.2.4",
	}

	if len(got) != len(want) {
		names := make([]string, 0, len(got))
		for name := range got {
			names = append(names, name)
		}
		sort.Strings(names)
		t.Fatalf("got %d dependencies %v, want %d", len(got), names, len(want))
	}
	for name, version := range want {
		if got[name] != version {
			t.Errorf("%s: got version %q, want %q", name, got[name], version)
		}
	}
	if !develop["pytest"] {
		t.Error("pytest is under [dev-packages] and should be marked develop")
	}
	if develop["requests"] {
		t.Error("requests is under [packages] and should not be marked develop")
	}
}
