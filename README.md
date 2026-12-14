# w7a - AI Agent for Windows 7

English | [中文](docs/README_cn.md)

Congratulations on finding this project.

Maybe, like me, you only have a Windows 7 machine, but the work you need to get done is far beyond what a human can reasonably handle, so you have to use an AI agent tool. You search the web, find a handful of similar projects that look entirely AI-generated yet somehow still run, and have no idea which one to use. Or, like me, you have no life of your own because of it.

That was an exaggeration — just a joke. Let's talk about this project seriously.

![ScreenShot](./images/screenshot.png)

## About this project

This project is no different from all those products you have seen other developers vibe-code with coding agents. The only difference is that the author actually uses it, so if something goes wrong, I will know immediately.

This is a minimal AI agent tool built for backward compatibility with Windows 7, developed and compiled with Go 1.20. (That is also the last Go version that supports Windows 7; it no longer receives security updates, so please be careful.) It is a second-round development based on the similar project [win7-agent](https://github.com/Be-Young/win7-agent) by [Be-Young](https://github.com/Be-Young).

Unlike the original project, this is not meant to provide a polished AI agent workflow for Windows 7 users. It is aimed at work scenarios that are simply impossible without an AI agent[^1]. Being usable matters far more than being polished.

For that reason, while designing this project the author followed the principles of cutting whatever can be cut and maximizing compatibility, removed as many unnecessary parts as possible, and provided as many compatibility-focused tools as possible. For example:

- Only 8 tools are considered essential: `read_file`, `write_file`, `edit_file`, `list_dir`, `glob`, `grep`, `run_command`, and `read_skill`. `web_search` may be added later.
- The built-in skills are designed around one goal: removing compatibility pain on Windows 7.
- Plain text is treated as a first-class citizen. The prompt asks the AI agent not to emit Markdown, so you get the best possible reading experience without introducing a renderer that could create compatibility risk.

Everything is aimed at solving a specific problem with as little code logic as possible and the best practical result.

The rest is left for users to explore.

## Documentation

Everything about this project lives under `docs`:

- [Quickstart](docs/quickstart.md): install, configure, common commands.
- [Chinese user manual](docs/user-manual-zh.md): full usage guide.
- [Chinese plain-text manual](docs/MANUAL-zh.txt): opens directly in Win7 Notepad.
- [Tools](docs/tools.md): arguments and behavior of the eight tools.
- [Skills](docs/skills.md): SKILL.md, always-on skills, on-demand loading.
- [Security](docs/security.md): confirmations, risk analysis, backups, undo.
- [Architecture](docs/architecture.md): packages, tool protocol, memory, encoding.
- [Build](docs/build.md): Go 1.20.14, 32/64-bit builds, portable layout.
- [Changelog](docs/changelog.md): 0.4.x → 0.6.0.
- [Historical design notes](docs/archive/rework-plan-v0.5.md): the v0.5 rework.

## Open Source and Licensing

Because upstream [win7-agent](https://github.com/Be-Young/win7-agent) has not placed a LICENSE file at the root of its repository, this project currently has no license. It is in an Alpha internal-validation stage. The version number follows the old project and has reached v0.6.2; a reset and migration may follow.

Finally, I wish you good health. Goodbye.

[^1]: I am absolutely not talking about the situation where your previous colleague installed 2345, the 2014 edition of the 360 suite, Lu Da Shi, Little Bird Wallpaper, and a whole zoo of driver managers and downloaders on the computer; half the registry is waterlogged and the system is on the verge of sinking; every work file your colleague handed over is on that machine's C: drive; and you are the only person in the company who knows how to use a computer properly.
