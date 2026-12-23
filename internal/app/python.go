// 本文件（python.go）：app 对 internal/platform/pythonenv 的薄适配（解释器解析与 venv 准备）。
//
// truss: v2.5.8-alpha
package app

import (
	"context"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/pythonenv"
)

func (s *stack) pythonEnv() pythonenv.Config {
	dataRoot := "."
	if s.reg != nil {
		dataRoot = s.reg.Root()
	}
	return pythonenv.Config{DataRoot: dataRoot, ToolchainRoot: s.toolchainRoot}
}

func (s *stack) pythonInterpreter(ctx context.Context) (string, error) {
	return s.pythonEnv().Interpreter(ctx)
}

func (s *stack) preparePythonRuntime(ctx context.Context, name string, m *manifest.Manifest, base string) (string, error) {
	return s.pythonEnv().PrepareRuntime(ctx, name, m, base)
}
