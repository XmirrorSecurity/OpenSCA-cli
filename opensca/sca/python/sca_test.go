package python

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/model"
)

func TestScaUvLockPrecedesPyprojectOnly(t *testing.T) {
	dir := t.TempDir()
	files := []*model.File{
		writeRel(t, dir, "root/uv.lock", `
version = 1
[manifest]
members = ["demo"]

[[package]]
name = "demo"
version = "0.1.0"
source = { virtual = "." }
dependencies = [
    { name = "lockdep" },
]

[[package]]
name = "lockdep"
version = "1.2.3"
source = { registry = "https://pypi.org/simple" }
`),
		writeRel(t, dir, "root/pyproject.toml", `
[project]
name = "should-skip"
version = "9.9.9"
dependencies = ["only-from-pyproject==1"]
`),
		writeRel(t, dir, "root/requirements.txt", "reqpkg==1.2.3\n"),
		writeRel(t, dir, "root/Pipfile", `
[packages]
piponly = "==1.0.0"
`),
		writeRel(t, dir, "root/sub/pyproject.toml", `
[project]
name = "member"
version = "0.2.0"
dependencies = ["subdep==2.0"]
`),
		writeRel(t, dir, "other/Pipfile", `
[packages]
hidden = "==1.0.0"
`),
		writeRel(t, dir, "other/Pipfile.lock", `{
  "default": {
    "lockedpkg": {"version": "==3.1.4"}
  }
}
`),
		writeRel(t, dir, "alone/pyproject.toml", `
[project]
name = "alone"
version = "1.0.0"
dependencies = ["alonedep>=1"]
`),
	}

	got := map[string]*model.DepGraph{}
	Sca{}.Sca(context.Background(), nil, files, func(file *model.File, roots ...*model.DepGraph) {
		if _, ok := got[file.Relpath()]; ok {
			t.Errorf("parsed %s more than once", file.Relpath())
		}
		if len(roots) == 0 {
			got[file.Relpath()] = nil
			return
		}
		got[file.Relpath()] = roots[0]
	})

	if _, ok := got["root/pyproject.toml"]; ok {
		t.Error("pyproject.toml in the uv.lock directory should be skipped")
	}
	if _, ok := got["other/Pipfile"]; ok {
		t.Error("Pipfile in a Pipfile.lock directory should be skipped")
	}

	lock := got["root/uv.lock"]
	if lock == nil || lock.Name != "demo" || len(lock.Children) != 1 || lock.Children[0].Name != "lockdep" {
		t.Fatalf("uv.lock graph = %+v", lock)
	}
	req := got["root/requirements.txt"]
	if req == nil || len(req.Children) != 1 || req.Children[0].Name != "reqpkg" || req.Children[0].Version != "1.2.3" {
		t.Fatalf("requirements.txt graph = %+v", req)
	}
	pip := got["root/Pipfile"]
	if pip == nil || len(pip.Children) != 1 || pip.Children[0].Name != "piponly" {
		t.Fatalf("Pipfile graph = %+v", pip)
	}
	sub := got["root/sub/pyproject.toml"]
	if sub == nil || sub.Name != "member" || len(sub.Children) != 1 || sub.Children[0].Name != "subdep" {
		t.Fatalf("nested pyproject graph = %+v", sub)
	}
	locked := got["other/Pipfile.lock"]
	if locked == nil || len(locked.Children) != 1 || locked.Children[0].Name != "lockedpkg" || locked.Children[0].Version != "3.1.4" {
		t.Fatalf("Pipfile.lock graph = %+v", locked)
	}
	alone := got["alone/pyproject.toml"]
	if alone == nil || alone.Name != "alone" || len(alone.Children) != 1 || alone.Children[0].Name != "alonedep" {
		t.Fatalf("standalone pyproject graph = %+v", alone)
	}
}

func writeRel(t *testing.T, dir, rel, content string) *model.File {
	t.Helper()
	abs := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return model.NewFile(abs, rel)
}
