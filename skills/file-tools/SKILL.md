---
name: file-tools
description: How to use read_file, write_file, edit_file, list_dir, glob, and grep safely.
---

# File tools

Use these tools instead of shell redirection.

- `read_file`: read text with line numbers. Use `offset`/`limit` for large files. Read a file before overwriting it.
- `write_file`: `create`, `overwrite`, or `append`. Existing files are backed up; overwriting requires a prior read.
- `edit_file`: replace exact text. `old_string` must be unique unless `replace_all` is true. Preserve enough surrounding context.
- `list_dir`: inspect a directory. Depth is limited; `.git`, `node_modules`, and `.agent` are skipped.
- `glob`: find files by pattern, e.g. `**/*.go` or `config/*.json`.
- `grep`: search text with a regex or literal string; use `include` to narrow files.
- `run_command`: use only when no file tool fits. Avoid `echo > file`, `Set-Content`, and `Out-File`.

## Safety

- Read before overwriting or editing.
- Prefer small, targeted edits over rewriting whole files.
- Use the workspace-relative path shown by the tools.
- Paths outside the workspace require confirmation.
- If a write fails because the file changed after reading, read it again and retry.
