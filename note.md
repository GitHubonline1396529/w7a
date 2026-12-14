# 笔记：OpenAI 兼容接口的“思考”功能

> 记录日期：2026-12-14
> 范围：w7a 当前使用的 `/chat/completions` 纯文本协议
> 注意：这一领域的参数名和枚举值变化很快，下文形态是归纳，不是标准。落地前应以各家当时的文档和真实探测结果为准。

## 0. 结论

“OpenAI 兼容”只保证三件事：`messages` 能发进去、`choices[].message.content` 能拿出来、鉴权走 Bearer。思考功能是各家在协议边缘自行扩展的，**请求参数、强度语义、响应字段、多轮回传规则四层都不统一**。兼容性比 tool calling 更差：tool calling 至少有 `tool_calls` 这个事实标准，思考没有。

对 w7a 来说，传输层改动很小（手写 JSON、无 SDK），真正的成本在适配矩阵、内联思考标签、超时/流式，以及“200 但字段被网关吞掉”的静默失败。

## 1. 请求侧：至少四类形态

| 形态 | 典型写法 | 谁在用 |
|---|---|---|
| 枚举档位 | `"reasoning_effort": "low"` | OpenAI、Azure、部分网关、Gemini 兼容层 |
| 开关 + 预算 | `"enable_thinking": true`、`"thinking_budget": 8192` | Qwen/百炼、SiliconFlow、vLLM、SGLang |
| 嵌套对象 | `"thinking": {"type": "enabled"}` | GLM/智谱；部分 DeepSeek 新版接口 |
| 推理对象 | `"reasoning": {"effort": "high", "max_tokens": 8192}` | OpenRouter 及其聚合层 |
| 模板参数 | `"chat_template_kwargs": {"enable_thinking": true}` | llama.cpp、部分 vLLM 部署 |
| 选模型 | `deepseek-reasoner` vs `deepseek-chat` | DeepSeek 早期形态 |

几个容易踩的点：

- `enable_thinking` 有的放在顶层，有的必须放 `chat_template_kwargs` 里。取决于网关和推理引擎版本，没有统一判断方法。
- Anthropic 原生协议不是 OpenAI 兼容。w7a 只可能通过网关（LiteLLM、OpenRouter、各类 router）间接访问，此时字段是网关映射的，不要按 Anthropic 原生文档假设。
- Ollama 的 `/v1/chat/completions` 对思考参数支持不稳，原生 `/api/chat` 的 `think` 才可靠。若要认真支持，需要单独一条请求路径。
- 代理网关（OneAPI/NewAPI 等）常见行为是**静默丢弃不认识的字段**：HTTP 200、无报错、也没有思考。比 400 更难发现。

请求体形态示例：

```jsonc
// OpenAI 风格
{"model":"m","messages":[...],"reasoning_effort":"high"}

// Qwen / vLLM 风格
{"model":"m","messages":[...],"enable_thinking":true,"thinking_budget":8192}
{"model":"m","messages":[...],"chat_template_kwargs":{"enable_thinking":true}}

// GLM 风格
{"model":"m","messages":[...],"thinking":{"type":"enabled"}}

// OpenRouter 风格
{"model":"m","messages":[...],"reasoning":{"effort":"high","exclude":true}}

// Anthropic 经网关
{"model":"m","messages":[...],"thinking":{"type":"enabled","budget_tokens":8192}}
```

## 2. 强度语义：枚举和预算是两种东西

- **枚举档位**发给模型侧调度，不保证可解释为 token 数。常见集合：`minimal/low/medium/high`，个别有 `xhigh`；个别模型（Gemini 兼容层）只有 `low/high`。
- **token 预算**是上限，不是目标。模型可能用不完，也可能被 `max_tokens` 截断。
- 约束关系：Anthropic 体系要求 `budget_tokens` 小于 `max_tokens`，且有最小值（常见 1024）；预算过大时还要同步抬高 `max_tokens`。
- **w7a 现在根本不发送 `max_tokens`**（见 `internal/openai/client.go` 的 `chatRequest`）。开启思考后这可能造成两种问题：服务端默认输出上限太小，思考被截断；或者预算与默认上限冲突。需要显式控制。
- 无法“关闭”的模型：OpenAI 部分推理模型默认开启，只能降到最低档；`temperature`/`top_p` 在思考开启时可能被忽略或直接报错。
- 强度到预算的映射只能是启发式，例如 low≈2k、medium≈8k、high≈24k、max≈48-64k，然后按模型上限钳制。这个映射应可配置，不要写死。

