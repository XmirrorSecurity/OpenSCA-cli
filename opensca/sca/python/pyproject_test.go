package python

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/model"
)

func TestParsePyproject(t *testing.T) {
	const doc = `
[project]
name = "demo"
version = "0.1.0"
dependencies = [
    "requests[security]>=2.31,<3; python_version >= '3.8'",
    "Flask==3.0.0",
    "Django",
    "localpkg @ https://example.com/pkgs/localpkg-1.0[1].whl",
    "Rich>=13",
]

[project.optional-dependencies]
excel = [
    "openpyxl>=3.1",
]

[dependency-groups]
dev = [
    "pytest>=8",
    "requests>=2",
]
lint = [
    "ruff==0.6.9",
]
all = [
    {include-group = "dev"},
    "mypy>=1.11",
]

[tool.uv]
dev-dependencies = [
    "black==24.8.0",
]

[tool.poetry]
name = "poet-name"
version = "9.9.9"

[tool.poetry.dependencies]
python = "^3.11"
httpx = "^0.27.0"
django = {version = "==4.2.0", extras = ["bcrypt"]}
poetry-only = {version = ">=1.2", extras = ["x"]}
split = [
    {version = ">=1.0", python = "<3.12"},
    {version = ">=2.0", python = ">=3.12"},
]

[tool.poetry.group.dev.dependencies]
pytest = "^8.0"

[tool.poetry.group.docs.dependencies]
mkdocs = "==1.6.0"

[tool.poetry.dev-dependencies]
twine = "==5.1.1"
`

	path := filepath.Join(t.TempDir(), "pyproject.toml")
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	root := ParsePyproject(model.NewFile(path, "pyproject.toml"))
	if root == nil {
		t.Fatal("ParsePyproject returned nil")
	}
	if root.Name != "demo" || root.Version != "0.1.0" {
		t.Fatalf("project = %s %s", root.Name, root.Version)
	}

	got := map[string][2]string{}
	develop := map[string]bool{}
	for _, child := range root.Children {
		got[child.Name] = [2]string{child.Version, ""}
		develop[child.Name] = child.Develop
	}

	want := map[string]string{
		"requests": ">=2.31,<3",
		"Flask":    "3.0.0",
		"Django":   "4.2.0",
		"localpkg @ https://example.com/pkgs/localpkg-1.0[1].whl": "",
		"Rich":        ">=13",
		"openpyxl":    ">=3.1",
		"httpx":       "^0.27.0",
		"poetry-only": ">=1.2",
		"split":       ">=1.0",
		"pytest":      ">=8",
		"ruff":        "0.6.9",
		"mypy":        ">=1.11",
		"black":       "24.8.0",
		"mkdocs":      "1.6.0",
		"twine":       "5.1.1",
	}
	wantDev := map[string]bool{
		"pytest": true,
		"ruff":   true,
		"mypy":   true,
		"black":  true,
		"mkdocs": true,
		"twine":  true,
	}
	if len(got) != len(want) {
		names := make([]string, 0, len(got))
		for name := range got {
			names = append(names, name)
		}
		t.Fatalf("got %d deps %v, want %d", len(got), names, len(want))
	}
	for name, version := range want {
		if got[name][0] != version {
			t.Errorf("%s version=%q, want %q", name, got[name][0], version)
		}
		if develop[name] != wantDev[name] {
			t.Errorf("%s develop=%v, want %v", name, develop[name], wantDev[name])
		}
	}
	if _, ok := got["python"]; ok {
		t.Error("poetry python requirement should be skipped")
	}
	if develop["requests"] {
		t.Error("requests is a runtime dependency and should not be develop")
	}
}

func TestParsePyprojectPoetryOnly(t *testing.T) {
	const doc = `
[tool.poetry]
name = "poet"
version = "1.2.3"

[tool.poetry.dependencies]
python = "^3.10"
requests = "==2.31.0"

[tool.poetry.group.dev.dependencies]
pytest = "*"
`
	path := filepath.Join(t.TempDir(), "pyproject.toml")
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	root := ParsePyproject(model.NewFile(path, "pkg/pyproject.toml"))
	if root == nil {
		t.Fatal("ParsePyproject returned nil")
	}
	if root.Name != "poet" || root.Version != "1.2.3" || root.Path != "pkg/pyproject.toml" {
		t.Fatalf("root = %+v", root)
	}
	got := map[string]model.DepGraph{}
	for _, child := range root.Children {
		got[child.Name] = *child
	}
	if got["requests"].Version != "2.31.0" || got["requests"].Develop {
		t.Errorf("requests = %+v", got["requests"])
	}
	if got["pytest"].Version != "*" || !got["pytest"].Develop {
		t.Errorf("pytest = %+v", got["pytest"])
	}
}

func TestParsePyprojectIgnoresToolConfig(t *testing.T) {
	const doc = `
[tool.black]
line-length = 88
`
	path := filepath.Join(t.TempDir(), "pyproject.toml")
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if root := ParsePyproject(model.NewFile(path, "pyproject.toml")); root != nil {
		t.Fatalf("tool-only pyproject returned %+v", root)
	}
}
