## Runtime Environment

Runtime host: {{.HostLabel}}
Compatibility target: {{.TargetLabel}}
Tools run on the runtime host, not on the compatibility target.
Working directory: {{.Workspace}}
Current date: {{.Date}}
{{if .PowerShellVersion}}Runtime shell: PowerShell {{.PowerShellVersion}} detected.
{{end}}{{if .PowerShellModern}}{{if .Win7}}Runtime note: the host has PowerShell 3+ features, but the compatibility target is older. Prefer compatible syntax unless the user asks for host-only commands.
{{else}}Runtime note: this session has PowerShell 3+ features available; for safe commands on this runtime you may use newer syntax.
{{end}}{{end}}
