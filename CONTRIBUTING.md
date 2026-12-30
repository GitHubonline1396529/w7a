# Contributing to w7a / 贡献指南

欢迎参与 w7a 的开发、文档改进与实机测试！w7a 是基于 [win7-agent](https://github.com/Be-Young/win7-agent) 二次开发的 Windows 7 AI Agent CLI / EXE 项目，直接向 `main` 分支提交 PR 即可。

## 协作流程

1. **较大改动先开 Issue 对齐**：涉及新架构支持、功能变更或较大重构前，请先在 Issue 中说明背景、复现步骤与大致方案，确认兼容范围后再动代码。
2. **保持 PR 小而聚焦**：一个 PR 尽量只解决一个明确的问题，方便评审和回滚。
3. **欢迎真实环境验证与文档贡献**：非常欢迎补充 Win7 实机测试结果、排错指南和最小复现步骤。

## 兼容性红线

请确保所有改动不破坏 Windows 7 离线内网环境的基本约束：

- **工具链**：必须兼容 **Go 1.20**（最后一个官方支持 Windows 7 的 Go 版本），并保持**零外部 Go 模块依赖**（仅使用标准库）。
- **目标平台**：Windows 7 SP1，同时支持 x86（`GOARCH=386`）和 x64（`GOARCH=amd64`）。
- **Shell 兼容**：默认 PowerShell 2.0 与 `cmd.exe` 路径都必须保持可用，不得引入 PowerShell 3+ 专有语法作为必需依赖。
- **编码兼容**：控制台 UTF-8 与 GBK/ANSI、UTF-16 文件读写行为不得退化。
- **安全与隐私**：不得引入绕过安全校验或企业合规控制的逻辑；涉及命令安全检查（`internal/safety/`）或工作区路径/文件回滚的改动必须附带对应单元测试。

## AI 辅助贡献说明

本项目**接受** AI 辅助编写的 PR，但请满足以下要求：

- 在 PR 描述中注明使用了 AI 辅助；
- 提交者须自行通读并理解全部改动，对其正确性负责；
- 提交前必须亲自运行测试或完成目标环境验证，并在 PR 中附上实际验证步骤与结果。

## 提交前检查

请根据修改范围运行对应检查（使用本地 Go 1.20 工具链）：

```sh
# Go CLI / EXE
go test -count=1 ./...
go vet ./...

# Windows 交叉编译检查（需使用 Go 1.20 构建 Win7 可执行文件）
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/w7a
GOOS=windows GOARCH=386 CGO_ENABLED=0 go build ./cmd/w7a
```

也可以直接运行完整打包脚本（会先跑测试并构建 32/64 位可执行文件）：

```bat
scripts\build-w7a-exe.cmd
```

---

## English Summary

- Open an issue first to align on scope before large changes or architecture changes.
- Keep PRs small, focused, and targeting `main`.
- Preserve hard compatibility constraints: **Go 1.20 with zero external modules**, **Windows 7 SP1 x86/x64**, **PowerShell 2.0 / cmd.exe**, and correct console/file encoding handling.
- AI-assisted PRs are welcome when clearly disclosed, reviewed by the author, and backed by actual test/runtime verification.
- Run `go test -count=1 ./...`, `go vet ./...`, and the Windows cross-build checks (or `scripts\build-w7a-exe.cmd`) before opening a PR.
