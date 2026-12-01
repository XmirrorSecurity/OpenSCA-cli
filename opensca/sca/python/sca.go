package python

import (
	"context"
	"path"
	"strings"

	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/model"
	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/sca/filter"
)

type Sca struct{}

func (sca Sca) Language() model.Language {
	return model.Lan_Python
}

func (sca Sca) Filter(relpath string) bool {
	return filter.PythonPipfileLock(relpath) ||
		filter.PythonPipfile(relpath) ||
		filter.PythonRequirementsIn(relpath) ||
		filter.PythonRequirementsTxt(relpath) ||
		filter.PythonSetup(relpath) ||
		filter.PythonUvLock(relpath) ||
		filter.PythonPyproject(relpath)
}

func (sca Sca) Sca(ctx context.Context, parent *model.File, files []*model.File, call model.ResCallback) {

	path2dir := func(relpath string) string { return path.Dir(strings.ReplaceAll(relpath, `\`, `/`)) }

	// 记录存在 lock 文件的目录。锁文件只覆盖同目录下与它成对的清单：
	// Pipfile.lock 覆盖 Pipfile，uv.lock 覆盖 pyproject.toml。
	// requirements.txt、requirements.in、setup.py 仍按原逻辑解析，
	// 即使同目录已经有 uv.lock 或 Pipfile.lock。
	lockSet := map[string]bool{}
	uvLockSet := map[string]bool{}
	for _, file := range files {
		if filter.PythonPipfileLock(file.Relpath()) {
			lockSet[path2dir(file.Relpath())] = true
		}
		if filter.PythonUvLock(file.Relpath()) {
			uvLockSet[path2dir(file.Relpath())] = true
		}
	}

	// 记录使用pipenv解析过的目录
	pipSet := map[string]bool{}
	// 尝试使用pipenv解析
	for _, file := range files {
		if pipSet[path2dir(file.Relpath())] {
			continue
		}
		if filter.PythonPipfile(file.Relpath()) ||
			filter.PythonRequirementsTxt(file.Relpath()) {
		} else {
			continue
		}
		root := ParsePythonWithEnv(ctx, file)
		if root == nil {
			continue
		}
		call(file, root)
		pipSet[path2dir(file.Relpath())] = true
	}

	// 静态解析。pipenv 成功时跳过它能处理的清单，但 uv.lock / pyproject.toml
	// 不交给 pipenv，仍在这里解析。
	for _, file := range files {
		dir := path2dir(file.Relpath())
		if pipSet[dir] && !filter.PythonUvLock(file.Relpath()) && !filter.PythonPyproject(file.Relpath()) {
			continue
		}
		if filter.PythonPipfile(file.Relpath()) {
			if !lockSet[dir] {
				call(file, ParsePipfile(file))
			}
		} else if filter.PythonPipfileLock(file.Relpath()) {
			call(file, ParsePipfileLock(file))
		} else if filter.PythonUvLock(file.Relpath()) {
			call(file, ParseUvLock(file)...)
		} else if filter.PythonPyproject(file.Relpath()) {
			if !uvLockSet[dir] {
				call(file, ParsePyproject(file))
			}
		} else if filter.PythonRequirementsIn(file.Relpath()) {
			call(file, ParseRequirementIn(file))
		} else if filter.PythonRequirementsTxt(file.Relpath()) {
			call(file, ParseRequirementTxt(file))
		} else if filter.PythonSetup(file.Relpath()) {
			call(file, ParseSetup(file))
		}
	}
}
