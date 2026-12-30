# w7a 性能提升计划

> 状态：计划 v1（2026-12-14）
> 目标平台：Windows 7 SP1 x64 / x86，Go 1.20.14，单 EXE
> 定位：性能优先。只对 Agent 主循环的**墙钟、token、成功率、内存/启动**负责，不为 UI/交互体验负责。
> 落地完成后：本文档转为技术参考，保留机制、参数、验收口径；删除"现状/差距/排期"等计划性内容，并更新 `docs/architecture.md`。

## 实施进度（2026-12-31）

| 工作项 | 状态 | 备注 |
|---|---|---|
| P0-0 观测 | 部分完成 | usage/缓存字段、每轮与每工具耗时、启动计时、`W7A_PERF=1` 已落地；12 题 DeepSeek 基准待接入 key |
| P0-1a 启动探测 | 完成 | 注册表/PE 版本读取，不再启动 PowerShell；实测启动 2,047ms → 23ms（进程内） |
| P0-1b 命令快路径 | 部分完成 | 保守的 `cmd.exe` 快路径已落地，可用 `command.fast_path=false` 关闭；常驻 PowerShell 待 Win7 PS2 实测后决定 |
| P0-1c 进程与输出 | 完成 | Job Object、`WaitDelay`、头尾缓冲、artifact 落盘 |
| P0-2 输出投影 | 完成 | 头/关键行/尾摘要、read_file 分页、artifact |
| P0-3 热路径 | 完成 | ASCII 快路径、grep 预算/扩展名过滤、无分配 UTF-8 截断、预分配读取 |
| P1-1 上下文经济 | 完成 | token 估算/校准、262144 默认窗口、分块压缩、稳定/动态 system、`max_tokens`、`/context`+`/compact`；DeepSeek 实测待 key |
| P1-2 传输可靠性/SSE | 完成（SSE 默认关闭） | 600s 总超时/60s 头/45s 空闲、429/5xx 重试、400 降级、`finish_reason=length` 细化；SSE/usage 已实现，`llm.stream=false` 默认，待 DeepSeek key 实测后按 profile 开启 |
| P1-3/P2 | 未开始 | 见下文 |

## 0. 性能口径

后续所有优化都以这 8 个指标衡量，避免"感觉快了"：

| 指标 | 说明 | 采集点 |
|---|---|---|
| `startup_ms` | 进程启动到可输入/可执行 | `main` 入口打点 |
| `turn_ms` | 一次用户任务端到端墙钟 | `Agent.RunTurn` |
| `model_ms` / `ttft_ms` | 模型总耗时 / 首 token 延迟 | LLM 客户端 |
| `rounds` | 一次任务的模型往返次数 | Agent 循环 |
| `prompt_tokens` | 每轮输入 token | `usage.prompt_tokens` |
| `cached_tokens` | 命中前缀缓存的 token | 各家 usage 字段归一 |
| `completion_tokens` | 每轮输出 token | `usage.completion_tokens` |
| `tool_ms` | 每个工具调用墙钟 | 工具执行包装层 |
| `pass@1` | 固定基准任务一次通过率 | `bench` |

辅助指标：失败重试次数、协议修复轮数、finish_reason=length 次数、工具输出回灌字符数、32 位进程峰值内存。

**原则：先度量，再优化；每个改动必须能在基准上给出前后对比。**

## 1. 基线（2026-12-14）

### 1.1 实测

测试机为 Windows 10 家庭版（非目标机，仅用于相对比较）：

| 动作 | 耗时 |
|---|---|
| `w7a64.exe version`（不创建 Agent） | 43 ms |
| `w7a64.exe tools`（创建 Agent） | 2,047 ms |
| 空 `powershell -NoProfile -NonInteractive -Command exit` | 1,812 ms |
| 空 `cmd.exe /d /c exit` | 31 ms |

结论：`tools` 的约 2 秒几乎全部来自 `Runtime.DetectPowerShell()` 在启动时拉起 PowerShell（`internal/tools/runtime.go:105`，由 `cmd/w7a/main.go:113` 调用）。每条 `run_command` 又会新起一个 PowerShell（`internal/tools/shell.go:136`）。

**必须在 Win7 SP1 真机/VM 上复测 PowerShell 2.0 的启动成本**，再决定"cmd 快路径"还是"常驻 PowerShell"。