## 3. 响应侧：思考内容有四种落点

1. **独立字段 `reasoning_content`**：DeepSeek、Qwen、GLM、vLLM（配了 reasoning parser 时）。
2. **独立字段 `reasoning`**：OpenRouter 等聚合层。
3. **内联在 `content` 里**：`...`、`<|thinking|>...`，或纯文本前言。本地部署没配 parser 时最常见。
4. **不可见**：OpenAI Chat Completions 不返回原始思维链，最多给摘要；Responses API 里是单独的 reasoning item（可能带加密内容）。

流式和非流式也可能不同：有的只在内联标签里给全文，有的只在流式 delta 里给片段。w7a 目前完全非流式（`Client.Chat` 一次性读完响应），属于最受限的组合。

对纯文本工具协议的直接威胁：**第 3 种情况会把思考内容混进被 `ParseToolCalls` 扫描的字符串**。模型在思考里写一句 `<tool_call>{"name":"shell",...}</tool_call>`，当前实现会把它当真实调用执行。这不是体验问题，是安全问题。解析前必须先剥离思考区，`DetectUnsupportedToolSyntax` 也只能看剥离后的文本。

## 4. 多轮与工具调用规则

- 主流做法：**不要把 reasoning 写回后续请求**。DeepSeek/Qwen 一类明确要求丢弃；回传可能报错、被忽略或污染上下文。
- Anthropic 原生：普通多轮可以不带 thinking 块；一旦涉及工具调用，要求把带 signature 的 thinking 块原样带回。w7a 是文本协议、没有 `tool_use` id，所以这一条不直接适用——但如果未来接原生 Anthropic，需要单独处理。
- 对 w7a 的具体含义：`openai.Message` 只有 `Role`/`Content`，`Conversation.Chars()` 按 content 计费字符数。**思考内容不应进入 `Conversation`**，否则会挤占 `memory.max_chars`、`max_turns` 的预算，还会被当作历史回传。只显示、不存储是最省事且正确的选择。
- 如果确实要“让模型参考自己之前的思考”，正确做法是摘要后作为普通文本写入，而不是回传原始字段。

## 5. 本地与代理环境的额外变量

- 本地推理引擎需显式开启 reasoning parser，否则只在 `content` 里出现 think 标签；不同引擎（vLLM/SGLang/llama.cpp）开关名不同。
- 代理可能改字段、丢字段、改流式行为、缓冲 SSE。
- 超时：当前 `http.Client.Timeout` 默认 120 秒（`openai.New`），高 effort 任务经常超过，表现为“API error: context deadline exceeded”或直接断开，而不是“思考太慢”。
- 计费：思考 token 按输出计费。探测、重试、自动降级都会真实花钱；`max_tokens` 小也不保证不产生思考消耗。
- 控制台编码：w7a 刻意不改 Win7 代码页。把思维链直接打到控制台，中文和特殊符号可能乱码；还应剥离 ANSI/控制字符，并做长度截断。默认不显示、按需显示更稳妥。
- Go 1.20 + Windows 7 约束（`go.mod`、`scripts/build.cmd`）：不能用官方 SDK，也不宜引入新依赖。现成的裸 HTTP 写法正好合适，新增能力应继续只用标准库。

## 6. 与当前代码的对应位置

| 位置 | 现状 | 思考功能的关联点 |
|---|---|---|
| `internal/openai/client.go` `chatRequest` | 只有 model/messages/temperature | 需要可选字段 + 任意扩展字段的逃生口 |
| `internal/openai/client.go` `Chat` | 返回 `string` | 需要返回 content + reasoning + usage |
| `internal/openai/client.go` `chatResponse` | 只解析 `message.content` | 需要兼容 `reasoning_content` / `reasoning` |
| `internal/agent/agent.go` `send` / `RunTurn` | 直接用返回字符串，解析工具调用 | 只把 content 入历史、只解析 content |
| `internal/agent/parser.go` | 全局 `strings.Index` 扫描 `<tool_call` | 先剥离 think 区，再做解析与格式检测 |
| `internal/config/config.go` `ModelProfile` | base_url/model/api_key/headers | 每模型挂 reasoning 配置的最自然位置 |
| `cmd/w7a/main.go` chat 循环 | `/model`、`/mode` 等命令 | `/think` 类的会话级开关 |
| `internal/conversation/conversation.go` | 只存 role/content，按 rune 计长 | 保持现状，不要把 reasoning 存进来 |

