# 实施计划：思考（reasoning）支持

> 配套阅读：`note.md`（差异矩阵与设计备忘）。本文件只回答两件事：**怎么做**，以及**为什么“250~350 行”和“1~2 天”并不矛盾**。

## 0. 先解释难度口径

之前出现两个数字，看起来互相打脸，其实是两种不同的度量：

- **250~350 行**：只算“把参数拼进请求体 + 把响应里的思考取出来”的代码量（P1+P2）。
- **1~2 天**：只算“单一形态跑通”的端到端时间（P0+P1，最多加一个第二方言）。
- **约一周**：算上多方言矩阵、回传策略、`<think>` 剥离、超时/流式、测试。

差在哪里：这个功能的**写代码**很小，**验证**很大。四家对标项目（ZeroClaw / DeepSeek Harness / OpenCode / AstrBot）的代码行数都不多，但都花了大量注释和决策记录去描述“某家会 400、某家会静默忽略、某家必须回传”，而不是描述“怎么多写几行 JSON”。w7a 现在的 LLM 层只有 132 行（`internal/openai/client.go`），加 300 行等于把它翻三倍，所以体感上“很大”，但它仍然是一个单文件的适配层。

一句话：**难度不在实现，在失败模式**。失败大多是静默的（2xx、没有思考、也没有报错），所以时间花在“怎么知道它生效了”。

## 0.1 实施分支（先做这一步）

所有实现都在新分支上进行，`main` 保持现状：

```powershell
git switch -c wip/w7a-rewrite
```

注意：切换时工作区已有大量未提交改动（仓库重写）。这些改动的处理方式二选一：

- 已采用：把它们作为基线提交到 `wip/w7a-rewrite`（`backup/` 不入库），后续思考功能直接在该分支继续。
- 备选：把 `main` 保持在重写之前的状态，思考功能另开 `feat/reasoning`。

之后所有提交只在这个分支；P2 的 Win7 构建也从该分支出包，验收通过后再合回 `main`。

## 1. 范围与不做的部分

做：

- 配置里按 model profile 声明思考档位与方言。
- 请求体按方言注入思考参数。
- 响应里取出思考内容，只在终端展示，不混进工具解析。
- 会话内 `/think` 切换，`/status` 显示当前档位。
- 历史回传策略（默认保守）。

不做（第一版）：

- 不自动对 400 重试降级（会双计费，且掩盖配置错误）。
- 不做各家的“思考预算”智能换算（只支持显式 `budget_tokens`）。
- 不引入任何依赖、不用官方 SDK。
- 不改 Go 版本（1.20.14 / Win7，见 `scripts/build.cmd`）。

## 2. 分阶段计划（每阶段独立可验收）

| 阶段 | 内容 | 代码量 | 时间 | 验收 |
|---|---|---|---|---|
| P0 探路 | 用 curl/临时脚本对目标网关发一次带 `reasoning_effort` 和一次带 `thinking` 的请求 | 0 | 0.5–1 小时 | 明确目标端接受哪种、返回哪个字段 |
| P1 单方言跑通 | 配置 + 请求注入 + 响应解析 + 终端展示 + `/think` | ~150 行 | 3–5 小时 | 真机看到思考文本，工具循环不回归 |
| P2 方言矩阵 | 4~6 种方言 + `extra_body` + `budget/max_tokens` 联动 | ~120 行 | 4–6 小时 | 每种方言的请求体快照测试通过 |
| P3 回传与安全 | 历史回传策略、`<think>` 剥离、解析防护 | ~80 行 | 2–4 小时 | 思考区里的 `<tool_call>` 不会被执行 |
| P4 超时/流式（可选） | SSE 或按档位放大超时 | ~100 行 | 0.5–2 天 | high/max 不再撞 120 秒 |
| P5 测试与文档 | `httptest` 表格测试、示例配置、帮助文本 | ~150 行 | 3–5 小时 | 离线可跑，不依赖真机 |

对应关系：

- **1 天** = P0 + P1（单一方言，比如 DeepSeek 或 OpenAI）。
- **2 天** = P0 + P1 + P2 + P3，不含流式。
- **一周** = 全矩阵 + P4 + P5 + 每家真机验证。

## 3. 具体设计

### 3.1 配置

`internal/config/config.go`：

- `ModelProfile`（第 28 行）增加 `Reasoning ReasoningConfig`。
- 顶层 `Config` 增加同名默认值，`ResolveModel`（第 360 行）里做“profile 覆盖顶层”。
- `Default()`（第 108 行）给零值：`style: ""`（=关闭）、`effort: ""`、`show: true`。

