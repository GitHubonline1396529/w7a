# Win7 Agent v0.5 改造计划（历史归档）

> 状态：已完成（v0.5.1，2026-12-11）
> 说明：本文档写于改名前。当前项目名为 w7a，文中 `win7-agent`、`agent.exe`、
> `config\agent.json`、`.agent\backups` 等路径为历史名称。
> 目标平台：Windows 7 SP1 x64
> 构建工具链：Go 1.20.14 windows/amd64
> 范围：EXE/CLI 版本；本次不同步 VS Code 扩展

## 1. 目标

把项目从“文档/网页助手”改造成“本机操作 Agent”：

- 删除 `doc *`、`web *`、`auth` 等以文档生成为中心的命令。
- 新增独立的 Tools 模块，模型可以读写文件、搜索目录、执行命令。
- 模型通过文本 `<tool_call>` 协议调用工具，兼容不支持原生 function calling 的本地模型。
- 默认使用 Windows 7 自带的 PowerShell 2.0 执行命令，同时保留 CMD 选项。
- 完整处理 Win7 中文环境：控制台 UTF-8、GBK/ANSI 文件、命令输出转码。
- 默认不加载历史会话；只在当前进程内保留上下文，并做可配置的轮次/字符裁剪。
- Skills 改为“轻量目录 + 按需加载”，关键兼容性规则通过 `always: true` 常驻。

## 2. 已确认的设计决策

| 项目 | 决策 |
|---|---|
| 会话持久化 | 默认不做；每次启动全新会话 |
| 文件工具范围 | 全盘可读写；workspace 外每次操作确认 |
| 中文编码 | 完整处理 GBK/ANSI、UTF-16、控制台 UTF-8、命令输出转码 |
| 工具协议 | 文本 `<tool_call>` |
| 命令 shell | 默认 PowerShell 2.0，可配置为 CMD |
| Skills | 目录只注入名称/描述；完整内容通过 `read_skill` 按需加载；关键规则 `always: true` |
| 改造范围 | 只改 EXE/CLI |

## 3. CLI 入口

```text
agent chat                         交互式主入口
agent run "<task>"                 一次性执行
agent run --yes "<task>"           非交互执行，自动放行确认
agent tools                        列出本机工具
agent skills                       列出 skills
agent skills show <name>           查看某个 skill
agent model list|use <name>
agent version|help
```

聊天内命令：

```text
/help
/status
/clear 或 /new
/skills                 列出 skills
/skills reload          重新扫描 skills
/skill <name>           人工强制加载 skill（调试用）
/model ...
/undo                   恢复当前会话最近一次文件快照
/quit
```

删除 `doc *`、`web *`、`auth`、`memory` 命令。

## 4. 目录结构

```text
cmd/agent/main.go

internal/agent/
  agent.go                 工具调用循环
  prompt.go                system prompt + 工具说明
  parser.go                <tool_call> 解析与协议问题检测

internal/tools/
  registry.go              Tool 接口、注册表、参数说明
  runtime.go               路径解析、权限、读后写校验、快照
  confirm.go               统一确认
  read_file.go
  write_file.go
  edit_file.go
  list_dir.go
  glob.go
  grep.go
  shell.go
  skill.go                 read_skill
  backup.go

internal/platform/
  console_windows.go       SetConsoleCP/OutputCP 65001
  console_other.go
  encoding.go              编码 API
  encoding_windows.go      GBK/ANSI/UTF-16 -> UTF-8
  encoding_other.go

internal/conversation/
  conversation.go          进程内历史、裁剪

internal/safety/
  command.go               PowerShell/CMD 风险分析

internal/skills/
  skills.go                frontmatter、目录、always、资源列表

internal/config/
internal/openai/
```

删除：

```text
internal/docs
internal/doctemplate
internal/webreader
internal/memory
skills/email
skills/meeting
skills/report
skills/spreadsheet
skills/translator
skills/web-summary
skills/general
```

## 5. Tools 设计

| 工具 | 参数 | 行为 |
|---|---|---|
| `read_file` | `path`, `offset`, `limit`, `encoding` | 带行号读取；默认 2000 行；二进制拒绝；自动编码识别 |
| `write_file` | `path`, `content`, `mode`, `encoding` | `create`/`overwrite`/`append`；原子写；覆盖前快照 |
| `edit_file` | `path`, `old_string`, `new_string`, `replace_all`, `encoding` | 精确匹配；默认必须唯一；返回替换次数 |
| `list_dir` | `path`, `depth`, `include_hidden`, `max_entries` | 目录树；跳过 `.git`、`node_modules`、`.agent` |
| `glob` | `pattern`, `path`, `max_results`, `include_hidden` | 支持 `**`；按修改时间倒序 |
| `grep` | `pattern`, `path`, `include`, `literal`, `case_sensitive`, `context`, `max_results` | 正则/字面量；跳过二进制 |
| `run_command` | `command`, `cwd`, `timeout_seconds` | PowerShell 2.0 默认；CMD 可选；统一确认 |
| `read_skill` | `name` | 按需加载完整 SKILL.md，返回正文、base directory、资源列表 |

