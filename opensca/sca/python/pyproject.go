package python

import (
	"io"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/logs"
	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/model"
)

// ParsePyproject reads dependency declarations from pyproject.toml.
//
// Runtime dependencies come from PEP 621 [project] dependencies and
// [project.optional-dependencies], plus Poetry [tool.poetry.dependencies].
// Development dependencies come from PEP 735 [dependency-groups], uv's
// [tool.uv] dev-dependencies, Poetry [tool.poetry.group.*.dependencies] and
// the legacy [tool.poetry.dev-dependencies] table. A package that is also a
// runtime dependency stays unmarked. The python interpreter requirement in a
// Poetry table is not a package.
func ParsePyproject(file *model.File) *model.DepGraph {
	var doc pyprojectDoc
	var decodeErr error
	file.OpenReader(func(reader io.Reader) {
		_, decodeErr = toml.NewDecoder(reader).Decode(&doc)
	})
	if decodeErr != nil {
		logs.Warnf("unmarshal file %s err: %s", file.Relpath(), decodeErr)
		return nil
	}

	root := &model.DepGraph{Path: file.Relpath()}
	root.Name = strings.TrimSpace(doc.Project.Name)
	root.Version = strings.TrimSpace(doc.Project.Version)
	if root.Name == "" {
		root.Name = strings.TrimSpace(doc.Tool.Poetry.Name)
	}
	if root.Version == "" {
		root.Version = strings.TrimSpace(doc.Tool.Poetry.Version)
	}

	acc := newPyDepAcc()
	for _, req := range doc.Project.Dependencies {
		acc.addRequirement(req, false)
	}
	for _, extra := range sortedKeys(doc.Project.OptionalDependencies) {
		for _, req := range doc.Project.OptionalDependencies[extra] {
			acc.addRequirement(req, false)
		}
	}
	for _, name := range sortedKeys(doc.Tool.Poetry.Dependencies) {
		acc.addPoetry(name, doc.Tool.Poetry.Dependencies[name], false)
	}

	for _, group := range sortedKeys(doc.DependencyGroups) {
		for _, req := range pep508Lines(doc.DependencyGroups[group]) {
			acc.addRequirement(req, true)
		}
	}
	for _, req := range pep508Lines(doc.Tool.Uv.DevDependencies) {
		acc.addRequirement(req, true)
	}
	for _, group := range sortedKeys(doc.Tool.Poetry.Group) {
		for _, name := range sortedKeys(doc.Tool.Poetry.Group[group].Dependencies) {
			acc.addPoetry(name, doc.Tool.Poetry.Group[group].Dependencies[name], true)
		}
	}
	for _, name := range sortedKeys(doc.Tool.Poetry.DevDependencies) {
		acc.addPoetry(name, doc.Tool.Poetry.DevDependencies[name], true)
	}

	if root.Name == "" && len(acc.deps) == 0 {
		return nil
	}
	for _, dep := range acc.deps {
		root.AppendChild(&model.DepGraph{
			Name:    dep.name,
			Version: dep.version,
			Develop: dep.develop,
		})
	}
	return root
}

type pyprojectDoc struct {
	Project struct {
		Name                 string              `toml:"name"`
		Version              string              `toml:"version"`
		Dependencies         []string            `toml:"dependencies"`
		OptionalDependencies map[string][]string `toml:"optional-dependencies"`
	} `toml:"project"`
	DependencyGroups map[string][]any `toml:"dependency-groups"`
	Tool             struct {
		Uv struct {
			DevDependencies []any `toml:"dev-dependencies"`
		} `toml:"uv"`
		Poetry struct {
			Name            string         `toml:"name"`
			Version         string         `toml:"version"`
			Dependencies    map[string]any `toml:"dependencies"`
			DevDependencies map[string]any `toml:"dev-dependencies"`
			Group           map[string]struct {
				Dependencies map[string]any `toml:"dependencies"`
			} `toml:"group"`
		} `toml:"poetry"`
	} `toml:"tool"`
}

type pyDep struct {
	name    string
	version string
	develop bool
}

type pyDepAcc struct {
	deps []pyDep
	seen map[string]int
}

func newPyDepAcc() *pyDepAcc {
	return &pyDepAcc{seen: map[string]int{}}
}

func (a *pyDepAcc) addRequirement(req string, develop bool) {
	if i := strings.Index(req, "#"); i != -1 {
		req = req[:i]
	}
	req = strings.TrimSpace(strings.Split(req, ";")[0])
	name, version, ok := parsePep508Requirement(req)
	if !ok || strings.TrimSpace(name) == "" {
		return
	}
	a.add(name, version, develop, false)
}

func (a *pyDepAcc) addPoetry(name string, value any, develop bool) {
	version, ok := poetryVersion(value)
	if !ok {
		return
	}
	name = strings.TrimSpace(name)
	// Poetry encodes extras on the dependency table. A bracketed key is still
	// the same distribution, so the extra marker is not part of the name.
	if i := strings.Index(name, "["); i >= 0 {
		name = strings.TrimSpace(name[:i])
	}
	a.add(name, version, develop, true)
}

func (a *pyDepAcc) add(name, version string, develop, skipPython bool) {
	name = strings.TrimSpace(name)
	key := normalizePyName(name)
	if key == "" || (skipPython && key == "python") {
		return
	}
	version = strings.TrimSpace(version)
	if idx, ok := a.seen[key]; ok {
		if !develop {
			a.deps[idx].develop = false
		}
		if a.deps[idx].version == "" && version != "" {
			a.deps[idx].version = version
		}
		return
	}
	a.seen[key] = len(a.deps)
	a.deps = append(a.deps, pyDep{name: name, version: version, develop: develop})
}

// poetryVersion reads a Poetry dependency value. The value is a version
// string, an inline table that may carry extras, or a list of those tables
// when markers split one requirement. A path or git table has no version.
func poetryVersion(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return strings.TrimPrefix(strings.TrimSpace(v), "=="), true
	case map[string]any:
		ver, _ := v["version"].(string)
		return strings.TrimPrefix(strings.TrimSpace(ver), "=="), true
	case []any:
		for _, item := range v {
			if ver, ok := poetryVersion(item); ok && ver != "" {
				return ver, true
			}
		}
		return "", true
	default:
		return "", false
	}
}

func pep508Lines(items []any) []string {
	lines := make([]string, 0, len(items))
	for _, item := range items {
		line, ok := item.(string)
		if !ok {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

func sortedKeys[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
