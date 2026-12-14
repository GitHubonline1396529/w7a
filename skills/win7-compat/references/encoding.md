# Win7 Chinese text encoding

## Reading

`read_file` detects:

1. UTF-8 BOM
2. UTF-16 LE/BE BOM
3. Strict UTF-8
4. Windows ANSI code page (`CP_ACP`, usually GBK on Chinese Windows 7)

The returned text is always UTF-8. The result includes the detected encoding.

## Writing

- Existing files: `write_file`/`edit_file` preserve the encoding detected by the last `read_file`.
- New files: default UTF-8; configure `tools.new_file_encoding` as `utf-8`, `utf-8-bom`, or `gbk`.
- If a file must be opened by Win7 Notepad with Chinese text, `utf-8-bom` or `gbk` is safer than plain UTF-8.

## Command output

`run_command` captures raw bytes and decodes in this order:

1. Strict UTF-8
2. OEM code page (`CP_OEMCP`, usually 936)
3. ANSI code page (`CP_ACP`)

If output still looks garbled, use the file tools to read the command's output file instead of relying on console text.

Do not run `chcp 65001`. It changes the console input code page and breaks
Chinese IME input. `w7a` leaves console code pages alone.
