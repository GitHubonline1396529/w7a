# w7a 中文操作手册（v0.6.2）

本文档对应 Windows 7 SP1 x86/x64 的 EXE/CLI 版本。v0.6 不再以文档起草、网页摘要
为主要功能，而是把重点放在**操作本机**：读写文件、搜索目录、执行命令、按需加载
技能。

## 1. 安装

1. 将整个 `w7a` 文件夹解压到普通用户可写目录。
2. 复制 `config\w7a.example.json` 为 `config\w7a.json`。
3. 编辑 `config\w7a.json`，至少修改：
   - `base_url`：内网 OpenAI 兼容的 `/v1/chat/completions` 地址
   - `model`：模型名称
   - `api_key`：如果网关需要
4. 64 位 Windows 运行 `w7a64.exe`，32 位 Windows 运行 `w7a32.exe`：

```bat
w7a64.exe chat
```

## 2. 主命令

```bat
w7a64.exe chat
w7a64.exe run "读取当前目录的文件并总结"
w7a64.exe run --yes "在当前目录创建 notes.txt"
w7a64.exe tools
w7a64.exe skills
w7a64.exe skills show win7-compat
w7a64.exe model list
w7a64.exe model use fast
w7a64.exe version
```

说明：

- `w7a run` 是一次性执行。
- `w7a run` 默认非交互；需要确认的操作会被拒绝。只有明确使用 `--yes` 才会自动放行。
- `w7a tools` 列出 8 个本机工具。
- `w7a skills` 只列出技能名称、描述和 `[always]` 标记，不加载全文。

## 3. 聊天内命令

```text
/help
/status
/clear 或 /new
/skills
/skills reload
/skill <name>
/model
/model <name>
/mode
/mode prompt|markdown
/think
/think <level>
/think <style> <level>
/undo
/quit
```

- `/status`：模型、workspace、工具数量、当前历史轮数和字符数。
- `/clear`：清空当前进程内的会话历史。
- `/skills`：列出技能。
- `/skills reload`：重新扫描 `skills\` 目录。
- `/skill <name>`：人工查看某个技能的完整内容（正常使用时模型会自己调用 `read_skill`）。
- `/model <name>`：切换模型配置并写入 `config\w7a.json`。
- `/mode`：查看当前输出模式。
- `/mode prompt|markdown`：切换当前会话的输出模式，不写回配置。
- `/think`：查看当前思考方言与强度。
- `/think off|low|medium|high|max`：设置强度，只在当前会话生效，不写回配置。
- `/think <style> <level>`：同时设置方言，`style` 取值 `deepseek|openai|qwen|glm|custom`。
- `/undo`：恢复当前会话最近一次文件备份。

模型回复会以 `assistant>` 开头，工具状态以 `[tool]` 开头，协议错误以
`[protocol]` 开头，避免把模型的话误认为系统通告。

### 输出格式

控制台没有 Markdown 渲染器。默认模式只是**提示模型用纯文本**，不做显示层转换：

```json
"output": {
  "mode": "prompt"
}
```

- `prompt`（默认）：system prompt 要求纯文本；不加 Markdown 解析器。
- `markdown`：不注入纯文本要求，适合以后接外部渲染工具。

如果你明确要求模型输出 Markdown，控制台会原样显示，可以直接复制。
需要临时切换时用 `/mode prompt` 或 `/mode markdown`。

### 思考（reasoning）

不同端点开启思考和设置强度的字段不一致，w7a 不做推断，按 model profile 显式声明：

```json
"models": {
  "deepseek": {
    "reasoning": {
      "style": "deepseek",
      "effort": "high",
      "replay": "never",
      "verified": false
    }
  }
}
```

- `style` 为空表示关闭，请求体与不支持思考的版本完全一致。
- `effort`：`off`、`low`、`medium`、`high`、`max`，留空表示交给端点默认。
- `budget_tokens`：仅 `qwen` 使用，且必须小于 `max_tokens` 才会下发。
- `replay`：`never`（默认）、`tool_turns_only`、`always`；只有会翻译协议的网关才需要 `always`。
- `verified` 只有在真机发过请求后才改为 `true`；`/status` 会显示 `verified` 或 `unverified`。

思考内容以 `[think]` 前缀显示，不参与工具解析，也不会混进正文。若端点只返回思考、没有正文和工具调用，w7a 会去掉思考字段重试一次，仍失败则给出可操作的错误。DeepSeek 直连已在 Windows 7 实测；其余方言按厂商文档实现，未验证。

## 4. 记忆

v0.6 **默认不加载任何历史会话**。每次启动 `w7a chat` 都是全新会话，进程退出后
历史消失。

单次会话内仍然会控制上下文大小：

- 按完整用户轮次保留最近 `max_turns` 轮；
- 总字符超过 `max_chars` 时，先裁剪旧工具结果，再丢弃最旧轮次；
- 最新一轮永远保留；
- 工具调用和工具结果不会被拆散。

配置：

```json
"memory": {
  "max_turns": 8,
  "max_chars": 24000,
  "max_message_chars": 16000,
  "max_tool_result_chars": 8000,
  "prune_tool_results": true
}
```

如果模型上下文较小，把 `max_chars` 调低，例如 8K 模型可用 6000～12000。

## 5. 工具

| 工具 | 用途 |
|---|---|
| `read_file` | 带行号读取文本；支持 offset/limit；拒绝二进制 |
| `write_file` | 新建、覆盖、追加；覆盖前需要先读；自动备份 |
| `edit_file` | 精确替换；默认要求 old_string 唯一 |
| `list_dir` | 列目录；跳过 `.git`、`node_modules`、`.agent`、`.w7a` |
| `glob` | 按模式找文件，支持 `**` |
| `grep` | 正则或字面量搜索文本 |
| `run_command` | 执行本机命令，默认 PowerShell 2.0 |
| `read_skill` | 按需加载技能全文 |

文件工具优先于 shell。system prompt 会明确要求模型不要用
`echo > file`、`Set-Content`、`Out-File` 或重定向写文件。

## 6. 权限确认

统一确认格式：

```text
[permission] run_command
  tool   : run_command
  shell  : PowerShell 2.0
  cwd    : C:\work
  risk   : high-risk cmdlet "remove-item"
  command:
    Remove-Item -Recurse -Force .\dist
  choices: [y] once  [a] always allow "remove-item" this session  [N] no