### 1.2 静态基线（代码位置）

| 问题 | 位置 | 后果 |
|---|---|---|
| 非流式：`io.ReadAll` 等完整响应 | `internal/openai/client.go:172-190` | 无 TTFT、无空闲检测、网关 60s 截断即失败 |
| 单一 120s 总超时 | `internal/openai/client.go:102` | 长思考被误杀；卡流要等满 120s |
| 只对空响应/纯思考重试 | `internal/openai/client.go:123-170` | 429/5xx/网络抖动直接作废整轮 |
| 不传 `max_tokens`，忽略 `finish_reason` | `internal/openai/client.go:217`、`agent.go:93` | 思考吃光预算；截断的工具调用被当成坏 JSON |
| 文本 `<tool_call>` 协议 | `internal/agent/prompt.go:36`、`parser.go` | 每次格式错追加 `<tool_error>` 并重走一整轮模型调用 |
| 工具全部串行 | `internal/agent/agent.go:148` | 多文件探查墙钟线性叠加 |
| 字符预算 24k / 8 turns，每轮 `Trim` | `internal/config/config.go:266`、`conversation/conversation.go:53` | 预算与真实 token 偏差大；稳态下每轮前缀都变，缓存失效 |
| 只统计 `Content`，不含 system/tools/reasoning | `conversation/conversation.go:26` | 实际请求远大于预算；`replay` 时 reasoning token 未计入 |
| 工具结果只保留头部 | `internal/tools/fileio.go:114`、`shell.go:279` | 编译/测试错误在尾部被丢，模型重跑或再 grep |
| 每条命令新起 PowerShell | `internal/tools/shell.go:136-207` | 每条命令数百 ms~2s 固定开销 |
| 超时仅 `taskkill /T`，取消不杀树，无 Job Object | `internal/tools/shell.go:146-152` | 孤儿 `go build` 持续抢 CPU/磁盘 |
| `DetectPowerShell` 启动即执行 | `internal/tools/runtime.go:105` | 每次 `chat`/`run`/`tools` 多 ~2s |
| ASCII 也做 ANSI 双探测 | `internal/platform/encoding.go:54-62`、`:123-146` | 每个源文件多两次全量扫描 + 一次分配 |
| grep 无扫描预算、无扩展名过滤 | `internal/tools/grep.go:97-134` | 大仓库/全盘 grep 可能分钟级；二进制也读 |
| `strings.IndexByte(string(data), 0)` | `internal/tools/grep.go:127` | 为找 NUL 复制整个文件 |
| 大量 `[]rune` 转换 | `conversation.go:29`、`fileio.go:118`、`read_file.go:127` | 分配与 GC 压力；上下文变大后放大 |
| `Usage` 解析后未使用 | `internal/openai/client.go:43`、`agent.go` | 无 token/缓存/成本观测 |
| 纯内存会话，无恢复 | `docs/architecture.md:40` | 重启/崩溃后重复探索 |
| 配置字段未生效 | `tools.PruneToolResults`、`tools.MaxSearchResults` | 配置与行为不一致 |

## 2. 对标结论（WIN7Harness）

参考：<https://github.com/MC5lan/WIN7Harness>

### 2.1 值得借鉴

1. **token 预算 + usage 校准 + 分块压缩**
   - `internal/agent/tokenize.go`：CJK 约 1.25 token/char，其余约 3.6 char/token，消息固定开销 8，工具调用 6。
   - `internal/agent/compact.go`：窗口 50% 触发，保留最近消息 + 一条摘要；32 位进程把预算封顶 60k。
   - `internal/agent/engine.go:848`：按 token 倒序装入历史，系统提示与工具定义计入预算。
2. **稳定前缀 / 动态尾部**
   - `internal/agent/prompt.go:86`：S0–S6 稳定段，日期/工作区概览放尾部。
   - 省略历史时使用**固定文案**（`engine.go:891`），避免"省略了多少条"每轮变化打断缓存。
   - `internal/llm/client.go`：支持 Anthropic 风格 `cache_control`，并归一化 DeepSeek/OpenAI 的缓存命中字段。
3. **工具输出投影 + artifact**
   - `internal/tools/summarize.go`：头 20 行 + 关键行（错误/失败/`路径:行号`，去重）+ 尾 30 行，预算 12k 字符。
   - `internal/agent/engine.go:587`：按工具类型投影后压缩，全文落 artifact，回灌只给路径。
