---
name: w7a-tool-call
description: w7a tool-call contract. Use this exact text protocol for every tool call.
always: true
---

# w7a tool-call protocol

Use exactly this shape:

<tool_call>
{"name":"tool_name","arguments":{"param":"value"}}
</tool_call>

Rules:

- Tool tags and names are lowercase.
- `arguments` must be a JSON object.
- Use one or more `<tool_call>` blocks per reply when needed.
- Do not use Markdown code fences for tool calls.
- Do not use DSML, `<|tool_call>`, `<|tool_calls>`, `invoke`/`parameter` markup, or any model-specific native format.
- Do not print a tool call as the final answer.
- After tool results, either call another tool or give a final answer.
- If no tool is needed, answer normally without a `<tool_call>` block.
