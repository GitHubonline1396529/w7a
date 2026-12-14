# Architecture

## Packages

```text
cmd/w7a/                 CLI entry point
internal/agent/          prompt, tool loop, parser, panic recovery
internal/tools/          registry, path policy, eight tools, backups
internal/platform/       Windows console and text encoding
internal/conversation/   in-memory history and trimming
internal/safety/         PowerShell/CMD risk analysis
internal/skills/         frontmatter, catalog, always, resource listing
internal/config/         config schema and defaults
internal/openai/         OpenAI-compatible chat client
```

## Tool protocol

The model must emit exact lowercase:

```text
<tool_call>
{"name":"tool_name","arguments":{"param":"value"}}
</tool_call>
```

- Multiple calls per response are executed in order.
- Results are returned as `<tool_result name="..." status="ok|error">`.
- DSML, `<|tool_call>`, invoke/parameter markup, fenced tool calls, and uppercase
  tags are treated as protocol errors and retried with `<tool_error>`.
- There is no token-level streaming. The full response is parsed before display.

## Why no native tool calling

Native `tool_calls` would be cleaner for providers that support it, but the
project targets arbitrary local OpenAI-compatible endpoints on Windows 7. The
text protocol works with models that do not support native tools. Native tool
calling can be added later as a separate mode.

## Memory

- No history is loaded from disk.
- Only the current process keeps conversation history.
- History is trimmed by complete user turns and a character budget.
- Tool results are pruned before whole turns are dropped.
- The latest turn is always kept.

## Shell

- PowerShell 2.0 is the default profile; CMD is configurable.
- PowerShell uses `-EncodedCommand` to avoid CMD quoting issues.
- High-risk commands are analyzed and confirmed.
- Command output is capped and decoded from UTF-8/OEM/ANSI.

## Encoding

- `w7a` does not change the console input or output code page.
- `read_file` detects UTF-8 BOM, UTF-16 BOM, UTF-8, then ANSI/GBK.
- Existing files keep their encoding on overwrite/edit.
- New files default to UTF-8; configurable to UTF-8 BOM or GBK.

## Home and workspace

- **Home**: `W7A_HOME` or the executable directory. Stores `config\w7a.json`,
  `skills\`, `logs\`, and docs.
- **Workspace**: the current working directory by default. File tools operate
  here; override with `tools.workspace`.
