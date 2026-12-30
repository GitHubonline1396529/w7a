# W7a - 适用于 Windows 7 的 AI Agent

[English](README.md) | 中文

恭喜你找到了这个神人项目。

也许你和我一样只有 Windows 7 计算机可用，但是需要完成的工作却完全超出了人工能够做到的范围，必须使用 AI agent 工具，但是在网上搜索了一圈，找到了若干个类似的看上去完全是 AI 生成但是又能跑通的项目，不知道用哪个好。或者你也像我一样因此没有自己的生活。

言过其实了，这只是一句玩笑话。让我们来认真说这个项目。

![ScreenShot](./images/screenshot.png)

## 关于本项目

### 性质与缘由

本项目和你先前看到的所有的这些开发者们用 coding agent 自己 vibe 出来的产物没有任何区别，唯一的不同之处在于本项目的作者本人真的在用。所以如果这里真的有什么问题的话我马上就能知道。

本项目是一个向下兼容 Windows 7 操作系统的极小化的 AI agent 工具，基于 Go 1.20 开发编译构建。(这也是最后一个支持 Windows 7 的 Golang 版本，目前已经停止接受安全更新，关于这一点，请谨慎。) 本项目是基于 [Be-Young](https://github.com/Be-Young) 的类似项目 [win7-agent](https://github.com/Be-Young/win7-agent) 二次开发实现，其实全是 AI agent 自己改的，我敢打包票除了这份 [README](README.zh_CN.md) 之外的文件我一个字都没写过。倒是顺手把 [MC5lan](https://github.com/MC5lan)/[WIN7Harness](https://github.com/MC5lan/WIN7Harness) 的各种优化逻辑全给“偷”了 ([WIN7Harness](https://github.com/MC5lan/WIN7Harness) 项目是基于 MIT 许可证发布的，详见 [docs/THIRD_PARTY_NOTICES.md](docs/THIRD_PARTY_NOTICES.md))。

最开始还在 [Issue #2](https://github.com/Be-Young/win7-agent/issues/2) 里好端端的主动提出要给原项目开 PR，结果改代码伤透了，一个星期下来代码重构一大片改得妈都不认，给我点时间琢磨琢磨怎么把特性往上游提交。

### 观念与主旨

与原项目不同的是，本项目并不旨在为 Windows 7 的用户提供好用的 AI agent 工作流，而是面向那些没有 AI agent 就完全无法胜任的工作场景[^1]，“能用”远比“好用”要重要得多。

出于这样的原因，本项目作者在设计本项目的过程当中，本着能省就省，最大兼容的原则，尽可能删去了程序中所有不必要的部分，提供了尽可能多的兼容支撑工具。例如：

- 单 EXE 文件发行，无需安装双击直接运行。32 位和 64 位的构建在一起发布，打包在一个文件夹里，方便跨机器的 USB 部署。
- 只提供了 8 个被认为是最重要的 tools：`read_file`、`write_file`、`edit_file`、`list_dir`、`glob`、`grep`、`run_command` 和 `read_skill`。将来可能考虑增补 `web_search`。
- 内置的 skills 是围绕“排除 Windows 7 系统上的兼容困难”为目标去设计的。
- 将纯文本作为一等公民，通过提示词制止 AI Agent 输出 Markdown 文本，以便在不引入可能存在兼容性风险的渲染器的情况下取得最好的文本阅览效果。

一切都是为了以解决特定问题为目的、在尽可能引入少的代码逻辑的前提下取得最好的工作效果。

Free 这块，是自由的那个 Free；Geek 这块，是真不知道这东西怎么还待在 Windows 7 上跑的 Geek。

### 图标与设计

需要图标的次要原因是考虑到一个双击运行弹出的神秘黑色窗口名字像是乱码 (w7a64/w7a32) 的应用程序扔在桌面上多少让人感觉有点可疑，主要原因是一个连图标都没有的项目很可疑。我摊牌了，其实连这个图标也是 AI agent 做的，参考的是 Microsoft 官方的 [Win32 App 图标设计指南](https://learn.microsoft.com/zh-cn/windows/win32/uxguide/vis-icons) 制作了大体还算精美的图标，参考了 Frutiger Aero 的美学风格。在 5 个不同的分辨率下微整了图标的样式，以求最好的展现效果。

![图标风格预览](images/icon/preview.png)

其余的留给用户们自己去探索。

## 项目文档

关于本项目的全部说明都可以在 `docs` 目录下找到：

- [快速开始](docs/quickstart.md)：安装、配置、常用命令。
- [中文操作手册](docs/user-manual-zh.md)：完整使用说明。
- [纯文本中文手册](docs/MANUAL-zh.txt)：Win7 记事本可直接打开。
- [工具参考](docs/tools.md)：8 个 tools 的参数和行为。
- [技能系统](docs/skills.md)：SKILL.md、always、按需加载。
- [安全与权限](docs/security.md)：确认、风险分析、备份和撤销。
- [架构说明](docs/architecture.md)：包结构、工具协议、记忆和编码。
- [构建与发布](docs/build.md)：Go 1.20.14、32/64 位构建和便携目录。
- [更新日志](docs/changelog.md)：0.4.x → 0.6.0。
- [历史设计记录](docs/archive/rework-plan-v0.5.md)：v0.5 重构过程。
- [开发：性能计划](docs/develop/performance-plan.md)：性能与可靠性工作项、基线和验收口径。

## 开源与许可

本项目采用 [MIT 许可证](LICENSE)。本项目是基于 [Be-Young](https://github.com/Be-Young) 的 [win7-agent](https://github.com/Be-Young/win7-agent) 二次开发的衍生作品，上游同样采用 MIT 许可证，原始版权声明保留在 `LICENSE` 中。部分优化逻辑参考并改编自 [MC5lan](https://github.com/MC5lan) 的 [WIN7Harness](https://github.com/MC5lan/WIN7Harness)（MIT 许可证），详见 [docs/THIRD_PARTY_NOTICES.md](docs/THIRD_PARTY_NOTICES.md)。

目前处于 Alpha 的内部验证阶段。当前版本号沿用旧项目的，迭代到了 v0.6.2，后续考虑重置和迁移。

哦对了。最后祝你，身体健康。再见。

[^1]: 我绝不是在说你的上一位同事在电脑上安装了 2345、2014 款 360 全家桶、鲁大师、小鸟壁纸各类驱动管家和下载器，注册表半数进水、系统濒临沉没，同事交付给你的所有工作文件都在这台电脑的 C 盘里，而你是整个公司里唯一一个懂得怎样正确使用电脑的人的情况。