system prompt 明确：

> 不要使用 `echo`、`Set-Content`、`Out-File` 或重定向来写文件；创建和修改文件必须使用 `write_file` / `edit_file`。

## 6. 工具调用协议

采用 ZeroClaw 的文本协议：

```text
<tool_call>
{"name":"read_file","arguments":{"path":"config/agent.json","limit":100}}
</tool_call>
```

- 一个回复允许多个 `<tool_call>`，按顺序执行。
- 结果以 `<tool_result name="..." status="ok|error">...</tool_result>` 回填到 `user` 消息。
- 连续 3 次相同工具 + 相同参数时追加提醒。
- 单轮最多 8 个调用，整个任务最多 12 轮；到上限后要求模型总结。
- 只接受精确的小写 `<tool_call>` / `</tool_call>`，不再支持 Markdown 代码围栏兜底。
- 不支持 DSML、`<|tool_call>`、invoke/parameter 等原生格式；检测到后回填 `<tool_error>` 重试。
- 不使用流式输出；完整响应返回后统一解析和显示。

## 7. Skills 设计

### 7.1 目录注入

system prompt 只注入：

```xml
<available_skills>
  <skill>
    <name>powershell-2</name>
    <description>Windows 7 PowerShell 2.0 的语法、引号和兼容性规则。</description>
    <always>true</always>
  </skill>
  ...
</available_skills>
```

描述会清洗控制字符、反引号，并截断到 300 字符。

### 7.2 按需加载

新增 `read_skill` 工具：

```text
<skill_content name="powershell-2">
...完整正文...
Base directory: C:\...\skills\powershell-2
<skill_files>
references/quoting.md
references/syntax.md
</skill_files>
</skill_content>
```

- 只接受目录里存在的 skill 名称。
- 只列出 `references/`、`scripts/` 下的直接文件，最多 20 个。
- 不自动读取资源文件；模型需要时用 `read_file`。
- skill 目录作为可信只读路径，读取其资源不弹确认。
- 当前对话历史里已经存在 `<skill_content name="...">` 时不重复注入全文。
- 历史被裁剪后允许重新加载。

### 7.3 always

- `always: true` 的 skill 正文直接内联进 system prompt。
- 只给短小的兼容性/安全规则使用。
- `always_max_chars` 默认 2500，超长时启动告警并截断。
- 详细内容放 `references/`，按需读取。

### 7.4 内置 skills

删除旧办公类 skills，新增：

```text
skills/win7-compat/SKILL.md          always: true
skills/win7-compat/references/powershell-2.md
skills/win7-compat/references/encoding.md
skills/powershell-2/SKILL.md         always: true
skills/file-tools/SKILL.md
skills/windows-admin/SKILL.md
skills/skill-authoring/SKILL.md
```

`win7-compat` 和 `powershell-2` 负责告诉模型：

- Windows 7 + PowerShell 2.0 的能力边界；
- 不支持 `Get-ChildItem -File`、`Invoke-WebRequest`、`Expand-Archive`、`ConvertFrom-Json`、`Get-FileHash`、`&&`、`||`、`??`、`?:` 等；
- 文件操作优先使用文件工具；
- 中文编码、路径长度、UAC、管理员权限注意事项。

`file-tools`、`windows-admin`、`skill-authoring` 按需加载。

## 8. 命令执行与安全

### 8.1 Shell

默认：

```text
powershell.exe -NoLogo -NoProfile -NonInteractive -EncodedCommand <UTF-16LE base64>
```

- 使用 `-EncodedCommand` 避免 CMD 多层引号解析。
- 默认不加 `-ExecutionPolicy Bypass`；配置可开启。
- 找不到 PowerShell 时可回退 CMD。
- 可配置 `shell: "cmd"` 使用 `cmd.exe /C`。

### 8.2 风险分析

从“前缀匹配”升级为：

- 按引号、反引号、`;`、`|`、`&`、换行、括号分段；
- 取每段第一个 token，做别名归一化；
- 命中高风险 cmdlet、外部命令、混淆标记时确认；
- 检测嵌套 `powershell -EncodedCommand` 并解码后递归分析；
- 检测 `cmd /c powershell ...` 并递归分析；
- `blocked_prefixes` 直接拒绝；
- 说明这是尽力而为的策略，不是 OS 级沙箱。

### 8.3 统一确认

所有确认统一格式：