```go
type ReasoningConfig struct {
    Style       string                     `json:"style"`        // openai|deepseek|qwen|glm|anthropic|openrouter|ollama|custom
    Effort      string                     `json:"effort"`       // off|low|medium|high|max
    BudgetTokens int                       `json:"budget_tokens"`
    MaxTokens   int                        `json:"max_tokens"`
    Show        *bool                      `json:"show"`
    Replay      string                     `json:"replay"`       // never|tool_turns_only|always
    ExtraBody   map[string]json.RawMessage `json:"extra_body"`
}
```

要点：

- `style` 必须显式写。**不根据 base_url 或模型名自动猜**，猜错的表现是静默不思考，比报错更难查。
- `show` 用指针，区分“没配”和“配了 false”。
- `extra_body` 用 `json.RawMessage`，合并进请求体时显式字段优先（对齐 ZeroClaw 的 `request_extra_body` 行为）。

### 3.2 请求

`internal/openai/client.go`：

- `chatRequest`（第 38 行）增加可选字段：`ReasoningEffort *string`、`Thinking json.RawMessage`、`EnableThinking *bool`、`ChatTemplateKwargs map[string]any`、`MaxTokens int`、`ExtraBody map[string]json.RawMessage`。
- 用一个 `applyReasoning(body map[string]any, rc config.ReasoningConfig)` 把“规范档位 → 方言字段”翻译出来，再统一 `json.Marshal`。

方言表（第一版只做这些）：

| style | off | low/medium/high/max |
|---|---|---|
| `openai` | `reasoning_effort:"none"`（模型不支持则 omitted） | `reasoning_effort:<level>` |
| `deepseek` | `thinking:{"type":"disabled"}` | `thinking:{"type":"enabled"}` + `reasoning_effort:<level>`（若该模型有档位） |
| `qwen` | `enable_thinking:false` | `enable_thinking:true`（强度靠 `budget_tokens`，没有档位就只开不调） |
| `glm` | `thinking:{"type":"disabled"}` | `thinking:{"type":"enabled"}` |
| `anthropic`（经网关） | 不发 | `thinking:{"type":"enabled","budget_tokens":N}` |
| `openrouter` | `reasoning:{"effort":"none"}` | `reasoning:{"effort":"high"}` |
| `custom` | 全靠 `extra_body` | 全靠 `extra_body` |

约束：

- `budget_tokens > 0` 时，必须同时给 `max_tokens`，且保证 `budget < max_tokens`；否则不发预算（对齐 ZeroClaw / OpenCode 的 fit 行为）。
- 开启思考时，**不发送 temperature**（推理模型拒绝非默认值）。当前 `Temperature` 是 `omitempty`，天然满足。
- 不做“400 后换参数重发”。

### 3.3 响应

- `chatResponse`（第 44 行）的 `message` 增加 `ReasoningContent string`、`Reasoning string`、`ReasoningDetails []json.RawMessage`。
- `Chat`（第 67 行）返回值从 `string` 改成 `Reply{Content, Reasoning, FinishReason, Usage}`；只有 `agent.send`（`internal/agent/agent.go:180`）一处调用，改动面很小。
- 提取顺序：结构化字段优先 → 否则从 `content` 里剥 `<think|thinking>...</...>`（对齐 AstrBot）→ 剩余文本才是 `Content`。
- 剥完为空、但原本有思考：视为“只有思考没有回答”，走一次协议修复提示，不要当成空回复结束。

### 3.4 展示

`internal/agent/agent.go:82` 之后、解析工具前：

```go
if reply.Reasoning != "" && a.Config.Reasoning.ShowOr(false) {
    fmt.Fprintf(a.Out, "[think] %s\n", truncate(reply.Reasoning, 400))
}
```

- 思考只打印，不进入 `Conversation.Add` 的 `Content`。
- 打印放在工具解析之前，这样用户能看到“它在想什么”，但工具执行只依赖 `Content`。

### 3.5 工具安全

`internal/agent/parser.go:36` 之前强制剥离：

- `ParseToolCalls` 的输入必须是“已剥思考”的 `Content`，不能是原始 `answer`。
- 即使剥完为空，也要跑一次 `DetectUnsupportedToolSyntax`，避免思考区里的 `<|tool_call` 触发误报。
- 新增一条单测：`<think><tool_call>{"name":"shell"...}</tool_call></think>最终回答` 必须解析出 0 个调用。

### 3.6 历史回传