## 7. 风险清单

1. **隐藏工具调用**：思考区里的 `<tool_call>` 被解析执行。优先修。
2. **静默不生效**：网关丢字段，200 无思考。需要探测或显式验证响应里是否有 reasoning。
3. **超时误判**：把长思考当成网络故障；提高超时或上流式。
4. **双计费**：遇到 400 自动重试另一种参数组合。不要默认自动重试。
5. **上下文挤占**：把 reasoning 存进历史，触发 memory 裁剪，甚至把旧思考发给不支持该字段的服务。
6. **编码乱码**：思考内容直接上 Win7 控制台。
7. **参数冲突**：`temperature`、`max_tokens`/`max_completion_tokens`、`budget_tokens` 之间的约束。

## 8. 能力探测（比猜参数名可靠）

因为 `/models` 不暴露能力，最实用的办法是发一个最小请求逐形态试：

1. 用极短提示词、最低强度、小 `max_tokens`。
2. 依次尝试 `reasoning_effort`、`enable_thinking`（顶层）、`chat_template_kwargs.enable_thinking`、`thinking.type`。
3. 判定成功的标准不是 2xx，而是“2xx 且响应出现 reasoning 字段或 content 里出现 think 标签”。
4. 结果写回对应 model profile，启动时不要再探测。
5. 探测本身有成本，也要防止把探测请求当成正常对话写入历史。

注意区分三种失败：参数被拒绝（4xx）、参数被忽略（2xx 无思考）、参数生效但模型选择不思考（2xx 无思考且无法区分）。第三种只能靠提示词或换模型解决。

## 9. 设计备忘（不是实施计划）

内部只需两个概念：**规范档位**（off/low/medium/high/max）和 **可选的预算覆盖值**。所有差异收敛在“把规范档位翻译成某家请求体”和“把某家响应翻译回 content/reasoning”两个函数里。

配置草案（顶层默认 + `models.*.reasoning` 覆盖）：

```json
{
  "reasoning": {
    "style": "openai|deepseek|qwen|glm|anthropic|gemini|openrouter|ollama|custom",
    "effort": "off|low|medium|high|max",
    "budget_tokens": 0,
    "show": false,
    "max_tokens": 0,
    "extra_body": {}
  }
}
```

要点：

- `style` 必须显式配置，无法可靠自动推断。
- `extra_body` 保留原始 JSON 透传能力，覆盖长尾服务；Go 里用 `map[string]json.RawMessage` 合并进请求体即可。
- 响应归一化成 `Reply{Content, Reasoning, FinishReason, Usage}`；Agent 只消费 `Content`。
- 显示层独立：默认不打印思考，或打印截断后的一行提示；不要在 `RunTurn` 里混入解析流程。
- 超时按档位调整，或改为 SSE。非流式下解析仍然只在完整内容上做一次；流式只影响显示和等待体验，不影响工具协议。
- 思考参数与 `max_tokens` 应成组下发，避免预算超过输出上限。

## 10. 工作量感受

- 只做“OpenAI 风格 `reasoning_effort` + 读 `reasoning_content` + 一个会话开关”：1-2 天，风险低。
- 做到“多风格适配 + 剥离内联思考 + 探测 + 超时/流式 + 测试”：约一周，主要集中在矩阵维护和边界情况。
- 代码面很小（5 个文件左右），复杂度不在写代码，而在**每家行为不一致且不报错**。这也是最初评估显得“工作量大”的原因：不是功能本身大，而是要覆盖的失败模式多。

## 11. 待核实（落地前对照当时文档）

- OpenAI 当前 `reasoning_effort` 的完整枚举，以及哪些模型允许关闭。
- DeepSeek 当前是模型选择还是 `thinking` 参数，是否提供强度。
- GLM、Gemini、OpenRouter 的字段名与档位是否已变化。
- Ollama 的 `/v1` 是否已原生支持 `think`；llama.cpp 是否默认把思考拆到 `reasoning_content`。
- 目标网关是否会丢弃未知字段、是否缓冲 SSE。