>
```

- `y`：本次允许。
- `a`：当前会话内允许同一范围。命令按高风险 cmdlet/前缀区分，文件按目录区分。
- 直接回车或 `n`：拒绝。

确认提示中的 `[a]` 会显示人类可读的范围，例如
`always allow "remove-item"` 或 `always allow write in "D:\work"`，不会显示内部的
`prefix:remove-item` key。

文件操作示例：

```text
[permission] write file
  tool   : write_file
  path   : D:\work\report.txt
  risk   : path is outside the workspace
  backup : yes
  choices: [y] once  [a] always allow write in "d:\work" this session  [N] no
```

## 7. 文件备份与撤销

覆盖或编辑已有文件前，会在 workspace 下创建快照：

```text
.w7a\backups\
```

当前会话中可以用 `/undo` 恢复最近一次快照。快照数量由 `tools.backup_limit`
控制，文件过大时可能跳过备份。

## 8. Skills

Skills 是任务说明和参考资料，目录结构：

```text
skills\
  my-skill\
    SKILL.md
    references\
    scripts\
```

`SKILL.md` 开头：

```yaml
---
name: my-skill
description: 这个技能做什么、什么时候使用。
always: false
---
```

工作方式：

1. system prompt 只注入技能的名称和描述；
2. 模型判断任务匹配后调用 `read_skill`；
3. 工具返回完整 `SKILL.md`、base directory 和资源文件列表；
4. 模型需要时再用 `read_file` 读取 `references\`；
5. 已加载且仍在历史中的技能不会重复注入全文。

`always: true` 的技能正文会每轮内联，只用于短小的关键规则。内置：

- `w7a-tool-call`：精确的工具调用协议和禁止格式；
- `win7-compat`：Win7、路径、编码、权限规则；
- `powershell-2`：PowerShell 2.0 语法和兼容性；
- `file-tools`：文件工具使用规则；
- `windows-admin`：高危管理命令注意事项；
- `skill-authoring`：如何编写技能。

修改技能后执行 `/skills reload`，或重启 agent。

## 9. Shell 与 PowerShell 2.0

默认 shell：

```text
powershell.exe -NoLogo -NoProfile -NonInteractive -EncodedCommand <UTF-16LE base64>
```

使用 `-EncodedCommand` 可以避开 CMD 的多层引号问题。默认不加
`-ExecutionPolicy Bypass`；如确实需要执行 `.ps1`，在配置中开启
`command.execution_policy_bypass`。

切换为 CMD：

```json
"command": {
  "shell": "cmd"
}
```

PowerShell 版本检测：

```json
"command": {
  "powershell_version": "auto"
}
```

- `auto`：启动时检测实际 PowerShell 版本；在 Windows 10 上会提示模型可以使用较新的语法，
  但仍把 Win7/PowerShell 2.0 作为目标兼容基线。
- `2.0`：强制按 Windows 7 PowerShell 2.0 处理。
- `5.1`：强制按 PowerShell 5.1 处理。

如果只是测试文件工具、读取、搜索等能力，当前机器是 Windows 10 不影响结果；但 shell 测试
不能直接代表 Windows 7。Windows 10 的 `powershell.exe` 是 5.1，可能出现 `#< CLIXML`
进度/错误流，这通常不影响命令结果。

Windows 7 自带 PowerShell 2.0，以下内容不要假设可用：

- `Invoke-WebRequest`、`Invoke-RestMethod`
- `ConvertFrom-Json`、`ConvertTo-Json`
- `Get-ChildItem -File`、`-Directory`、`-Depth`
- `Expand-Archive`、`Compress-Archive`
- `Get-FileHash`、`Unblock-File`
- `&&`、`||`、`??`、`?:`
- `$PSScriptRoot`、`$PSCommandPath`
- `[pscustomobject]`