4. **SSE + 空闲看门狗 + 有边界的重试**
   - `internal/llm/client.go`：SSE 解析、8MB 流上限、工具参数 1MB 上限、空闲 watchdog。
   - `internal/llm/retry.go`：408/425/429/5xx 与网络错误重试，`Retry-After`，指数退避 + ±25% 抖动；只在未产出内容时重试。
   - 400 自动降级并记住（tools/stream_options/reasoning），下次不再撞同一堵墙。
5. **只读工具并行**
   - `internal/agent/batch.go`：连续只读工具最多 4 路并发，写工具串行，结果顺序保持。
   - `internal/tools/registry.go`：用 `Effects`（read/write/exec/harness-state）+ `ParallelSafe` 描述工具，比单一 bool 更安全。
6. **Shell 进程经济学**
   - `internal/tools/exec_windows.go`：`cmd.exe` + Job Object，超时/取消杀整棵进程树；后台任务补 `WaitDelay`，避免孙进程占住管道。
7. **搜索/读取预算**
   - `internal/tools/fs.go`：扩展名白名单、单文件 2MB、单次扫描 5000 文件 / 32MB / 时间上限；符号链接跳过。
8. **观测与基准**
   - usage、缓存命中、tok/s、TTFT、工具耗时、成本统计；`internal/bench` + `evalrun` 固定任务集。
9. **会话恢复与代码索引**
   - turnlog / `/resume`；Go AST 符号索引 + gzip 缓存 + mtime/脏文件增量。

### 2.2 不照搬

- **不引入** WebView2、插件、Office、浏览器自动化、77 项自检等；与性能优先目标相反。
- **不学** 对每个读过的文件算 SHA-256 做 stale 校验；mtime + size 足够，哈希是拿 I/O 换正确性。
- **不默认 128k 窗口**；按模型配置，项目默认 262k（256k），压缩阈值 60%。
- **不嵌入 1.8MB DeepSeek tokenizer**；先做估算 + usage 校准，固定单模型后再评估。
- **不做 tool-search 懒加载**；8 个工具的目录很小。
- **不在 Win7 机械盘上做隔离工作区子代理**；复制 + 合并成本大概率大于收益。

### 2.3 我们保留的优势

- 5.6MB 静态 EXE、无 UI/WebView/插件，启动与内存 footprint 更小。
- 文本协议可服务任意 OpenAI 兼容端点；原生工具调用只作为可选加速。
- 8 个工具、短说明；上下文固定开销低。
- reasoning "失败一次即记住降级" 的模式（`client.degraded`）应推广到 tools/stream。

## 3. 目标（建议值，首轮基准后校准）

| 指标 | 现状 | 目标 |
|---|---|---|
| `startup_ms`（`w7a tools`） | ~2,047 ms | < 150 ms |
| `startup_ms`（`w7a run` 首条命令前） | ~2,047 ms | < 300 ms |
| 每条 `run_command` 固定开销 | PS 启动 0.3~2s | < 100 ms |
| 长会话前缀缓存命中率 | 接近 0（8 轮后） | > 70% |
| 每任务模型往返 | 基线 | 下降 10~20% |
| 协议修复轮 | 有 | 原生模式下接近 0 |
| `grep` 大仓库扫描 | 无上限 | 2~5×，且有 2s/32MB/5000 文件上限 |
| 工具错误尾部保留 | 丢尾部 | 头 + 关键行 + 尾，全文可追溯 |
| 基准 `pass@1` | 待建立 | 不低于基线，目标 +10% |

## 4. 工作项

编号规则：`P<阶段>-<序号>`。每个工作项包含问题、方案、涉及文件、验收、风险。

### P0-0 观测与基准（先做）

**问题**：`Usage`、`FinishReason` 解析后无人使用；没有基准，无法证明优化。

**方案**

1. 扩展 `openai.Usage`：
   - `PromptTokensDetails.CachedTokens`（OpenAI）
   - `PromptCacheHitTokens` / `PromptCacheMissTokens`（DeepSeek）
   - 统一成 `CachedTokens` / `CacheWriteTokens`，保留原始字段用于排查。
