package python

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/logs"
	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/model"
)

// uv.lock schema version written by current uv releases. Newer revisions add
// fields; the decoder ignores keys it does not use.
const uvLockVersion = 1

// ParseUvLock builds a dependency graph from a uv.lock file.
//
// Each workspace member is its own root. Direct edges come from that member's
// dependencies, optional-dependencies and dev-dependencies; every other
// package contributes the same kinds of edges, so the graph is transitive.
// Dev-group edges are marked Develop when the package is not also reachable
// through a runtime edge. Optional extras are runtime edges: they are part of
// the locked package and may be installed.
func ParseUvLock(file *model.File) []*model.DepGraph {
	var lock uvLock
	var decodeErr error
	file.OpenReader(func(reader io.Reader) {
		_, decodeErr = toml.NewDecoder(reader).Decode(&lock)
	})
	if decodeErr != nil {
		logs.Warnf("unmarshal file %s err: %s", file.Relpath(), decodeErr)
		return nil
	}
	if lock.Version != 0 && lock.Version != uvLockVersion {
		logs.Warnf("uv.lock %s has schema version %d, expected %d", file.Relpath(), lock.Version, uvLockVersion)
	}
	if len(lock.Packages) == 0 {
		return nil
	}

	index := newUvIndex(lock.Packages)
	roots := uvRootIndexes(lock, index)
	graphs := make([]*model.DepGraph, 0, len(roots))
	for _, idx := range roots {
		if g := buildUvGraph(file, lock.Packages, index, idx); g != nil {
			graphs = append(graphs, g)
		}
	}
	return graphs
}

