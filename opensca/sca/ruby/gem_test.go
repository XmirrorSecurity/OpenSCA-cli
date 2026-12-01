package ruby

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/model"
)

func TestParseGemfileLockStripsPlatformSuffix(t *testing.T) {
	content := `GEM
  remote: https://rubygems.org/
  specs:
    nokogiri (1.13.1-x86_64-linux)
      racc (~> 1.4)
    racc (1.6.0)
    ffi (1.15.5-java)
    sqlite3 (1.4.4-x64-mingw-ucrt)
    mini_portile2 (2.8.0.pre.1)
    google-protobuf (3.21.12-aarch64-linux)

PLATFORMS
  x86_64-linux
  java
  x64-mingw-ucrt
  aarch64-linux

DEPENDENCIES
  nokogiri

BUNDLED WITH
   2.4.19
`
	path := filepath.Join(t.TempDir(), "Gemfile.lock")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	root := ParseGemfileLock(model.NewFile(path, "Gemfile.lock"))
	deps := map[string]*model.DepGraph{}
	var walk func(*model.DepGraph)
	walk = func(d *model.DepGraph) {
		if d.Name != "" {
			deps[d.Name] = d
		}
		for _, child := range d.Children {
			walk(child)
		}
	}
	walk(root)

	want := map[string]string{
		"nokogiri":        "1.13.1",
		"racc":            "1.6.0",
		"ffi":             "1.15.5",
		"sqlite3":         "1.4.4",
		"mini_portile2":   "2.8.0.pre.1",
		"google-protobuf": "3.21.12",
	}
	if len(deps) != len(want) {
		t.Fatalf("deps=%d, want %d (%v)", len(deps), len(want), depNames(deps))
	}
	for name, version := range want {
		dep, ok := deps[name]
		if !ok {
			t.Errorf("missing %s", name)
			continue
		}
		if dep.Version != version {
			t.Errorf("%s version=%q, want %q", name, dep.Version, version)
		}
	}
	nokogiri := deps["nokogiri"]
	if nokogiri == nil || len(nokogiri.Children) != 1 || nokogiri.Children[0].Name != "racc" || nokogiri.Children[0].Version != "1.6.0" {
		t.Fatalf("nokogiri children=%v, want racc 1.6.0", childVersions(nokogiri))
	}
}

func depNames(deps map[string]*model.DepGraph) []string {
	names := make([]string, 0, len(deps))
	for name := range deps {
		names = append(names, name)
	}
	return names
}

func childVersions(dep *model.DepGraph) []string {
	if dep == nil {
		return nil
	}
	out := make([]string, 0, len(dep.Children))
	for _, child := range dep.Children {
		out = append(out, child.Name+"@"+child.Version)
	}
	return out
}