2. Agent 每轮记录：`round`、`model_ms`、`ttft_ms`、`tool_ms`、`prompt/completion/cached`、`finish_reason`、`degraded`、`retries`。
3. 工具包装层记录：`name`、`duration_ms`、`output_chars`、`is_error`、`truncated`。
4. 输出：
   - `/status` 显示最近一轮与会话累计。
   - `W7A_PERF=1` 时追加 JSONL 到 `.w7a/logs/perf.jsonl`；默认关闭，零额外开销。
5. 基准：
   - 新增 `internal/bench`（或 `cmd/bench`），任务放在临时工作区副本里。
   - 10~15 题：单文件 bug ×4、跨文件 ×3、测试修复循环 ×2、搜索/重构 ×2、配置/文档 ×1。
   - 每题记录：`pass@1`、`ms`、`rounds`、`tokens`、`cached`、`tool_calls`、`failed_calls`。
   - 输出 Markdown + JSON；基线存 `docs/bench-baseline-<version>.json`。

**验收**：同一端点、同一模型、温度 0 下重复跑 3 次，指标波动可解释；能对比任意两次提交。

**风险**：基准调用真实 API 有费用；用 `W7A_BENCH=1` 显式开启，默认不跑。

### P0-1 启动与 shell 进程

#### P0-1a PowerShell 探测改为懒加载/缓存

**方案**

- 从 `createAgent()` 移除 `DetectPowerShell()`。
- `w7a tools`、`version` 不触发探测。
- 首次真正需要 shell 时探测；探测结果写入配置（如 `command.detected_powershell_version` + 时间），后续启动直接读。
- system prompt 中的 PowerShell 版本说明在未探测时省略；首次命令后再补。

**涉及**：`cmd/w7a/main.go:108-117`、`internal/tools/runtime.go:105-138`、`internal/agent/prompt.go:23-28`。

**验收**：`w7a tools` < 150 ms；`w7a version` < 50 ms；首条命令仍能正确选择 PS/CMD。

#### P0-1b 命令执行快路径（先测再定）

先在 Win7 SP1 上测 PowerShell 2.0 空启动 10 次取均值。

- 若 < 300 ms：保留现方案，只做 P0-1a。
- 若 ≥ 300 ms：二选一：
  - **A. 常驻 PowerShell**（推荐，保留语义）：每会话一个 `powershell -NoProfile -NonInteractive -Command -`，命令包在 `& { ... }` 子作用域，哨兵分隔输出，每条命令重置 cwd，超时/挂死杀进程并重启。注意 PS2 的 stdin 编码与 `-EncodedCommand` 差异。
  - **B. cmd 快路径**：仅对"纯外部程序 + 无 PS 专有语法"的命令走 `cmd.exe /d /s /c`；判定规则必须保守，误判时回退 PS。需同步调整 `always-on` skills 与提示词。

**验收**：每条简单命令固定开销 < 100 ms；PowerShell 语义命令行为不变；超时/取消后无残留进程。

#### P0-1c Job Object + WaitDelay + 输出头尾

**方案**