`note.md` 原稿写“思考不写历史”，需要修正：对直连 DeepSeek 成立，对**会翻译协议的网关**不成立（不回传会导致签名重建失败、会话静默分叉）。

建议做法（改动最小）：

- `openai.Message` 增加 `ReasoningContent string json:"reasoning_content,omitempty"`。
- `Conversation` 照常存，但 `Chars()` 只算 `Content`；裁剪时优先丢 `ReasoningContent`。
- 发送时按 `Replay` 过滤：`never` 一律不带；`tool_turns_only` 只在本轮有工具调用时带；`always` 全带。默认 `always`。

## 4. 命令与界面

`cmd/w7a/main.go` 的命令 switch（第 139–199 行）加：

- `/think`：显示当前 style/effort。
- `/think <off|low|medium|high|max>`：改当前会话。
- `/think <style> <level>`：同时改方言。
- 帮助文本（第 430–450 行区域）补三行。

`/status`（`agent.go:189`）增加一行：`reasoning: deepseek/high (show, replay=always)`。

## 5. 测试策略（不依赖真机）

`internal/openai/reasoning_test.go`：

- 表格驱动：style × level → 期望请求体 JSON 片段（用 `httptest.Server` 抓 body，断字符串包含，不整段比对，避免字段顺序噪音）。
- 响应解析：`reasoning_content` / `reasoning` / 内联 `<think>` 三种形态。
- 预算边界：`budget >= max_tokens` 时不下发预算。
- 回传：三种 `Replay` 值下的 messages 快照。

`internal/agent/parser_test.go`：

- 思考区内的工具调用不执行。
- 思考区外的工具调用照常执行。

## 6. 风险清单

| 风险 | 表现 | 处理 |
|---|---|---|
| 参数被静默忽略 | 2xx，无思考，无报错 | P0 探路 + `/status` 显示，不猜 |
| 参数被拒绝 | 400 | 不自动降级；报错里原样带出响应体 |
| 非流式超时 | 120 秒后失败 | P4；或 high/max 档提示“改用流式” |
| 双重计费 | 重试一次思考请求 | 禁止自动重试 |
| 网关签名 | 会话分叉、偶发 400 | `Replay=always` 默认 |
| 思考占用历史预算 | 上下文被挤掉 | `Chars()` 不计思考，裁剪先丢思考 |
| Win7/Go 1.20 | 新 API 不可用 | 只用 `encoding/json`、`net/http`；不用 `maps`/`slices` |
| 许可证 | 直接搬 AGPL 代码 | AstrBot 仅作行为参考；Go 参考用 MIT 的 langchaingo / deepseek-go |

## 7. 对标结论（详细见 note.md）

- **ZeroClaw**（`crates/zeroclaw-providers/src/compatible.rs`）：把差异拆成 `reasoning_effort_passthrough` / `thinking_passthrough` / `extra_body` / `replay_assistant_reasoning` 四个开关，默认保守、显式放开。**这是本方案的主要蓝本**。
- **DeepSeek Harness**：`compat.thinkingFormat` 枚举（deepseek / openrouter / zai / qwen / qwen-chat-template / baseten），档位按模型声明，`off` 是三态。**方言表照它的分类来**。
- **OpenCode**（`packages/core/src/variant.ts`）：把能力归一成 `effort` / `toggle` / `budget_tokens` 三种控件；`DEFAULT_CHUNK_TIMEOUT_MS = 900_000`。**`/think` 的档位校验照它**。
- **AstrBot**（`openai_source.py`）：按字段存在性区分空串/null、正则剥 `<think>`、DeepSeek v4 必须回传空串、MiMo 不回传即 400。**只作行为规格，AGPL 不搬代码**。
- **可直接引用的 Go 实现**：`tmc/langchaingo`（MIT，`llms/reasoning.go` 的 `ThinkingConfig` 结构可照抄）、`cohesion-org/deepseek-go`（MIT，`thinking` + `ExtraFields` 合并约 20 行）。

## 8. 建议的第一个 PR

只做 P0 + P1，锁定 **一种方言**（建议目标网关实际使用的那家）：

0. 在 `wip/w7a-rewrite` 上工作（说明见 §0.1），后续提交只落在这个分支。
1. 配置结构 + 默认值 + profile 覆盖。
2. `Chat` 返回 `Reply`，解析 `reasoning_content`。
3. `[think]` 打印 + `/think` 命令。
4. 一个 `httptest` 测试 + 一个真机手测记录。

预计 4–6 小时，产出一个能看的垂直切片；方言矩阵和回传策略放到第二个 PR。