```text
[permission] run_command
  tool   : run_command
  shell  : PowerShell 2.0
  cwd    : C:\...
  risk   : high-risk cmdlet "remove-item"
  command:
    Remove-Item -Recurse -Force .\dist
  choices: [y] once  [a] always allow "remove-item" this session  [N] no
>
```

文件操作显示路径、动作、是否备份；`[a]` 的生效范围必须写清楚。

## 9. 记忆

不做跨进程持久化。

```json
"memory": {
  "max_turns": 8,
  "max_chars": 24000,
  "max_message_chars": 16000,
  "max_tool_result_chars": 8000,
  "prune_tool_results": true
}
```

裁剪顺序：

1. 按完整用户轮次保留最近 `max_turns` 轮；
2. 总字符超过 `max_chars` 时，先裁剪旧工具结果；
3. 仍超限则丢弃最旧完整轮次；
4. 永远保留最新一轮；
5. 保证第一条不是孤立的工具结果。

工具调用和工具结果不拆散。`/status` 显示当前轮数和字符数。

## 10. 中文编码

- 启动时设置控制台代码页 65001。
- 文件读取：UTF-8 BOM -> UTF-16 BOM -> 严格 UTF-8 -> CP_ACP（GBK）。
- 文件写入：已有文件保持原编码；新文件默认 UTF-8，可配置 `utf-8-bom` 或 `gbk`。
- 命令输出：UTF-8 -> CP_OEMCP -> CP_ACP 自动回退。
- 不引入第三方依赖。

## 11. 配置

```json
{
  "tools": {
    "workspace": ".",
    "confirm_outside_workspace": true,
    "require_read_before_write": true,
    "max_rounds": 12,
    "max_calls_per_round": 8,
    "max_read_bytes": 2097152,
    "max_write_bytes": 5242880,
    "max_read_chars": 24000,
    "max_tool_output_chars": 24000,
    "max_search_results": 100,
    "backup_dir": ".agent/backups",
    "backup_limit": 20,
    "backup_max_bytes": 10485760,
    "new_file_encoding": "utf-8",
    "default_encoding": "auto",
    "protected_paths": [
      "C:\\Windows\\System32\\config",
      "C:\\Windows\\System32\\drivers",
      "C:\\Windows\\WinSxS",
      "C:\\Boot"
    ]
  },
  "command": {
    "enabled": true,
    "shell": "powershell",
    "powershell_path": "",
    "fallback_to_cmd": true,
    "use_encoded_command": true,
    "execution_policy_bypass": false,
    "timeout_seconds": 60,
    "max_output_bytes": 65536,
    "output_encoding": "auto",
    "confirm_prefixes": ["del", "erase", "format", "reg", "net", "netsh", "wmic", "shutdown", "sc", "takeown", "icacls", "diskpart", "cipher"],
    "confirm_cmdlets": ["remove-item", "move-item", "rename-item", "set-content", "add-content", "out-file", "new-item", "invoke-expression", "start-process", "stop-process", "add-type", "set-executionpolicy", "stop-computer", "restart-computer"],
    "confirm_patterns": ["frombase64string", "-encodedcommand", "iex ", "downloadstring", "scriptblock", "[system.", "::"],
    "blocked_prefixes": [],
    "always_confirm": false,
    "audit_log": "logs/commands.log"
  },
  "memory": {
    "max_turns": 8,
    "max_chars": 24000,
    "max_message_chars": 16000,
    "max_tool_result_chars": 8000,
    "prune_tool_results": true
  },
  "skills": {
    "enabled": true,
    "dir": "skills",
    "catalog_description_chars": 300,
    "max_chars": 12000,
    "always_max_chars": 2500,
    "max_files": 20,
    "trusted_read": true
  }
}
```

## 12. Go 1.20 环境

新增 `scripts/setup-go120.ps1`：

- 下载 `go1.20.14.windows-amd64.zip`；
- 解压到 `%LOCALAPPDATA%\win7-agent\go1.20.14`；
- 校验 `go version`。

更新 `scripts/build-win7-exe.cmd`：

- 优先使用本地 Go 1.20.14；
- 设置 `GOROOT`、`PATH`；
- 运行 `go test ./...`；
- 使用 `-trimpath -ldflags "-s -w"` 构建；
- 不再复制 `skills/`？仍复制 `skills/`，因为内置 skills 需要随 EXE 分发。

## 13. 实施阶段

1. **Phase 0**：Go 1.20.14 安装脚本 + 构建脚本。
2. **Phase 1**：config、platform、conversation 基础包。
3. **Phase 2**：tools（registry、path、confirm、8 个工具、backup）。
4. **Phase 3**：safety（PowerShell/CMD 风险分析）。
5. **Phase 4**：skills（目录、always、read_skill、内置 skills 替换）。
6. **Phase 5**：agent（prompt、parser、工具循环、panic 兜底）。
7. **Phase 6**：CLI 重写、删除旧包、文档、测试、构建。

