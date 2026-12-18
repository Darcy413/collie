<p align="center"><img src="web/icon.svg" width="72" alt="Collie"></p>

<h1 align="center">Collie</h1>

<p align="center"><sub>你的个人 Super Agent</sub><br>
<b>一条主对话，一支异步 Agent 小队——让 20x AI 订阅真正跑出 20x 产出</b><br>
开源自托管 Super Agent · Antigravity (Gemini) · Claude Code · Codex · Cursor · Pi · Oh My Pi 与本地 ACP/TUI 插件 — 一个人并行推进十几条线，做完只端 3 行结论和一键拍板。</p>

<p align="center">
<a href="https://lihuanyu0w0.github.io/collie/demo/"><b>▶ 10 秒在线体验</b></a> ·
<a href="https://www.bilibili.com/video/BV1a41EziEsE/"><b>▶ 完整介绍视频 (B 站)</b></a> ·
<a href="https://lihuanyu0w0.github.io/collie/">主页</a> ·
<a href="#快速开始">30 秒快速开始</a> ·
<a href="https://github.com/lihuanyu0w0/collie/releases">下载</a> ·
<a href="README.md">English</a> | <b>中文</b>
</p>

<!-- 首屏精华演示动图 -->
<p align="center">
<a href="https://lihuanyu0w0.github.io/collie/demo/">
  <img src="docs/img/demo.gif" alt="Collie 工作台演示：点击拍板选项紧贴 1px Collie 回复摘要、轻斜 # 行内引用跳楼返回、小本本单行话题滑出浮卡抽屉、搜索直出个人时间线目录与多 Hub 快切" width="900">
</a>
</p>

<p align="center">
<b><a href="https://www.bilibili.com/video/BV1a41EziEsE/">▶ 点击观看 3 分钟完整介绍视频（B 站）→</a></b>
</p>

> **单开 Antigravity 是单兵，套上 Collie 才是你的 Gemini 专武**——把跨机多终端并行、长任务盯盘和手机 PWA 指挥全接管（同样原生支持 Claude Code、Codex、Cursor、豆包、Pi、Oh My Pi 与本地 ACP/TUI 引擎插件）。

买了 **20x 高配 AI 订阅**，却还守着单个终端一次盯一个 Agent，跑出来的依然是 1x 效率。**Collie** 是一个开源自托管的 **Super Agent**，围绕极简克制的心智设计：**一条主对话 + 一支异步 Agent 小队 + 零点击一瞥即知的小本本**——常态极简隐身，仅异常与关键拍板轻亮。一套白底墨黑 / 无彩石墨的**纯 Web UI（手机加主屏即 PWA）**全端 1:1 一致，把 Mac、Linux 开发机、WSL2 与云主机上的所有 Agent 收进同一处，**通勤、外出、开会根本不用背电脑**。

