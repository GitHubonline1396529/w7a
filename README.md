# W7a - AI Agent for Windows 7

English | [中文](README.zh_CN.md)

Congratulations on finding this project.

Maybe just like me you only have a Windows 7 machine, but the work you need to get done is far beyond what a human can reasonably handle, so you have to run an AI agent tool. You search the web, find a handful of similar projects that look entirely AI-generated yet somehow still run, and have no idea which one to use. Or, like me, you have no life of your own because of it.

That was an exaggeration — just a joke. Let's talk about this project seriously.

![ScreenShot](./images/screenshot.png)

## About this project

### Nature and motivation

This project is no different from all those products you have seen other developers vibe-code with coding agents. The only difference is that the author actually uses it, so if something goes wrong, I will know immediately.

This is a minimal AI agent tool built for backward compatibility with Windows 7, developed and compiled with Go 1.20. (That is also the last Go version that supports Windows 7; it no longer receives security updates, so please be careful.) It is a second-round development based on the similar project [win7-agent](https://github.com/Be-Young/win7-agent) by [Be-Young](https://github.com/Be-Young). In fact, the code was entirely rewritten by AI agents — I guarantee I did not write a single character of any file other than this README. I did borrow all kinds of optimization ideas from [MC5lan](https://github.com/MC5lan)/[WIN7Harness](https://github.com/MC5lan/WIN7Harness) (the WIN7Harness project is released under the MIT License; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)).

### Philosophy and focus

Unlike the original project, this is not meant to provide a polished AI agent workflow for Windows 7 users. It is aimed at work scenarios that are simply impossible without an AI agent[^1]. Being usable matters far more than being polished.

For that reason, while designing this project the author followed the principles of cutting whatever can be cut and maximizing compatibility, removed as many unnecessary parts as possible, and provided as many compatibility-focused tools as possible. For example:

- Single-EXE distribution: no installation, just double-click and run. The 32-bit and 64-bit builds are released together, packed in one folder, which makes USB deployment across machines convenient.
- Only 8 tools are considered essential: `read_file`, `write_file`, `edit_file`, `list_dir`, `glob`, `grep`, `run_command`, and `read_skill`. `web_search` may be added later.
- The built-in skills are designed around one goal: removing compatibility pain on Windows 7.
- Plain text is treated as a first-class citizen. The prompt asks the AI agent not to emit Markdown, so you get the best possible reading experience without introducing a renderer that could create compatibility risk.

Everything is aimed at solving a specific problem with as little code logic as possible and the best practical result.

### Icon and design

The secondary reason for needing an icon is that an app with a mysterious black window and a name that looks like garbled text (w7a64/w7a32) popping up when you double-click it feels a little suspicious sitting on your desktop. The main reason is that a project without even an icon is suspicious. I'm coming clean that even this icon was made by an AI agent, following Microsoft's official [Win32 app icon design guidelines](https://learn.microsoft.com/en-us/windows/win32/uxguide/vis-icons), with a Frutiger Aero aesthetic and a reasonably polished look. The icon style was fine-tuned at 5 different resolutions to look its best.

![Icon style preview](images/icon/preview.png)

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
- [Development: performance plan](docs/develop/performance-plan.md): performance and reliability work items, baselines, and acceptance criteria.

## Open Source and Licensing

This project is licensed under the [MIT License](LICENSE). It is a derivative work of [win7-agent](https://github.com/Be-Young/win7-agent) by [Be-Young](https://github.com/Be-Young), also under the MIT License; the original copyright notice is retained in `LICENSE`. Some optimization logic is adapted from [WIN7Harness](https://github.com/MC5lan/WIN7Harness) by [MC5lan](https://github.com/MC5lan) (MIT); see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

The project is still in an Alpha internal-validation stage. The version number follows the old project and has reached v0.6.2; a reset and migration may follow.

Oh, right. Finally, I wish you good health. Goodbye.

[^1]: I am absolutely not talking about the situation where your previous colleague installed 2345, the 2014 edition of the 360 suite, Lu Da Shi, Little Bird Wallpaper, and a whole zoo of driver managers and downloaders on the computer; half the registry is waterlogged and the system is on the verge of sinking; every work file your colleague handed over is on that machine's C: drive; and you are the only person in the company who knows how to use a computer properly.