- Windows 下为子进程创建 Job Object，设置 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`；超时/取消时 `TerminateJobObject`，`taskkill /T` 仅作兜底。
- `cmd.WaitDelay = 3 * time.Second`（Go 1.20 支持），避免孙进程继承 stdout 导致 `Run()` 永不返回。
- `lockedBuffer` 改为头尾双端缓冲：默认头 8KB + 尾 56KB，中间写 `[... N bytes omitted ...]`；保留 `max_output_bytes` 作为总上限。
- 全文（截断前）落 `.w7a/artifacts/<ts>-run_command.log`，结果里给路径。

**涉及**：`internal/tools/shell.go:140-172,279-315`，新增 `internal/tools/job_windows.go`、`job_other.go`。

**验收**：`go test ./...` 失败时尾部 `FAIL`/错误行可见；`start` 型命令 3 秒内返回；取消后无孤儿进程。

**风险**：Job Object 在已处于其他 Job 的进程上可能失败，必须保留 `taskkill /T` 兜底并记录日志。

### P0-2 工具输出投影与分页

#### P0-2a 通用摘要器

新增 `internal/tools/summarize.go`：

- 预算默认 12k 字符（`run_command`/测试 10k~12k）。
- 行数足够时：头 20 行 + 中间关键行 + 尾 30 行。
- 关键行标记：`error`、`错误`、`fatal`、`panic`、`fail`、`失败`、`cannot`、`not found`、`warning`、`undefined`、`timeout`、`超时`，以及 `路径:行号`。
- 关键行去重，最多 120 行；超出预算硬截断兜底。
- 单行超长（JSON/base64）时按字符窗口取头尾，不按行切碎。

#### P0-2b 按工具投影

- `run_command` / 测试：优先保留编译错误、`FAIL`、`panic`、`file:line`、最后 N 行。
- `grep`：相同行去重，按文件分组；保留命中计数。
- `list_dir` / `glob`：数量过多时按目录聚合 + 计数。

#### P0-2c artifact 落盘

- 目录 `.w7a/artifacts`（与 `.w7a/backups` 同级）。
- 只在输出被截断时落盘；文件名含时间戳与工具名；回灌文本附路径。
- 不新增工具：用 `read_file` + `offset/limit` 读取；路径在工作区内，无需额外授权。

#### P0-2d read_file 分页

- 先按 `max_read_chars` 计算能放下的行数，再输出；返回头里写 `lines="a-b/total"` 与 `next_offset=b+1`。
- 避免"全部行 split 后再整体截断"。
- 行截断用 UTF-8 边界扫描，不逐行 `[]rune`。

**验收**：任何工具结果都不再"只留头部"；测试失败尾部必现；`read_file` 截断时模型能直接拿到正确 `offset`。

### P0-3 热路径

1. **编码快路径**（`internal/platform/encoding.go`）
   - `Decode`：有效 UTF-8 且无高位字节（< 0x80）→ 直接返回 UTF-8，不做 ANSI 探测。
   - 有效 UTF-8 且有高位字节：先判断 CJK；仍需 ANSI 兜底时只做一次。
   - `DecodeCommandOutput` 同理。
2. **grep**（`internal/tools/grep.go`）
   - `bytes.IndexByte(data, 0)` 替代 `string(data)`。
   - 扩展名白名单（代码/文本/配置），跳过明显二进制与大文件（> 2MB）。
   - 扫描预算：最多 5000 文件 / 32MB / 2 秒，超限返回 `truncated` 提示。
   - 字面量搜索先走 `bytes.Index` 快路径；正则再按行匹配。
   - `strings.Builder.Grow` 预留。
3. **UTF-8 截断**
   - 新增 `truncateUTF8(s string, maxRunes int)`，按边界扫描，不分配 `[]rune`。
   - 替换 `conversation.Chars`、`fileio.truncateRunes`、`read_file.truncateLine`、`grep` 输出截断。
4. **读取**
   - `readFileLimited` 按已知大小预分配；避免 `io.ReadAll` 反复扩容。

**验收**：在仓库规模 ×10 的测试目录上，grep 墙钟下降 ≥ 2×；ASCII 文件读取无 ANSI 分配（用 `go test -bench` 证明）。

### P1-1 上下文经济（最高杠杆）

#### P1-1a token 估算与校准

新增 `internal/agent/tokens.go`：

- CJK（Han/假名/韩文/全角）约 1.25 token/char；其余约 3.6 char/token。
- 每条消息固定 +8；工具调用 +6；图片按 800 粗估（当前无图片，预留）。
- 收到 `usage.prompt_tokens` 后计算 `ratio = 真实/估算`，限制 0.5~2.0，EMA 平滑（如 0.5）。
- 导出 `EstimateTokens`、`EstimateMessagesTokens`，供 `/status`、压缩、工具预算共用。

#### P1-1b 预算与压缩

- 配置新增（`internal/config`）：
  - `memory.context_window`（按模型 profile 可覆盖；默认 262144，即 256k）
  - `memory.compact_at`（默认 0.6）
  - `memory.compact_keep`（默认 12 条）
  - `max_output_tokens`（顶层默认 4096，profile 可覆盖；实际取 `min(config, window/3)`）
- 预算 = stable system + dynamic system + 工具定义 + 历史 + 预留输出。
- 构建上下文时从后往前累加；不每轮 `Trim`。
- 达到 `compact_at` 才压缩：早期对话摘要成一条固定前缀的消息 + 保留最近 N 条；摘要失败后退避 2 分钟。
- 历史被裁剪时插入固定文案的省略提示，不带"省略了多少条"。
- 对齐消息边界：不能把 assistant(tool_calls) 与 tool 结果切开。

#### P1-1c system 稳定段 / 动态段

- 稳定段：身份、工具协议、输出格式、工具说明、always skills、项目约定。
- 动态段：日期、工作区概览、运行时 PS 版本、当前任务状态。
- 动态段放尾部；日期变化只影响尾部。
- 可选：对已知支持的网关给稳定 system 加 `cache_control`；未知网关保持纯字符串，400 后记住并关闭。

#### P1-1d reasoning 与缓存

- 默认 `replay=never`，保持历史前缀稳定。
- 若开启 replay，只对最近一轮保留 `reasoning_content`，并计入 token 预算。
- `/status` 显示：估算 token、校准比例、最近一次缓存命中、前缀变化次数。

**验收**：长会话（> 20 轮）缓存命中 > 70%；同一基准任务 token 总量下降；上下文不再因 8 轮硬切而丢关键文件信息。

**风险**：32 位进程地址空间；摘要调用本身消耗 token；摘要质量不足导致丢决策。缓解：窗口封顶、摘要模板固定包含"已改文件/未解决问题/关键命令"。

### P1-2 SSE、超时与重试

> 实现状态：P1-2a 传输可靠性（超时拆分、重试、400 降级、`finish_reason=length` 细化）已完成；P1-2b SSE 解析与 usage/TTFT 已实现并测试，但默认 `llm.stream=false`，待 DeepSeek 真实 key 验证后再按模型 profile 开启（`tools` 降级位预留给 P2-1）。

**方案**

1. `openai.Client` 增加流式接口（保留非流式作为降级）：
   - SSE 解析：多行 `data:` 拼接、空行分事件、`[DONE]`、`usage` chunk、工具调用 delta（为 P2 预留）。
   - 行缓冲 1MB、单流总量 8MB、工具参数 1MB 上限。
   - 逐块追加用 `strings.Builder`，不做跨块 rune 切片；Unicode 截断只在完整事件后处理（避免 v0.5 的下标越界）。
2. 超时拆分：
   - 连接/响应头超时（复用 Transport）
   - 空闲超时（默认 45s，收到任意字节重置）
   - 总超时（默认 10 分钟，长任务可配）
3. 重试：
   - 408/425/429/5xx + 可重试网络错误；x509/证书错误不重试。
   - `Retry-After` 优先；指数退避 + ±25% 抖动；最多 3 次。
   - 流式只在"尚未产生内容"时重试；非流式可安全重试。
4. 400 降级：
   - 依次尝试去掉 `stream_options`、`tools`、reasoning 字段；成功后记住能力位，后续请求直接走可用形态。
5. `finish_reason=length`：
   - 若工具调用被截断：丢弃该调用，提示模型用更短参数/拆步重试。
   - 若正文被截断：可选自动续写一次，或明确告知用户/模型。

**验收**：模拟 10 秒静默流在空闲超时内中止；429 后自动重试成功；长思考任务不再被 120s 总超时误杀；Unicode 分块测试全绿。

**风险**：流式解析复杂；必须保留非流式回退开关 `llm.stream=false`。

### P1-3 只读工具并行

**方案**

- `tools.Spec` 增加 `Effects`（read/write/exec/harness-state）与 `ParallelSafe`；或先用 `ReadOnly bool` + `ParallelSafe bool`。
- Agent 循环把连续 `ParallelSafe` 调用分段，信号量 2~4 路并发；写工具、exec、需要确认的调用串行。
- 结果按下标回填，顺序与模型输出一致。
- `Prompter` 加互斥，避免并发弹确认。
- 每个 goroutine 做 panic 恢复；记录 `tool_ms`。

**验收**：5 个 `read_file` 的墙钟接近单次最大值而非累加；结果顺序与串行完全一致；确认流程不并发。

**风险**：Win7 机械盘随机 I/O 可能让并行变慢；默认 2 路，可配置，基准验证后再调。

### P2-1 原生工具调用（自动模式）

**方案**

- 配置 `llm.api_mode = auto|native|text`，默认 `auto`。
- `native`：
  - 由 `tools.Spec` 生成 JSON Schema（或手写 schema，避免反射开销）。
  - 请求带 `tools` + `tool_choice:auto`。
  - 解析 `tool_calls`（index/id/name/arguments 增量），构造 assistant(tool_calls) + role=tool/tool_call_id 消息。
  - system prompt 省略 XML 协议与 `w7a-tool-call` 常驻 skill，省 token。
- `auto`：
  - 首次尝试 native；400/空响应/无法解析时降级 text，并**记住**该端点能力（会话内）。
  - 已知不支持的本地端点可直接配置 text。
- 保留 text 作为任意 OpenAI 兼容端点的兜底。
- 工具定义 token 计入预算（P1-1b）。

**验收**：基准任务协议修复轮接近 0；`pass@1` 不低于 text 模式；切到任意不支持 tools 的端点仍可工作。

**风险**：schema 比文本说明更贵；部分网关对 `tool_choice` 挑剔。必须保留自动降级与开关。

### P2-2 会话恢复

**方案**

- 追加式 JSONL：`session_start` / `user` / `assistant` / `tool_call` / `tool_result` / `usage` / `turn_end`。
- 每条记录带时间、轮次、token；崩溃后用 `/resume` 重建，缺失的工具结果标记"结果未知"。
- 默认写 `.w7a/sessions/<id>.jsonl`；异步写、合并、退出 flush（参考对方 convSaveQueue 的思路，但不要在主线程做 gzip）。
- 启动不自动加载全部会话；`/resume` 或 `--resume` 显式恢复。

**验收**：强杀进程后 `w7a --resume` 能继续最近一轮；恢复后不重复执行已完成的工具调用。

**风险**：写盘影响主循环；必须异步 + 有界队列；32 位下限制单文件大小。

### P2-3 Go 代码索引 / repo_map

**方案**

- `internal/codeidx`：
  - Go 文件用 `go/parser` 提取 package、类型、函数/方法签名、常量/变量。
  - 其他文本文件用轻量正则提取 `class/def/func/struct/interface`。
  - 缓存 gzip JSON；按 mtime + size + 脏文件增量更新（工具写入后标记脏）。
- 工具 `repo_map`：
  - 输出目录树 + 每文件符号摘要 + 入口/配置/测试位置；按 token 预算截断。
  - 作为**可选工具**，只在 native 工具目录中按需出现，或默认加入（8+1 个）。
- 可选 `code_search`：按符号名/前缀搜索索引，避免 grep 全仓。

**验收**：基准中"先 glob 再读多个文件"的探索轮减少 1~2 轮；冷/热索引构建时间可接受。

**风险**：索引内存与 32 位地址空间；先限制文件数与单文件大小。索引过期会误导模型，必须提供 `repo_map(refresh=true)`。

## 5. 基准与回归

### 5.1 任务集

固定 12 题，放在 `internal/bench/testdata`：

| 类型 | 数量 | 例子 |
|---|---|---|
| 单文件 bug | 4 | 边界条件、类型转换、JSON tag、字符串归一化 |
| 跨文件 | 3 | 配置默认值传播、接口实现补齐、错误传播 |
| 测试修复循环 | 2 | 先跑测试定位，再改，再跑 |
| 搜索/重构 | 2 | 改名、提取函数、批量替换 |
| 配置/文档 | 1 | 修改 example/config、补充 README 命令 |

每题要求：初始测试失败、目标测试通过、禁止修改测试与 `go.mod`。

### 5.2 运行口径

- 同一端点、同一模型；温度 0（不支持则固定 seed/参数）。
- 每题复制到临时工作区，避免互相污染。
- 冷启动、热启动各一轮；记录 `startup_ms`。
- Win7 SP1 x64 VM（2 vCPU / 4GB）为主；x86 版本至少跑一遍内存与启动。
- 重复 3 次取中位数；失败任务保留日志与最后一轮上下文摘要。

### 5.3 对比方式

- 每次合并前跑基线任务集，生成 `docs/bench-<version>.json`。
- 对比脚本输出：通过率、总 ms、总 token、平均轮数、缓存命中、工具耗时分布。
- 回归阈值：`pass@1` 不得下降；`turn_ms` 或 token 任一项下降 ≥ 10% 才值得保留复杂改动。

## 6. 兼容性与回滚

新增能力全部走配置开关，默认值保持当前行为，直到基准证明新路径更优：

| 开关 | 默认 | 说明 |
|---|---|---|
| `command.shell` | `powershell` | 保持现状；cmd 快路径另设 `command.fast_path` |
| `command.fast_path` | `true` | 简单外部命令走 `cmd.exe`；含 PowerShell 语法时自动回退 |
| `W7A_PERF` | 未设置 | 写 `.w7a/logs/perf.jsonl` |
| `W7A_NO_STARTUP` | 未设置 | 关闭启动耗时输出 |
| `llm.stream` | `false`（默认关闭） | 可全局或按模型 profile 开启；失败可回退非流式，待真实 key 验证后再默认开启 |
| `llm.api_mode` | `auto` | native 失败自动 text |
| `memory.token_budget` | `true`（P1 后） | 关闭则回到字符预算 |
| `memory.compact_at` | `0.6` | 压缩阈值 |
| `tools.parallel_reads` | `2` | 0 表示串行 |
| `tools.summarize_output` | `true` | 关闭则原样（仍受总上限） |

回滚原则：每个 P0/P1 项独立提交；开关关闭时行为与当前版本一致；保留旧函数与测试，直到基准确认。

## 7. 里程碑

| 里程碑 | 内容 | 退出条件 |
|---|---|---|
| M0 可度量 | P0-0 | 基准可跑；`/status` 有 token/耗时；基线 JSON 入库 |
| M1 固定开销 | P0-1、P0-2、P0-3 | 启动 < 150ms；每条命令 < 100ms；错误尾部保留；grep 有预算 |
| M2 上下文 | P1-1 | 长会话缓存 > 70%；token/任务下降；轮数不升 |
| M3 传输 | P1-2、P1-3 | 无 120s 挂死；429 可恢复；多读并行 2× |
| M4 协议与恢复 | P2-1、P2-2、P2-3 | 协议修复轮≈0；可 resume；repo_map 减少探索轮 |

建议顺序：M0 → M1 → M2 → M3 → M4。M1 的内部顺序：P0-1a（启动）→ P0-1c（输出头尾）→ P0-3（编码/grep）→ P0-2（投影/分页）。

## 8. 待决问题

1. **基准端点**：DeepSeek V4.1 Flash 真实 API（可测缓存与真实 token，有费用）还是本地模型（只测墙钟/轮数）？建议两者都要：本地跑回归，API 跑发布前基线。
2. **兼容性承诺**：默认 `api_mode=auto`（先 native 后降级）是否可接受？还是继续 text 优先、native 仅手动开启？
3. **常驻 PowerShell**：是否接受"会话级常驻进程 + 超时重启"的复杂度？如果 Win7 PS2 启动 < 300ms，可以不做。
4. **目标上下文窗口**：已按用户决定默认 262144（256k），按 profile 可覆盖；后续用 DeepSeek 基准观察缓存命中与成本再调。

## 9. 附录：关键参考位置

### 本项目

- 启动/运行时：`cmd/w7a/main.go`、`internal/tools/runtime.go`
- LLM 客户端：`internal/openai/client.go`、`reasoning.go`
- Agent 循环：`internal/agent/agent.go`、`prompt.go`、`parser.go`
- 历史：`internal/conversation/conversation.go`
- 工具：`internal/tools/{grep,glob,read_file,fileio,shell,backup}.go`
- 编码：`internal/platform/encoding*.go`
- 配置：`internal/config/config.go`

### WIN7Harness

- 上下文：`internal/agent/{tokenize,compact,prompt,engine}.go`
- 传输：`internal/llm/{client,retry,usage}.go`
- 工具并行：`internal/agent/batch.go`、`internal/tools/registry.go`
- 输出投影：`internal/tools/summarize.go`、`internal/agent/engine.go`
- Shell：`internal/tools/exec_windows.go`
- 搜索预算：`internal/tools/fs.go`
- 索引：`internal/codeidx/`
- 基准：`internal/bench/`、`cmd/evalrun`

## 10. 落地后的文档处理

全部里程碑完成后：

1. 将本文状态改为"技术参考"，删除第 1 节"基线"中已修复的问题，保留实测口径与目标值。
2. 把第 4 节改成"机制说明"：每项保留最终参数、开关、失败回退、验收方法。
3. 在 `docs/architecture.md` 增加"性能与预算"章节，链接本文。
4. 在 `README.zh_CN.md` 的项目文档列表中加入本文。
5. 基准基线文件长期保留，作为后续回归对照。