详细对照见 `skills\win7-compat\references\powershell-2.md`。

## 10. 控制台与中文编码

### 控制台代码页

`w7a` 不修改控制台的输入或输出代码页。

- 中文输入保持系统控制台原有的输入法和代码页。
- 不要在启动前或运行期间手动 `chcp 65001`；它会修改输入代码页，可能导致中文输入法失效。
- `w7a` 输出 UTF-8。如果控制台没有使用 UTF-8 输出代码页，中文输出可能显示为乱码。
  这是控制台的限制，不是 `w7a` 的配置项。

### 文本编码

- `read_file` 识别：UTF-8 BOM、UTF-16 BOM、严格 UTF-8、ANSI/GBK。
- 已有文件在 `write_file`/`edit_file` 时优先保持原编码。
- 新文件默认 UTF-8；如果 Win7 记事本必须直接打开中文，可配置：

```json
"tools": {
  "new_file_encoding": "utf-8-bom"
}
```

或：

```json
"tools": {
  "new_file_encoding": "gbk"
}
```

- `run_command` 输出按 UTF-8 → OEM 代码页 → ANSI 代码页 的顺序解码。

## 11. 命令风险

以下情况会要求确认：

- PowerShell 高危 cmdlet：`Remove-Item`、`Move-Item`、`Rename-Item`、
  `Set-Content`、`Add-Content`、`Out-File`、`New-Item`、`Invoke-Expression`、
  `Start-Process`、`Stop-Process`、`Add-Type`、`Set-ExecutionPolicy` 等；
- 外部管理命令：`reg`、`net`、`netsh`、`wmic`、`sc`、`takeown`、`icacls`、
  `diskpart`、`cipher`、`bcdedit`、`shutdown`、`powercfg`、`schtasks`、
  `vssadmin` 等；
- 嵌套 `cmd` / `powershell`、`-EncodedCommand`、`FromBase64String`、
  `ScriptBlock`、`[System.*]::` 等混淆用法；
- PowerShell 文件重定向（`>`、`>>`）。

`blocked_prefixes` 中的命令直接拒绝，不弹确认。

风险分析是尽力而为，不是安全沙箱。不要把 agent 运行在不受信任的输入上。

## 12. 常见问题

### 中文乱码

- 确认控制台字体支持中文。
- 用 `read_file` 查看文件编码；必要时传 `encoding: "gbk"`。
- 新文件需要记事本直接打开时，设置 `new_file_encoding` 为 `utf-8-bom` 或 `gbk`。

### 命令卡住

- 减少超时时间：`run_command` 的 `timeout_seconds`。
- 避免交互式命令；使用 `-NonInteractive` 兼容的参数。
- PowerShell 2.0 不支持的命令会报错；查看 `win7-compat` / `powershell-2` 技能。

### 模型输出 DSML / `<|tool_call>` 等原生格式

这是模型自己的原生工具调用格式，不是 Harness 的 `<tool_call>` 协议。

v0.6 会检测这类情况：

- 不会把原始 DSML 当成最终回答直接结束；
- 会打印 `[protocol] unsupported tool-call format...`；
- 会追加一条 `<tool_error>` 要求模型改用：

```text
<tool_call>
{"name":"tool_name","arguments":{...}}
</tool_call>
```

v0.5.1 起只接受精确的小写 `<tool_call>` / `</tool_call>`，不再接受
Markdown 代码围栏形式的工具调用。围栏、大写标签、DSML 都会被当作协议问题并请求重试。

如果模型持续使用不兼容格式，会达到工具轮次上限后停止。此时可以：
- 换一个更遵循 system prompt 的模型；
- 或使用 `w7a-tool-call` 技能强化协议约束；
- 或在模型侧开启标准 OpenAI function calling。

### 模型不使用文件工具

- 检查 system prompt 是否包含工具列表。
- 明确要求“使用 write_file 创建文件，不要用 echo”。
- 查看 `w7a skills show file-tools` 是否可读。

### 模型反复加载同一个 skill

- 正常情况下历史中已有 `<skill_content>` 时 `read_skill` 会返回短提示。
- 如果历史被记忆裁剪掉，重新加载是允许的。

### 权限被拒绝

- workspace 外的操作需要确认；`w7a run` 需要 `--yes`。
- 保护路径（如 `C:\Windows\System32\config`）会直接拒绝。
- 确认 `tools.workspace` 是否符合预期。

## 13. 安全建议

- 模型回复默认非流式；可通过 `llm.stream` 启用 SSE 传输，但完整响应仍会先解析再显示，不会逐 token 输出。
- 只在可信的内网模型端点使用。
- 不要把 API key、密码写进技能文件。
- 高危操作前阅读确认信息，确认路径和命令。
- 定期检查 `logs\commands.log`。
- 不要把 agent 用于绕过企业安全策略。
