package python

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/model"
)

func TestNormalizePyName(t *testing.T) {
	cases := map[string]string{
		"requests":       "requests",
		"Foo_Bar.Baz":    "foo-bar-baz",
		"Friendly--Bard": "friendly-bard",
		"friendly_bard":  "friendly-bard",
		"FRIENDLY.BARD":  "friendly-bard",
		"_leading.":      "leading",
	}
	for in, want := range cases {
		if got := normalizePyName(in); got != want {
			t.Errorf("normalizePyName(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestParseUvLockGraph(t *testing.T) {
	const lockfile = `
version = 1
revision = 2
requires-python = ">=3.11"
resolution-markers = [
    "python_full_version < '3.12'",
    "python_full_version >= '3.12'",
]

[manifest]
members = ["demo", "widgets"]

[[package]]
name = "certifi"
version = "2024.8.30"
source = { registry = "https://pypi.org/simple" }
sdist = { url = "https://files.pythonhosted.org/packages/certifi-2024.8.30.tar.gz", hash = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", size = 100 }
wheels = [
    { url = "https://files.pythonhosted.org/packages/certifi-2024.8.30-py3-none-any.whl", hash = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", size = 80 },
]

[[package]]
name = "charset-normalizer"
version = "3.4.0"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "demo"
version = "0.1.0"
source = { virtual = "." }
dependencies = [
    { name = "requests" },
    { name = "widgets" },
    { name = "idna", version = "2.10", source = { registry = "https://pypi.org/simple" }, marker = "python_full_version < '3.12'" },
    { name = "idna", version = "3.10", source = { registry = "https://pypi.org/simple" }, marker = "python_full_version >= '3.12'" },
    { name = "Foo_Bar.Baz" },
]

[package.optional-dependencies]
http2 = [
    { name = "h2" },
]

[package.dev-dependencies]
dev = [
    { name = "pytest" },
]
lint = [
    { name = "ruff" },
]

[package.metadata]
requires-dist = [{ name = "requests", specifier = ">=2.31" }]

[[package]]
name = "foo-bar-baz"
version = "1.2.3"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "h11"
version = "0.14.0"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "h2"
version = "4.1.0"
source = { registry = "https://pypi.org/simple" }
dependencies = [
    { name = "hpack" },
]

[[package]]
name = "hpack"
version = "4.0.0"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "httpcore"
version = "1.0.5"
source = { registry = "https://pypi.org/simple" }
dependencies = [
    { name = "h11" },
]

[[package]]
name = "httpx"
version = "0.27.2"
source = { registry = "https://pypi.org/simple" }
dependencies = [
    { name = "httpcore" },
    { name = "idna", version = "3.10", source = { registry = "https://pypi.org/simple" } },
]

[[package]]
name = "idna"
version = "2.10"
source = { registry = "https://pypi.org/simple" }
wheels = [
    { url = "https://files.pythonhosted.org/packages/idna-2.10-py2.py3-none-any.whl", hash = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc" },
]

[[package]]
name = "idna"
version = "3.10"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "iniconfig"
version = "2.0.0"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "pluggy"
version = "1.5.0"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "pytest"
version = "8.3.3"
source = { registry = "https://pypi.org/simple" }
dependencies = [
    { name = "iniconfig" },
    { name = "pluggy" },
]

[[package]]
name = "requests"
version = "2.32.3"
source = { registry = "https://pypi.org/simple" }
dependencies = [
    { name = "certifi" },
    { name = "charset-normalizer" },
    { name = "idna", version = "3.10", source = { registry = "https://pypi.org/simple" } },
    { name = "urllib3" },
]

[[package]]
name = "ruff"
version = "0.6.9"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "urllib3"
version = "2.2.3"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "widgets"
version = "0.2.0"
source = { editable = "packages/widgets" }
dependencies = [
    { name = "httpx" },
]
`

	path := filepath.Join(t.TempDir(), "uv.lock")
	if err := os.WriteFile(path, []byte(lockfile), 0o644); err != nil {
		t.Fatal(err)
	}
	roots := ParseUvLock(model.NewFile(path, "app/uv.lock"))
	if len(roots) != 2 {
		t.Fatalf("got %d roots, want demo and widgets", len(roots))
	}

	demo := roots[0]
	widgets := roots[1]
	if demo.Name != "demo" || demo.Version != "0.1.0" || demo.Path != "app/uv.lock" {
		t.Fatalf("demo root = %+v", demo)
	}
	if widgets.Name != "widgets" || widgets.Version != "0.2.0" {
		t.Fatalf("widgets root = %+v", widgets)
	}

	demo.Build(false, model.Lan_Python)
	widgets.Build(false, model.Lan_Python)
	if demo.Language != model.Lan_Python {
		t.Fatalf("language = %s", demo.Language)
	}

	assertDirect := func(parent *model.DepGraph, name, version string, develop bool) *model.DepGraph {
		t.Helper()
		for _, child := range parent.Children {
			if child.Name == name && child.Version == version {
				if child.Develop != develop {
					t.Errorf("%s@%s develop=%v, want %v", name, version, child.Develop, develop)
				}
				if !child.Direct {
					t.Errorf("%s@%s should be a direct dependency of %s", name, version, parent.Name)
				}
				return child
			}
		}
		t.Errorf("%s is missing direct dependency %s@%s", parent.Name, name, version)
		return nil
	}
	assertChild := func(parent *model.DepGraph, name, version string, develop bool) *model.DepGraph {
		t.Helper()
		if parent == nil {
			return nil
		}
		for _, child := range parent.Children {
			if child.Name == name && child.Version == version {
				if child.Develop != develop {
					t.Errorf("%s@%s develop=%v, want %v", name, version, child.Develop, develop)
				}
				return child
			}
		}
		t.Errorf("%s is missing dependency %s@%s", parent.Name, name, version)
		return nil
	}

	requests := assertDirect(demo, "requests", "2.32.3", false)
	assertChild(requests, "certifi", "2024.8.30", false)
	assertChild(requests, "charset-normalizer", "3.4.0", false)
	assertChild(requests, "urllib3", "2.2.3", false)
	assertChild(requests, "idna", "3.10", false)

	assertDirect(demo, "widgets", "0.2.0", false)
	assertDirect(demo, "idna", "2.10", false)
	assertDirect(demo, "idna", "3.10", false)
	assertDirect(demo, "foo-bar-baz", "1.2.3", false)
	h2 := assertDirect(demo, "h2", "4.1.0", false)
	assertChild(h2, "hpack", "4.0.0", false)

	pytest := assertDirect(demo, "pytest", "8.3.3", true)
	assertChild(pytest, "pluggy", "1.5.0", true)
	assertChild(pytest, "iniconfig", "2.0.0", true)
	assertDirect(demo, "ruff", "0.6.9", true)

	httpx := assertDirect(widgets, "httpx", "0.27.2", false)
	httpcore := assertChild(httpx, "httpcore", "1.0.5", false)
	assertChild(httpcore, "h11", "0.14.0", false)
	assertChild(httpx, "idna", "3.10", false)
}

func TestParseUvLockAmbiguousNameAndLegacySource(t *testing.T) {
	const lockfile = `
version = 1

[[package]]
name = "legacy"
version = "0.1.0"
source = "virtual+."
dependencies = [
    { name = "forked" },
    "leftpad",
    { name = "pytest", version = "8.3.3" },
]
dev-dependencies = [
    { name = "pytest", version = "8.3.3" },
    { name = "ruff" },
]

[[package]]
name = "forked"
version = "1.0.0"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "forked"
version = "2.0.0"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "leftpad"
version = "0.0.1"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "pytest"
version = "8.3.3"
source = "registry+https://pypi.org/simple"

[[package]]
name = "ruff"
version = "0.6.9"
source = { registry = "https://pypi.org/simple" }
`
	path := filepath.Join(t.TempDir(), "uv.lock")
	if err := os.WriteFile(path, []byte(lockfile), 0o644); err != nil {
		t.Fatal(err)
	}
	roots := ParseUvLock(model.NewFile(path, "uv.lock"))
	if len(roots) != 1 {
		t.Fatalf("got %d roots, want the virtual project", len(roots))
	}
	root := roots[0]
	if root.Name != "legacy" {
		t.Fatalf("root = %s", root.Name)
	}
	got := map[string]bool{}
	for _, child := range root.Children {
		got[child.Name+"@"+child.Version] = child.Develop
	}
	if dev, ok := got["forked@1.0.0"]; !ok || dev {
		t.Errorf("forked@1.0.0 present=%v develop=%v", ok, dev)
	}
	if dev, ok := got["forked@2.0.0"]; !ok || dev {
		t.Errorf("forked@2.0.0 present=%v develop=%v", ok, dev)
	}
	if dev, ok := got["pytest@8.3.3"]; !ok || dev {
		t.Errorf("pytest@8.3.3 present=%v develop=%v, want runtime", ok, dev)
	}
	if dev, ok := got["ruff@0.6.9"]; !ok || !dev {
		t.Errorf("ruff@0.6.9 present=%v develop=%v", ok, dev)
	}
	if dev, ok := got["leftpad@0.0.1"]; !ok || dev {
		t.Errorf("leftpad@0.0.1 present=%v develop=%v", ok, dev)
	}
}

func TestParseUvLockInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "uv.lock")
	if err := os.WriteFile(path, []byte("version = ["), 0o644); err != nil {
		t.Fatal(err)
	}
	if roots := ParseUvLock(model.NewFile(path, "uv.lock")); roots != nil {
		t.Fatalf("invalid lock returned %#v", roots)
	}
}
