package python

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/model"
)

// A Pipfile is TOML. Every entry the format allows has to survive the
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

func TestParseRequirementTxtStripsExtras(t *testing.T) {
	content := "" +
		"# comment only\n" +
		"\n" +
		"-r base.txt\n" +
		"requests==2.25.0\n" +
		"urllib3>=1.26.16,<2\n" +
		"requests[security]==2.25.0; python_version >= '3.8'\n" +
		"package[extra]==1.0\n" +
		"package[extra1,extra2]>=1.2.0\n" +
		"SomeProject[PDF]~=1.4\n" +
		"package[extra]!=2\n" +
		"Django[argon2]\n" +
		"requests [socks] == 2.26.0\n" +
		"localpkg @ https://example.com/pkgs/localpkg-1.0[1].whl\n"

	path := filepath.Join(t.TempDir(), "requirements.txt")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	root := ParseRequirementTxt(model.NewFile(path, "requirements.txt"))
	got := make([][2]string, 0, len(root.Children))
	for _, child := range root.Children {
		got = append(got, [2]string{child.Name, child.Version})
	}

	want := [][2]string{
		{"requests", "2.25.0"},
		{"urllib3", ">=1.26.16,<2"},
		{"requests", "2.25.0"},
		{"package", "1.0"},
		{"package", ">=1.2.0"},
		{"SomeProject", "~=1.4"},
		{"package", "!=2"},
		{"Django", ""},
		{"requests", "2.26.0"},
		{"localpkg @ https://example.com/pkgs/localpkg-1.0[1].whl", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("deps=%v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("dep[%d]=%q %q, want %q %q", i, got[i][0], got[i][1], want[i][0], want[i][1])
		}
	}
}
