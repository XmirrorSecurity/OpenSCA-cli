package python

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/logs"
	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/model"
)

func ParsePipfile(file *model.File) *model.DepGraph {

	pip := struct {
		DevPackages map[string]any `toml:"dev-packages"`
		Packages    map[string]any `toml:"packages"`
	}{}

	root := &model.DepGraph{Path: file.Relpath()}

	_dep := model.NewDepGraphMap(nil, func(s ...string) *model.DepGraph { return &model.DepGraph{Name: s[0], Version: s[1]} }).LoadOrStore

	file.OpenReader(func(reader io.Reader) {
		if _, err := toml.NewDecoder(reader).Decode(&pip); err != nil {
			logs.Warnf("unmarshal file %s err: %s", file.Relpath(), err)
		}
	})

	for name, value := range pip.Packages {
		root.AppendChild(_dep(name, pipfileVersion(value)))
	}
	for name, value := range pip.DevPackages {
		dep := _dep(name, pipfileVersion(value))
		if dep == nil {
			continue
		}
		dep.Develop = true
		root.AppendChild(dep)
	}

	return root
}

// pipfileVersion reads the version out of one [packages] entry. A Pipfile entry
// is either a bare specifier, requests = "==2.25.1", or an inline table that
// carries extras, markers or a VCS source alongside it,
// django = {version = "==3.2.4", extras = ["bcrypt"]}. A table with no version,
// such as a git or path dependency, has none to report.
func pipfileVersion(value any) string {
	var version string

	switch v := value.(type) {
	case string:
		version = v
	case map[string]any:
		version, _ = v["version"].(string)
	}

	return strings.TrimPrefix(version, "==")
}

func ParsePipfileLock(file *model.File) *model.DepGraph {

	lock := struct {
		Default map[string]struct {
			Version string `json:"version"`
		} `json:"default"`
	}{}

	root := &model.DepGraph{Path: file.Relpath()}

	_dep := model.NewDepGraphMap(nil, func(s ...string) *model.DepGraph { return &model.DepGraph{Name: s[0], Version: s[1]} }).LoadOrStore

	file.OpenReader(func(reader io.Reader) {
		if err := json.NewDecoder(reader).Decode(&lock); err != nil {
			logs.Warnf("unmarshal file %s err: %s", file.Relpath(), err)
		}
	})

	for name, v := range lock.Default {
		version := strings.TrimPrefix(v.Version, "==")
		root.AppendChild(_dep(name, version))
	}

	return root
}

func ParseRequirementTxt(file *model.File) *model.DepGraph {

	root := &model.DepGraph{Path: file.Relpath()}

	file.ReadLine(func(line string) {

		if strings.HasPrefix(line, `-r`) {
			return
		}

		if i := strings.Index(line, "#"); i != -1 {
			line = line[:i]
		}

		line = strings.TrimSpace(strings.Split(line, ";")[0])
		name, version, ok := parsePep508Requirement(line)
		if !ok {
			return
		}
		root.AppendChild(&model.DepGraph{Name: name, Version: version})

	})

	return root
}

// parsePep508Requirement splits one requirement into a name and a version.
// Comments and environment markers must already have been removed.
// Extras are stripped. The version keeps its operator, except a leading "=="
// is removed, matching the historical requirements.txt output.
func parsePep508Requirement(line string) (name, version string, ok bool) {
	line = strings.TrimSpace(line)
	if strings.ContainsAny(line, `#$%`) || len(line) == 0 {
		return "", "", false
	}

	// PEP 508 extras 不属于包名，例如 requests[security]==2.25.0
	line = stripPep508Extras(line)

	i := strings.IndexAny(line, "=!<>~")
	if i == -1 {
		return strings.TrimSpace(line), "", true
	}
	name = strings.TrimSpace(line[:i])
	version = strings.TrimSpace(strings.TrimPrefix(line[i:], "=="))
	return name, version, true
}

// stripPep508Extras 去掉依赖声明中的 PEP 508 extras。
// 调用前需要先去掉环境标记。requests[security]==2.25.0 会变成 requests==2.25.0。
// '@' 后面的 URL 中的中括号会保留。
func stripPep508Extras(line string) string {
	start := strings.Index(line, "[")
	if start < 0 {
		return line
	}
	endRel := strings.Index(line[start:], "]")
	if endRel < 0 {
		return line
	}
	if at := strings.Index(line, "@"); at >= 0 && at < start {
		return line
	}
	if ver := strings.IndexAny(line, "=!<>~"); ver >= 0 && ver < start {
		return line
	}
	end := start + endRel
	return strings.TrimSpace(line[:start]) + line[end+1:]
}

func ParseRequirementIn(file *model.File) *model.DepGraph {

	root := &model.DepGraph{Path: file.Relpath()}

	file.ReadLine(func(line string) {

		if strings.HasPrefix(line, `#`) {
			return
		}

		words := strings.Fields(line)
		if len(words) > 0 {
			dep := &model.DepGraph{}
			dep.Name = words[0]
			dep.Version = strings.Join(words[1:], "")
			root.AppendChild(dep)
		}

	})

	return root
}