## 14. 验收标准

- `agent tools` 列出 8 个工具；`agent skills` 列出名称/描述/always。
- 模型写文件必须走 `write_file`/`edit_file`，不再出现 `echo > file`。
- PowerShell 命令带中文、引号、管道正常执行；切到 `cmd` 也能工作。
- 高危 PowerShell cmdlet、workspace 外写入、覆盖文件弹出统一确认。
- `[a]` 的作用范围显示清楚，并在当前会话生效。
- GBK/UTF-16/UTF-8 文件读写正常；命令输出中文不乱码。
- 重启后没有任何历史；长会话始终满足 `max_turns` 和 `max_chars`。
- `w7a-tool-call` / `win7-compat` / `powershell-2` 每轮常驻，但正文不超过 `always_max_chars`。
- 普通 skill 只在 `read_skill` 时加载；已加载且仍在历史中时不重复注入。
- `output.mode` 默认 `prompt`，不引入 Markdown 解析器；`markdown` 可选。
- 不流式输出；完整响应后显示。
- `scripts\build-win7-exe.cmd` 用 Go 1.20.14 构建成功，`agent.exe` 可在 Win7 x64 运行。

## 15. 实施结果（2026-12-11）

已完成：

- 新增 `internal/agent`、`internal/tools`、`internal/conversation`、`internal/platform`。
- 删除 `internal/docs`、`internal/doctemplate`、`internal/webreader`、`internal/memory`。
- 删除旧办公类 skills，新增 `w7a-tool-call`、`win7-compat`、`powershell-2`、`file-tools`、`windows-admin`、`skill-authoring`。
- 实现 `read_file`、`write_file`、`edit_file`、`list_dir`、`glob`、`grep`、`run_command`、`read_skill`。
- 实现文本 `<tool_call>` 协议、工具结果回填、轮次/调用上限、panic 兜底。
- 删除流式输出、`ChatStream`、`Stream` 配置和流式过滤状态机，避免 Unicode 下标越界崩溃。
- 增加不支持的模型原生工具格式检测（DSML、`<|tool_call>`、invoke/parameter 等），
  不再把原始标记当最终回答，而是回填 `<tool_error>` 让模型用标准格式重试。
- assistant 输出加 `assistant>` 标签，协议错误用 `[protocol]`，避免模型回复看起来像系统通告。
- 确认信息使用人类可读的 `AlwaysLabel`，并合并 `del`/`erase`/`remove-item` 等重复风险原因。
- 增加 PowerShell 版本检测（`command.powershell_version: auto|2.0|5.1`），
  Windows 10 测试时会提示模型可以使用较新语法；并设置 `$ProgressPreference`、`-OutputFormat Text`
  减少 `#< CLIXML` 噪声。
- 实现统一确认、全盘路径解析、读后写校验、备份、`/undo`。
- 实现 PowerShell 2.0 默认执行、CMD 可配置、风险分析、`-EncodedCommand`。
- 实现控制台 UTF-8、GBK/ANSI、UTF-16、命令输出转码。
- 实现进程内记忆和按轮次/字符裁剪；默认不加载历史。
- 新增 `output.mode`（`prompt` 默认 / `markdown`）和 `/mode` 命令；不引入 Markdown 解析器。
- 新增 `scripts/setup-go120.ps1`，更新 `scripts/build-win7-exe.cmd`。

验证结果：

```text
go version go1.20.14 windows/amd64
go test ./...      PASS
go vet ./...       PASS
scripts\build-win7-exe.cmd   PASS
```

构建产物：

```text
dist\agent-win7-x64\agent.exe  约 5.6 MB
```

额外用本地 mock OpenAI 服务验证了真实 CLI 流程：

- `agent run --yes "create hello.txt"` 成功调用 `write_file` 并写入文件。
- 复现 DeepSeek DSML 首轮输出：现在显示 `assistant> ...`、屏蔽原始标记、
  打印 `[protocol] unsupported tool-call format...`，自动要求模型重试，并在第二轮成功执行工具。
- Windows 10 上检测到 PowerShell 5.1，system prompt 出现 runtime note，
  不再完全被 PowerShell 2.0 提示限制；`/status` 显示 `shell: powershell (detected 5.1...)`。
- 确认提示显示 `always allow "remove-item"`，不再显示内部 key `prefix:remove-item`。

## 16. 风险与限制

- Go 1.20 已停止安全更新，但这是支持 Windows 7 的最后版本。
- PowerShell 2.0 语法能力有限，模型仍可能生成不兼容命令；`win7-compat` / `powershell-2` skills 用于降低概率。
- 命令风险分析是尽力而为，不是安全沙箱。
- 全盘写入风险较高，依赖统一确认、备份和受保护路径降低风险。
- 真实 Windows 7 兼容性需要在目标机上做最终验证。
