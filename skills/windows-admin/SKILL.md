---
name: windows-admin
description: Guidance for high-risk Windows commands, services, registry, network, and disk operations.
---

# Windows administration

High-risk operations require explicit user confirmation. Explain the intended effect before asking.

- Prefer read-only inspection first: `Get-Service`, `Get-Process`, `Get-WmiObject`, `reg query`, `netsh show`, `ipconfig`.
- Destructive commands include `Remove-Item`, `Move-Item`, `Rename-Item`, `Set-Content`, `Out-File`, `format`, `diskpart`, `reg add/delete`, `net user`, `netsh`, `sc`, `takeown`, `icacls`, `cipher`, `bcdedit`, `vssadmin`, and `shutdown`.
- Do not disable antivirus, firewall, audit logging, or endpoint controls.
- Do not attempt to bypass UAC or corporate policy.
- For services: inspect status, then ask before starting/stopping/changing startup type.
- For registry: prefer `reg query`; explain any write and back up the key first.
- For network: avoid changing firewall, proxy, DNS, or routes without explicit approval.
- If a command is denied, report the denial and propose a safer alternative.