// normalizePyName applies PEP 503 name normalization: case-fold, then replace
// each run of `-`, `_` or `.` with a single `-`.
func normalizePyName(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	dash := false
	for _, r := range strings.ToLower(name) {
		if r == '-' || r == '_' || r == '.' {
			if b.Len() > 0 {
				dash = true
			}
			continue
		}
		if dash {
			b.WriteByte('-')
			dash = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

type uvLock struct {
	Version  int         `toml:"version"`
	Manifest uvManifest  `toml:"manifest"`
	Packages []uvPackage `toml:"package"`
}

type uvManifest struct {
	Members []string `toml:"members"`
}

type uvPackage struct {
	Name         string
	Version      string
	Local        bool
	Dependencies []uvDependency
	Optional     map[string][]uvDependency
	Dev          map[string][]uvDependency
}

func (p *uvPackage) UnmarshalTOML(v any) error {
	tab, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("uv package is %T, want a table", v)
	}
	p.Name = tomlString(tab["name"])
	p.Version = tomlString(tab["version"])
	if src, ok := tab["source"]; ok {
		p.Local = uvSourceIsLocal(src)
	}
	p.Dependencies = uvDepList(tab["dependencies"])
	p.Optional = uvDepTable(tab["optional-dependencies"])
	// version 1 calls this dev-dependencies. Lockfile v2 renames the same
	// table to dependency-groups; accept either, and a flat array.
	p.Dev = uvDepTable(tab["dev-dependencies"])
	if p.Dev == nil {
		p.Dev = map[string][]uvDependency{}
	}
	for group, deps := range uvDepTable(tab["dependency-groups"]) {
		p.Dev[group] = append(p.Dev[group], deps...)
	}
	if len(p.Dev) == 0 {
		if deps := uvDepList(tab["dev-dependencies"]); len(deps) > 0 {
			p.Dev = map[string][]uvDependency{"dev": deps}
		}
	}
	return nil
}

type uvDependency struct {
	Name    string
	Version string
}

// uvSourceIsLocal reports whether a package source is the project itself:
// source = { editable = "." } / { virtual = "." }, including workspace member
// paths, or the older string form "editable+." / "virtual+.".
func uvSourceIsLocal(v any) bool {
	switch src := v.(type) {
	case string:
		return strings.HasPrefix(src, "editable+") || strings.HasPrefix(src, "virtual+")
	case map[string]any:
		_, editable := src["editable"]
		_, virtual := src["virtual"]
		return editable || virtual
	default:
		return false
	}
}

func tomlString(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func uvDepList(v any) []uvDependency {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	deps := make([]uvDependency, 0, len(arr))
	for _, item := range arr {
		switch entry := item.(type) {
		case map[string]any:
			name := tomlString(entry["name"])
			if name == "" {
				continue
			}
			deps = append(deps, uvDependency{Name: name, Version: tomlString(entry["version"])})
		case string:
			name := strings.TrimSpace(entry)
			if name == "" {
				continue
			}
			deps = append(deps, uvDependency{Name: name})
		}
	}
	return deps
}

func uvDepTable(v any) map[string][]uvDependency {
	tab, ok := v.(map[string]any)
	if !ok || len(tab) == 0 {
		return nil
	}
	out := make(map[string][]uvDependency, len(tab))
	for group, raw := range tab {
		if deps := uvDepList(raw); len(deps) > 0 {
			out[group] = deps
		}
	}
	return out
}

type uvKey struct {
	name    string
	version string
}

type uvIndex struct {
	byName map[string][]int
	byKey  map[uvKey][]int
}

func newUvIndex(packages []uvPackage) uvIndex {
	index := uvIndex{
		byName: map[string][]int{},
		byKey:  map[uvKey][]int{},
	}
	for i, pkg := range packages {
		name := normalizePyName(pkg.Name)
		if name == "" {
			continue
		}
		index.byName[name] = append(index.byName[name], i)
		index.byKey[uvKey{name, pkg.Version}] = append(index.byKey[uvKey{name, pkg.Version}], i)
	}
	return index
}

// resolve finds the locked package for one dependency edge.
// An edge that carries a version matches name+version. Otherwise it matches
// by normalized name. When several locked packages share that name (uv fork
// resolution), every one of them is returned so a missing version does not
// drop a fork. A version that matches nothing and is ambiguous does not guess.
func (index uvIndex) resolve(dep uvDependency) []int {
	name := normalizePyName(dep.Name)
	if name == "" {
		return nil
	}
	if dep.Version != "" {
		if idxs := index.byKey[uvKey{name, dep.Version}]; len(idxs) > 0 {
			return idxs
		}
		if len(index.byName[name]) != 1 {
			return nil
		}
	}
	return index.byName[name]
}

func uvRootIndexes(lock uvLock, index uvIndex) []int {
	if len(lock.Manifest.Members) > 0 {
		var roots []int
		seen := map[int]bool{}
		for _, member := range lock.Manifest.Members {
			for _, idx := range index.byName[normalizePyName(member)] {
				if seen[idx] {
					continue
				}
				seen[idx] = true
				roots = append(roots, idx)
			}
		}
		if len(roots) > 0 {
			return roots
		}
	}

	var roots []int
	for i, pkg := range lock.Packages {
		if pkg.Local && normalizePyName(pkg.Name) != "" {
			roots = append(roots, i)
		}
	}
	if len(roots) > 0 {
		return roots
	}

	incoming := make([]int, len(lock.Packages))
	for _, pkg := range lock.Packages {
		for _, dep := range pkg.runtimeDeps() {
			for _, idx := range index.resolve(dep) {
				incoming[idx]++
			}
		}
		for _, dep := range pkg.devDeps() {
			for _, idx := range index.resolve(dep) {
				incoming[idx]++
			}
		}
	}
	for i, n := range incoming {
		if n == 0 && normalizePyName(lock.Packages[i].Name) != "" {
			roots = append(roots, i)
		}
	}
	if len(roots) == 0 {
		for i, pkg := range lock.Packages {
			if normalizePyName(pkg.Name) != "" {
				return []int{i}
			}
		}
	}
	return roots
}

func (p uvPackage) runtimeDeps() []uvDependency {
	deps := append([]uvDependency{}, p.Dependencies...)
	for _, group := range sortedDepGroups(p.Optional) {
		deps = append(deps, p.Optional[group]...)
	}
	return deps
}

func (p uvPackage) devDeps() []uvDependency {
	var deps []uvDependency
	for _, group := range sortedDepGroups(p.Dev) {
		deps = append(deps, p.Dev[group]...)
	}
	return deps
}

func sortedDepGroups(groups map[string][]uvDependency) []string {
	names := make([]string, 0, len(groups))
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func buildUvGraph(file *model.File, packages []uvPackage, index uvIndex, rootIdx int) *model.DepGraph {
	load := model.NewDepGraphMap(func(s ...string) string {
		return s[0] + "\x00" + s[1]
	}, func(s ...string) *model.DepGraph {
		return &model.DepGraph{Name: s[0], Version: s[1]}
	}).LoadOrStore

	nodes := make([]*model.DepGraph, len(packages))
	node := func(idx int) *model.DepGraph {
		if nodes[idx] == nil {
			pkg := packages[idx]
			nodes[idx] = load(normalizePyName(pkg.Name), pkg.Version)
		}
		return nodes[idx]
	}

	root := node(rootIdx)
	root.Path = file.Relpath()

	// prod/dev record how a graph node was reached from this root.
	// A node that is only reached through dev-group edges is Develop.
	prod := map[*model.DepGraph]bool{}
	dev := map[*model.DepGraph]bool{}
	visited := map[[2]int]bool{}

	var walk func(idx int, viaDev bool)
	walk = func(idx int, viaDev bool) {
		flag := 0
		if viaDev {
			flag = 1
		}
		key := [2]int{idx, flag}
		if visited[key] {
			return
		}
		visited[key] = true

		current := node(idx)
		if viaDev {
			dev[current] = true
		} else {
			prod[current] = true
		}

		pkg := packages[idx]
		link := func(deps []uvDependency, edgeDev bool) {
			childDev := viaDev || edgeDev
			for _, dep := range deps {
				targets := index.resolve(dep)
				if len(targets) == 0 {
					stub := load(normalizePyName(dep.Name), dep.Version)
					if stub == nil {
						continue
					}
					current.AppendChild(stub)
					if childDev {
						dev[stub] = true
					} else {
						prod[stub] = true
					}
					continue
				}
				for _, target := range targets {
					current.AppendChild(node(target))
					walk(target, childDev)
				}
			}
		}
		link(pkg.runtimeDeps(), false)
		link(pkg.devDeps(), true)
	}
	walk(rootIdx, false)

	for n := range dev {
		if !prod[n] {
			n.Develop = true
		}
	}
	return root
}