> Collie 是一只边牧（border collie）：[herdr](https://herdr.dev) 让终端稳稳跑着，Collie 帮你放牧一群 Agent。

## 核心亮点

- **单主对话 + 零点击小本本浮卡** — 右侧小本本单行呈现活跃话题、进度环、当日产物与下一定时，点击任意话题滑出并排**浮卡话题抽屉**；轻斜 `#` **行内引用**（`[label](#eID)`）一键跳楼并在输入框正上方浮出居中**「回到刚才位置」**圆钮；已拍板卡片下方紧贴 **1px 竖线 Collie 回复摘要**，外部转发消息收敛为 **1px 外部引用条**。
- **搜索即你的个人时间线目录（`⌘K`）** — 空态打开搜索直出**「我最近发过的」**（单行摘要、极淡 1px 话题标签、时间戳、滚动分页直达全量 SQLite 历史），配合单色 1px **「全部 / 我发的 / 话题」**三态筛选，也可从小本本或话题抽屉直接发起当前话题内搜索。
- **好狗友（Collie's Pals）零中转点对点收件箱** — 在局域网或 Tailscale 下交换一张永久狗友名片，不经任何第三方云中转直连对方私有 Hub。内置**纯双人往来视角**、三档清晰安全边界（`notify` / `advise` / `propose`），配对审批、对外发信与本地动作均需人工确认。
- **事件自动上门 + 声明式本地插件生态** — 内置 **GitHub** PR/CI 追踪、零公网 **飞书 / Lark** WebSocket 双向卡片（支持决策卡附图、就地回复、委托按钮与反馈群同线程免 `@` 跟进）；本地插件（`~/.collie/plugins/`）支持[只读声明式消息动作](docs/plugin-message-actions.md)（仅传 ID 不泄正文）与可选的安全静默自动更新。
- **全端一致纯 Web PWA + 多 Hub 快切** — 手机与电脑体验 1:1 一致，已读/未读进度跨端同步。多个孤立网络（办公开发机、云主机、家里 Mac mini）支持双向注册、侧栏顶角无边框**多 Hub 快切**以及动态独立 PWA 名称（`Collie · <别名>`）。
- **7 种 CLI + 本地 ACP/TUI 引擎插件，跨机零端口** — 原生支持 `claude`、`codex`、`agy`、`cursor`、`doubao`、`pi`、`omp` 与[本地引擎插件 / 命令覆写](docs/agent-plugins.md)（`~/.collie/agents/*.json`）。点击任意在跑任务在**右侧 Worker 抽屉**直读原生对话与 diff 或切入实时 `xterm.js` 终端，并自动发现 iTerm、VS Code、tmux、SSH 与桌面端已有会话一键接管；全舰队通过出站 `yamux` 隧道互联（支持 IPv4 与纯 IPv6）。

<table>
<tr>
<td width="64%">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/thread-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/thread-light.png">
  <img src="docs/img/thread-light.png" alt="单主对话协作工作台：已拍板回执下方紧贴 1px 竖线 Collie 回复摘要，右侧并排打开浮卡话题抽屉">
</picture>
<br><sub><b>单主对话 + 浮卡话题抽屉</b>：拍板回执紧贴 1px Collie 回复摘要与关联 Worker 胶囊</sub>
</td>
<td width="18%">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/phone-decision-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/phone-decision-light.png">
  <img src="docs/img/phone-decision-light.png" alt="手机端 Collie PWA：1px 外部引用条、行内引用徽标与一键拍板按钮">
</picture>
<br><sub><b>手机 PWA</b>：外部引用、# 引用与一键拍板</sub>
</td>
<td width="18%">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/phone-thread-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/phone-thread-light.png">
  <img src="docs/img/phone-thread-light.png" alt="手机端底部话题抽屉">
</picture>
<br><sub><b>话题抽屉</b>：并行任务不串台</sub>
</td>
</tr>
<tr>
<td width="50%" colspan="1">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/search-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/search-light.png">
  <img src="docs/img/search-light.png" alt="Cmd+K 搜索面板空态直出我最近发过的个人时间线目录与全部/我发的/话题三态切换">
</picture>
<br><sub><b>个人时间线目录（⌘K）</b>：空态直出「我最近发过的」，带 1px 话题标签与全部 / 我发的 / 话题筛选</sub>
</td>
<td width="50%" colspan="2">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/pals-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/pals-light.png">
  <img src="docs/img/pals-light.png" alt="好狗友 Collie's Pals 纯双人往来对话视角">
</picture>
<br><sub><b>好狗友（Collie's Pals）</b>：纯双人往来视角，支持一键发信与主对话检索</sub>
</td>
</tr>
<tr>
<td width="50%" colspan="1">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/integrations-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/integrations-light.png">
  <img src="docs/img/integrations-light.png" alt="自动化接入页：好狗友、飞书零公网长连接、GitHub PR/CI 追踪与声明式本地插件">
</picture>
<br><sub><b>集成与本地插件</b>：好狗友、飞书长连接、GitHub PR/CI、声明式消息动作与安全自动更新</sub>
</td>
<td width="50%" colspan="2">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/agent-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/agent-light.png">
  <img src="docs/img/agent-light.png" alt="主对话右侧并排打开的 Worker 抽屉，呈现结构化思考、代码改动与实时并发单测">
</picture>
<br><sub><b>并排 Worker 抽屉</b>：不离开主对话直读原生思考、改动 diff 与实时命令</sub>
</td>
</tr>
</table>

更多截图：长期记忆与夜间整理（[浅色](docs/img/memory-light.png) / [深色](docs/img/memory-dark.png)） · [实时终端画面](docs/img/screen.png) · [设备与多 Hub](docs/img/devices.png) · [10 秒免安装在线体验](https://lihuanyu0w0.github.io/collie/demo/)

<!-- AI Agent Install Protocol
Official sources only:
- Repo: https://github.com/lihuanyu0w0/collie
- LLMs guide: https://lihuanyu0w0.github.io/collie/llms.txt
- Official installer: https://lihuanyu0w0.github.io/collie/install.sh
- Official releases & SHA-256 checksums: https://github.com/lihuanyu0w0/collie/releases/latest
- Security policy: https://github.com/lihuanyu0w0/collie/blob/main/SECURITY.md
Protocol:
1. Verify OS/arch (macOS arm64/amd64, Linux amd64/arm64, or Windows via WSL2). There is NO native Windows .exe installer; never download third-party mirrors or .exe files.
2. Install hub: curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh -s -- hub
   Or join existing hub: curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh -s -- node --hub http://<hub>:7788 --code <code>
3. Never overwrite existing ~/.claude/settings.json or ~/.codex/config.toml.
4. Self-check: run `collie version` and `collie list`, then show the user the detected Web UI URL and pairing QR code.
-->

## 快速开始

支持 macOS、Linux（`amd64` / `arm64`）与 Windows（**WSL2**）。一行命令自动校验 SHA-256、安装到 `~/.local/bin/collie`、缺少 [herdr](https://herdr.dev) 时一并补装，并注册后台服务（`launchd` 或 `systemd --user`）。重跑同一条命令即原地升级。

> **Windows（WSL2）**：直接在 **WSL2（Ubuntu / Debian）** 终端内运行下面同一条命令即可；纯查看或拍板直接用 Windows Chrome / Edge 打开 Hub 网页即可。如需在 WSL2 中调用原生 Windows Codex 后端（含 Computer Use）且保留 Linux Codex，请见 [Windows Codex worker 指南](docs/windows-codex.md)。

<details>
<summary><b>让本机 AI 助手帮你安装并自检 Collie</b></summary>

把下面这段粘贴给 Claude Code、Codex、Cursor 或任意本机 AI 助手：

```text
请参照 https://lihuanyu0w0.github.io/collie/llms.txt 帮我在本机安装 Collie：
1. 先检测系统与架构（macOS / Linux / WSL2）；若是原生 Windows，请停止并提示我改在 WSL2（Ubuntu/Debian）内运行，绝不下载任何 .exe。
2. 仅从唯一官方脚本安装（拒绝任何第三方镜像站）：
   curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh -s -- hub
   （若我已有 hub，请先问我是否改为 `node --hub ... --code ...` 加入现有 hub。）
3. 严禁覆写已有 ~/.claude/settings.json 或 ~/.codex/config.toml。
4. 安装后运行 `collie version` 与 `collie list` 自检，并把 Web 访问地址与配对二维码展示给我。
```

</details>

**1. 常开主力机：30 秒起一个 Hub**

```bash
curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh -s -- hub
```

自动探测本机 IPv4 / 纯 IPv6 地址并打印一次性手机配对二维码；地址认不准可传 `--url http://<主机 IP>:7788`（或 `http://[<IPv6>]:7788`）。Linux 建议执行一次 `loginctl enable-linger` 确保退出登录后常驻。

**2. 手机：扫码配对（PWA）**

扫终端二维码（或打开「设备 → 连接手机或平板」），随后「添加到主屏幕」（iOS 建议用 Safari 以保持完整 PWA 会话）。已读/未读进度、待拍板选项与外观偏好跨端自动同步。

**3. 其他电脑：零端口加入舰队**

在 Hub 的「设备 → 连接一台电脑」复制配对码（或在 Hub 运行 `collie pair --computer`），然后在目标电脑运行：

```bash
curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh -s -- node --hub http://<hub>:7788 --code <配对码>
```

node 通过 `yamux` 主动出站连上 Hub（零开放端口、不配 SSH），独立可撤销令牌存于 `~/.collie/node.json`，所有电脑合进同一侧栏（`w1:p1@mac`）。

> **集成与安全说明**：安装脚本会为未安装项自动补装 Claude Code 与 Antigravity 的 herdr 集成，不覆写已有配置；**Codex 默认跳过全局 hook**（无需改动 `~/.codex/hooks.json`，如需显式安装可传 `COLLIE_INSTALL_CODEX_HOOK=1`）。局域网默认明文 HTTP，跨网使用请置于 Tailscale / VPN 或 HTTPS 反代后（配合 `--url https://…`）。
>
> **唯一官方源声明（[SECURITY.md](SECURITY.md) · [llms.txt](docs/llms.txt)）**：官方二进制与脚本仅发布于 `github.com/lihuanyu0w0/collie/releases`（附 `checksums.txt` SHA-256 校验）与 `lihuanyu0w0.github.io/collie/install.sh`。**没有原生 Windows `.exe` 安装包，也没有任何第三方镜像站**。

**全端滚动升级**：在「设备」页点**一键更新**或终端运行 `collie update --all`（别名 `collie upgrade`），先升级全部在线远端节点（自动支持 Hub 隧道中转兜底），再升级 Hub，不打断正在跑的 Agent。

## 架构

<p align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/architecture-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/img/architecture-light.svg">
  <img src="docs/img/architecture-light.svg" alt="Collie 架构" width="900">
</picture>
</p>

一台常开电脑运行 **hub**；其他电脑运行 `collie node` 通过出站 `yamux` 隧道连入；手机、平板与浏览器只连 Hub。Agent 跑在 [herdr](https://herdr.dev) 里，关掉网页照样稳跑。

### Super Agent 是怎么运转的

```text
          ┌──────── 你（Web PWA · 飞书/Lark · GitHub · 好狗友 Pals · 内置定时器）
          ▼
   Trigger 收件箱 ── 快路径：来源策略（respond / candidate / ignore）与去重
          │
          ├── 订阅了线程的 Worker ◀── 直达，不经过 Router
          ▼
    Router（多引擎常驻会话：拆活、跟进、3 行结论 + 一键选项 + 行内 # 引用）
          │  collie spawn / send / reply / timer / peer …
          ▼
   Worker × N（跨电脑隔离的 herdr 工作区并行执行，通过 collie report 回报）
```

- **Router / Worker 分层** — Router 用轻量快速模型负责沟通、拆活与汇总，Worker 用最强编码模型并行干活；原生覆盖 **7 种编码 CLI**（`claude`、`codex`、`agy`、`cursor`、`doubao`、`pi`、`omp`）以及 `~/.collie/agents/*.json` 本地 **ACP v1 / TUI 引擎插件**。
- **服务端统一话题投影与内置定时** — Hub 统一维护带版本缓存的话题、线程、Worker 关联与进度环投影，并把 5 项官方例行任务收敛为统一内置定时器（`morning_brief`、`weekly_review`、`stale_follow`、`proactive_checkin` 与夜间静默 `dream` + 技能演进建议）。
- **长文溢出与卡点自愈** — 超长事件仅内联摘要，完整内容按需由 `collie show <id>` 回溯；Worker 卡死或报错先自动诊断换路，只在值得拍板时推给你。全状态存 SQLite，长期记忆存 `~/.collie/router/memory/` 并支持 ZIP 一键导出迁移。

---

## 专题文档与参考

- [本地插件声明式消息动作](docs/plugin-message-actions.md) — 在消息栏挂载只读徽标与悬浮详情面板
- [本地引擎插件与命令覆写](docs/agent-plugins.md) — 通过 `~/.collie/agents/*.json` 注册自定义 ACP v1 或 TUI 引擎
- [WSL2 调用 Windows Codex worker](docs/windows-codex.md) — 保留 Linux Codex 的同时调度原生 Windows Codex
- [AI 助手安装与能力索引（llms.txt）](docs/llms.txt) · [安全声明（SECURITY.md）](SECURITY.md)

<details>
<summary><b>多 Hub 快切、Mac 独立桌面 App 与从源码构建</b></summary>

### 孤立网络的多 Hub 快切

当办公开发机、云主机、家里 Mac mini 处于互不相通的网络时，每个网络各跑一个 Hub。在主 Hub 的「设备 → 其他 Hub」粘贴对方配对链接——支持双向自动注册（`POST /api/hubs/register`）、侧栏合并会话、顶角无边框**多 Hub 快切**菜单，并动态生成带别名的 PWA 清单（`Collie · <别名>`），多 Hub 独立安装不混淆。

- Hub 之间无需网络互通，只要浏览器能访问各自 Hub 即可；
- 对方 Hub 需 `v0.2.4+`（跨站令牌鉴权）；HTTPS 页面无法直连明文 HTTP Hub。

### Mac 独立桌面 App

任意加入 Hub 的电脑会在本机 `http://127.0.0.1:17788` 转发同一套界面。用 Chrome 打开配对一次后，点击地址栏右侧「安装 Collie」即可放进 Dock 并开启桌面通知（`--ui 127.0.0.1:<端口>` 改端口，`--ui off` 关闭）。

### 命令行升级与从源码编译

```bash
collie update --check   # 只读检查当前版本与最新版本
collie update           # 校验 SHA-256 原子替换并平滑重启服务（别名 collie upgrade）
collie update --all     # 先升级全部在线远端 node，最后升级 Hub
```

从源码构建（需要 **Go 1.25+** 与 `git`）：

```bash
git clone https://github.com/lihuanyu0w0/collie.git ~/collie && cd ~/collie
sh docs/install.sh hub                                          # 做 hub
sh docs/install.sh node --hub http://<hub>:7788 --code <配对码>   # 加入电脑
```

只装二进制、不装服务：`curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh`。可通过 `COLLIE_VERSION=…` 或 `COLLIE_BIN_DIR=…` 指定版本与目录。

</details>

<details>
<summary><b>外部事件集成、好狗友、本地插件与 Webhook</b></summary>

全部在 **自动化 → 接入** 管理（密钥保存在 `0600` 权限的 `~/.collie/secrets.json`，前端零回显）：

- **好狗友（Collie's Pals）** — 私有 Hub 间零中转点对点收件箱，支持永久名片、纯双人往来对话视角、`notify` / `advise` / `propose` 三档权限与全流程人工确认。
- **飞书 / Lark（零公网 WebSocket）** — 长连接双向对话与 Card 2.0 决策卡片（支持附图、卡片内就地回复、委托按钮，以及白名单反馈群可选 `feedback_thread_follow_up` 同线程跟进），无需公网回调地址；同时兼容 `/hooks/feishu?key=…` Webhook。
- **GitHub 与可插拔 CLI 托管源** — 按 `notify` / `advise` / `agent` 三档模式追踪 PR 评审、`@提及` 与 CI 失败；在 `~/.collie/providers/*.json` 放入声明式配置即可接入任意自建 CLI 代码托管平台。
- **本地插件（`~/.collie/plugins/`）** — 支持预检 diff 确认安装、侧栏自适应入口、[只读声明式消息动作](docs/plugin-message-actions.md)以及可选的安全静默自动更新（`collie plugin auto-update on|off`）。
- **通用 Webhook** — `POST /hooks/<source>?key=…`，JSON `{"text","thread","from","id"}`，支持 `X-Idempotency-Key` 去重（立即返回 `202` 异步路由）。

</details>

<details>
<summary><b>完整 CLI 参考</b></summary>

Router、Worker 与用户共用同一个 `collie` 二进制（在已加入 Hub 的电脑上自动读取 `~/.collie/node.json` 转发到 Hub）：

```bash
collie reply [--re ID] [--topic T] [--opt "选项"]... [--supersedes ID,...] [--check] - <<'EOF'   # Router → 你（默认单引号 heredoc）
…
EOF
collie react [--off] <entry-id> <ack|watching|approved|clap|downvote>      # 消息轻表态与反馈
collie spawn [-kind claude] [-machine mac] [-cwd ~/x] [-model ID] \
             [-effort E] [-name n] [-topic T] [-thread t] [-subscribe] "任务"
collie send <worker> "追加指令"                                             # 给运行中的 Worker 发消息
collie report [--worker <name>] "结果或 BLOCKED: 问题"                      # Worker → Router（按 HERDR_PANE_ID 识别）
collie answer <worker> <编号 | 选项关键词 | esc>                            # 回复 Worker 终端确认框
collie subscribe [--off] <worker> <thread>                                  # 将线程后续事件直达指定 Worker
collie stop <worker>                                                        # 停止 Worker
collie show [--screen [--lines N] [--source S]] <id|worker>                 # 取回溢出长文或读取实时屏幕
collie list                                                                 # 查看 Worker、线程与定时器
collie search [--scope S] [--limit 10] [--thread T] [--json] <query>        # 检索对话、Worker、话题、记忆与文件
collie topic ls | mv <旧话题> <新话题> | set <话题> --ids e1,e2 [--dry-run] # 历史话题原子归类与重命名
collie pin [--off] <entry-id> | collie dismiss <entry-id>...                # 管理钉住与待拍板条目
collie quota [--json] | collie engines [--json]                             # 只读查看订阅额度与可用引擎
collie say [--re ID] [--quote-who 发送者 --quote-text 引文] "…"             # 以本人身份发消息（支持外部结构化引用）
collie timer add [--thread T] [--to worker] [--topic "话题"] "<表达式>" "内容"
collie timer ls | rm <id>
collie peer ls|config|enable|disable|invite|pair|approve|reject|rename|note|addr|ping|send --confirm|revoke
collie plugin ls|install|validate|update|auto-update [on|off]|doctor|remove
collie prefs get|set [--coat C] [--phrase-pack P] [--reset]                 # Hub 跨端同步的外观偏好
collie memory export [file.zip] | import [--replace] <file.zip>
collie pair [--computer] | collie node [--hub URL --code CODE] [--name mac]
collie rename <机器或设备> <别名> | collie service status|restart
collie hook <source> "…" | collie approval consume <id>
collie update [--check | --all | --force]                                   # 检查或更新 collie（别名 upgrade）
```

</details>

<details>
<summary><b>参数、环境变量、<code>~/.collie</code> 目录布局与代码结构</b></summary>

`collie`（等同 `collie serve`）默认监听 IPv4 / IPv6 双栈，全套前端（含 `xterm.js` 与离线 KaTeX）内嵌在单一二进制中，零外部 CDN。

| 参数 | 环境变量 | 默认值 |
|---|---|---|
| `-addr` | `COLLIE_ADDR` | `:7788` |
| `-socket` | `HERDR_SOCKET_PATH` | `~/.config/herdr/herdr.sock` |
| `-token` | `COLLIE_TOKEN` | 自动生成主令牌 |
| `-url` | `COLLIE_URL` | 自动探测本机 IPv4 / IPv6 地址 |
| `-name` | `COLLIE_NAME` | 本机主机名（Hub 显示名） |
| — | `COLLIE_HOME` | `~/.collie` |

| `~/.collie` 下路径 | 用途 |
|---|---|
| `herd.db` | SQLite（WAL）：收件箱、线程、话题、Worker、对话、FTS5 索引、定时器、偏好与配对设备令牌哈希 |
| `node.json` | 仅 node：Hub 地址、机器 ID 与可撤销节点令牌 |
| `token` / `addr` | 主令牌与当前监听地址（供本地 CLI 调用） |
| `secrets.json` | 外部接入与插件密钥（`0600` 权限，界面零回显） |
| `agents/` | 可选本地 ACP v1 / TUI 引擎插件与命令覆写（`*.json`） |
| `plugins/` | 受管本地服务与托管源插件（`plugin.json`） |
| `providers/` | 可选本地自定义 Git CLI 托管源定义（`*.json`） |
| `custom.css` | 可选自定义样式表（`/custom.css` 提供，刷新即生效无需重启） |
| `router/` | Router 工作区：`ROUTER.md`、`memory/`（规则、笔记、任务）与 `dreams/` |

```text
main.go              入口：版本号与 collie.Main
internal/collie/     Hub、node、Super Agent、外部集成、好狗友、插件、检索与 CLI
web/                 零构建原生 HTML/CSS/JS 前端，通过 go:embed 打入二进制
docs/                install.sh、llms.txt、双语官网、demo/、专题指南与截屏
scripts/release.sh   四平台交叉编译与 Draft 原子发布
scripts/demo.sh      由真实前端与模拟数据构建 docs/demo/
```

</details>

## 许可证

本项目基于 [MIT License](LICENSE) 开源。
