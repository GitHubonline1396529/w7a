# W7a - AI Agent for Windows 7

English | [中文](README.zh_CN.md)

Congratulations on finding this absolute specimen of a project.

Maybe, like me, all you have is a Windows 7 machine, while the work you need to get done is completely beyond what any human could reasonably be expected to handle — so you have to use an AI agent. So you search the web, find a whole petting zoo of similar projects that look 100% AI-generated yet somehow actually run, and have no idea which one to pick. Or maybe, like me, you have no life of your own because of it.

Okay, that was a bit much — just a joke. Let's talk about this project seriously.

![ScreenShot](./images/screenshot.png)

## About this project

### Nature and motivation

This project is the exact same brand of stuff you've seen other developers vibe-code into existence with coding agents. The only difference is that the author actually uses it — so if something breaks, I'll find out immediately.

This is a minimal AI agent tool built for backward compatibility with Windows 7, developed and compiled with Go 1.20. (That is also the last Go version that supports Windows 7; it no longer receives security updates, so please be careful.) It is a second-round development based on the similar project [win7-agent](https://github.com/Be-Young/win7-agent) by [Be-Young](https://github.com/Be-Young). In fact, the whole thing was rewritten by AI agents — I swear I did not write a single character of any file other than this [README](README.md). I did, however, shamelessly help myself to all kinds of optimization logic from [MC5lan](https://github.com/MC5lan)/[WIN7Harness](https://github.com/MC5lan/WIN7Harness) ([WIN7Harness](https://github.com/MC5lan/WIN7Harness) is released under the MIT License; see [docs/THIRD_PARTY_NOTICES.md](docs/THIRD_PARTY_NOTICES.md)).

At first I was nice and proper about it and offered to send PRs upstream in [Issue #2](https://github.com/Be-Young/win7-agent/issues/2). Then I actually got my hands dirty changing the code — and it hurt. Badly. A week later I had refactored so much of it that its own mother wouldn't recognize it. Give me a little time to figure out how to smuggle the features back upstream.

### Philosophy and focus

Unlike the original project, this is not meant to provide a polished AI agent workflow for Windows 7 users. It is aimed at work scenarios that are simply impossible without an AI agent[^1]. Around here, “it works” is worth far more than “it's nice.”

So when designing this project, the author lived by one simple creed: cut whatever can be cut, and maximize compatibility. Nearly everything unnecessary got deleted, and every compatibility hack that could possibly help got added. For example:

- Single-EXE distribution: no installation, just double-click and run. The 32-bit and 64-bit builds ship together in a single folder, making it easy to carry from machine to machine on a USB stick.
- Only 8 tools are considered essential: `read_file`, `write_file`, `edit_file`, `list_dir`, `glob`, `grep`, `run_command`, and `read_skill`. `web_search` may be added later.
- The built-in skills are designed around one goal: beating Windows 7 compatibility problems into submission.
- Plain text is treated as a first-class citizen. The prompt tells the AI agent not to emit Markdown, so you get the best possible reading experience without dragging in a renderer that could create compatibility risks.

Everything is aimed at solving a specific problem with as little code as possible and the best practical result.

Free as in freedom, geek as in “why is this still running on Windows 7”.

### Icon and design

The secondary reason for needing an icon is that a mysterious black console window with a name that looks like garbled text (w7a64/w7a32) popping up when you double-click it looks more than a little suspicious sitting on your desktop. The main reason is that a project without even an icon is suspicious. I'll come clean: even the icon was made by an AI agent, following Microsoft's official [Win32 app icon design guidelines](https://learn.microsoft.com/en-us/windows/win32/uxguide/vis-icons), with a Frutiger Aero aesthetic and a result that's honestly not half bad. The icon style was fine-tuned at 5 different resolutions to make it look its best.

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

This project is licensed under the [MIT License](LICENSE). It is a derivative work of [win7-agent](https://github.com/Be-Young/win7-agent) by [Be-Young](https://github.com/Be-Young), also under the MIT License; the original copyright notice is retained in `LICENSE`. Some optimization logic is adapted from [WIN7Harness](https://github.com/MC5lan/WIN7Harness) by [MC5lan](https://github.com/MC5lan) (MIT); see [docs/THIRD_PARTY_NOTICES.md](docs/THIRD_PARTY_NOTICES.md).

The project is still in an Alpha internal-validation stage. The version number follows the old project and has reached v0.6.2; a reset and migration may follow.

Oh, right. Finally, I wish you good health. Goodbye.

[^1]: I am absolutely not talking about the situation where your previous colleague installed 2345, the 2014 edition of the 360 suite, Lu Da Shi, Little Bird Wallpaper, and a whole zoo of driver managers and downloaders on the computer; half the registry is waterlogged and the system is on the verge of sinking; every work file your colleague handed over is on that machine's C: drive; and you are the only person in the company who knows how to use a computer properly.
