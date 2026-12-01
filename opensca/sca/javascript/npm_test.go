package javascript

import (
	"strings"
	"testing"

	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/model"
)

func TestParsePackageJsonWithLockV3AliasName(t *testing.T) {
	const pkgJSON = `{
		"name": "app",
		"version": "1.0.0",
		"dependencies": {
			"safe-lodash": "npm:lodash@4.17.20",
			"chalk": "^4.1.2",
			"ms": "^2.1.3",
			"vue-compat": "npm:@vue/compat@3.2.47",
			"@isaacs/cliui": "^8.0.2"
		},
		"devDependencies": {
			"left-pad-safe": "npm:left-pad@1.3.0"
		}
	}`
	const lockJSON = `{
		"name": "app",
		"version": "1.0.0",
		"lockfileVersion": 3,
		"packages": {
			"": {"name": "app", "version": "1.0.0"},
			"node_modules/safe-lodash": {"name": "lodash", "version": "4.17.20"},
			"node_modules/chalk": {"version": "4.1.2"},
			"node_modules/ms": {"name": "ms", "version": "2.1.3"},
			"node_modules/vue-compat": {"name": "@vue/compat", "version": "3.2.47"},
			"node_modules/left-pad-safe": {"name": "left-pad", "version": "1.3.0", "dev": true},
			"node_modules/@isaacs/cliui": {
				"version": "8.0.2",
				"dependencies": {
					"string-width": "^5.1.2",
					"string-width-cjs": "npm:string-width@^4.2.0"
				}
			},
			"node_modules/string-width": {"version": "5.1.2"},
			"node_modules/@isaacs/cliui/node_modules/string-width-cjs": {
				"name": "string-width",
				"version": "4.2.3"
			}
		}
	}`

	pkg := readJson[PackageJson](strings.NewReader(pkgJSON))
	lock := readJson[PackageLock](strings.NewReader(lockJSON))
	if pkg == nil || lock == nil {
		t.Fatal("failed to parse package.json or package-lock.json")
	}
	pkg.File = model.NewFile("package.json", "package.json")

	root := ParsePackageJsonWithLockV3(pkg, lock)
	if root == nil {
		t.Fatal("ParsePackageJsonWithLockV3 returned nil")
	}
	if root.Name != "app" || root.Version != "1.0.0" {
		t.Fatalf("root=%s@%s, want app@1.0.0", root.Name, root.Version)
	}

	found := map[string][]*model.DepGraph{}
	var walk func(*model.DepGraph)
	walk = func(d *model.DepGraph) {
		if d != root {
			found[d.Name] = append(found[d.Name], d)
		}
		for _, child := range d.Children {
			walk(child)
		}
	}
	walk(root)

	for _, alias := range []string{"safe-lodash", "vue-compat", "left-pad-safe", "string-width-cjs"} {
		if deps := found[alias]; len(deps) != 0 {
			t.Errorf("alias %s was recorded as a package name", alias)
		}
	}

	want := []struct {
		name    string
		version string
		develop bool
		count   int
	}{
		{name: "lodash", version: "4.17.20", count: 1},
		{name: "chalk", version: "4.1.2", count: 1},
		{name: "ms", version: "2.1.3", count: 1},
		{name: "@vue/compat", version: "3.2.47", count: 1},
		{name: "left-pad", version: "1.3.0", develop: true, count: 1},
		{name: "@isaacs/cliui", version: "8.0.2", count: 1},
	}
	for _, w := range want {
		deps := found[w.name]
		if len(deps) != w.count {
			t.Errorf("%s count=%d, want %d", w.name, len(deps), w.count)
			continue
		}
		dep := deps[0]
		if dep.Version != w.version {
			t.Errorf("%s version=%q, want %q", w.name, dep.Version, w.version)
		}
		if dep.Develop != w.develop {
			t.Errorf("%s develop=%v, want %v", w.name, dep.Develop, w.develop)
		}
	}

	cliui := found["@isaacs/cliui"]
	if len(cliui) != 1 {
		t.Fatalf("@isaacs/cliui count=%d", len(cliui))
	}
	widths := map[string]bool{}
	for _, child := range cliui[0].Children {
		if child.Name != "string-width" {
			t.Errorf("cliui child name=%q, want string-width", child.Name)
			continue
		}
		widths[child.Version] = true
	}
	if !widths["4.2.3"] || !widths["5.1.2"] {
		t.Fatalf("cliui string-width versions=%v, want 4.2.3 and 5.1.2", widths)
	}
}
