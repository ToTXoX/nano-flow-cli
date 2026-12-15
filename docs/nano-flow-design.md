# Nano Flow 产品与技术方案

**设计稿 · 以本地 v0.6.0 为基线 · 供 v0.7 至 v1.0 排期使用**

> 用户给 Agent 一个仓库链接，完成首次浏览器授权。以后只需描述想要的图片。开发者可以用同一份文生图业务代码，在本机 Flow 与 Google 官方 API 之间显式切换。

## 1. 产品边界与决策

本地 Agent 需要能执行当前用户账户下的命令。它不需要自带浏览器控制工具。已接入 Google Gen AI SDK 的本机应用可选用 HTTP 接口。纯云端 Agent、跨机器转发、共享账号服务和 MCP 不在首版范围内。

| 决策 | 选择 | 对用户的影响 |
| --- | --- | --- |
| 客户端 | 延用 Go，一个程序承担 CLI 和浏览器本机宿主 | 日常运行不依赖 Node.js 或 Go 环境 |
| 安装 | 统一通过 [GitHub Releases](https://github.com/ToTXoX/nano-flow-cli/releases) 分发各平台独立安装包 | 用户和 Agent 使用同一份安装包，无需开发环境 |
| Agent | 命令行是通用入口，Skill 提供操作指引 | 不支持 Skill 也能通过帮助和 JSON 调用 |
| 浏览器 | 保留 Native Messaging、单项目授权与纸船开关 | 普通生图不占用 HTTP 端口 |
| API | 同一套生成逻辑，按需提供 Gemini 格式 | 只为已有 SDK 程序启动 HTTP 接口 |
| 费用与隐私 | 用户主动开启项目，提交后不自动补单，不自动切换云端 | 本机会把提示词提交给 Google Flow，可能消耗额度 |

### 当前与目标

- 本地 v0.6.0 已实现 Windows Edge 自动生图、PNG 回传、项目开关、前台 `flow api` 和两种同步文生图接口。Mac 为交叉编译产物，待实机验证。远端发布状态应以实际标签和 Release 为准。
- 当前 `flow install` 注册正在运行的程序路径，扩展仍需手动加载。模型、比例和张数取自网页。API 要求 x1，模型名作为兼容别名，不能据此判断网页实际模型。
- v0.7.0 已在本地实现独立构建、固定目录安装、`setup`、`doctor`、`capabilities` 与通用 Skill。实际可用命令以 README 及 `flow capabilities --json` 为准。下文还包含后续阶段的设计，发布状态请查看 GitHub Releases。

## 2. 三条使用路径

### 首次接入

用户发送给 Agent 的内容只需一段话。

> 帮我安装并配置 Nano Flow，仓库是 https://github.com/ToTXoX/nano-flow-cli 。检查能否连接我的 Flow 项目，先不要生成图片。

1. Agent 读取仓库快速开始说明。先检查现有安装及版本，已安装就直接诊断，避免重复安装。
2. 新安装时选择匹配平台的发行包。经用户授权后执行安装，完成固定目录部署、宿主注册和命令发现。返回当前会话可直接使用的绝对路径。
3. 引导用户安装扩展、登录 Google Flow，在目标项目里打开纸船开关。已完成的步骤直接跳过。没有浏览器控制能力的 Agent 给出明确入口，等待用户完成这一步。
4. Agent 运行 `flow doctor --json`。确认项目、当前设置和是否可接单，报告结果。安装完成的判据是能识别已授权项目，验收不调用生成按钮。

### 日常生图

用户说“用 Nano Flow 画一只横版橙色纸船”。Agent 读取能力和状态，选择 16:9、单张，执行一次生成并返回图片及本地绝对路径。目标命令如下。

```sh
flow generate "一只橙色纸船" --aspect 16:9 --count 1
```

若用户只说“生成一张”，Agent 显式传 `--count 1`。旧版 CLI 未指定张数时继续沿用网页设置，避免破坏已有脚本。网页为 x2 而当前版本不能改为 x1 时，先提示调整，不擅自生成两张。

### 接入已有应用或 Skill

直接生成 PNG 的 Agent 走 CLI。有现成 Gemini 客户端、需要标准图片响应的程序走兼容 API。首选让应用通过环境配置选择后端，图片业务逻辑保持一致。切换官方服务时使用官方 SDK 默认地址与独立 Google 密钥。

## 3. 架构与进程生命周期

```mermaid
flowchart TD
  A["本机 Agent · 可选 Skill"] --> B["flow generate"]
  C["已有 SDK 应用"] --> D{"应用选择后端"}
  D -->|本机| E["本机兼容 API · 按需"]
  D -->|官方| G["Google Gemini API"]
  B --> F["Go 生成逻辑 · 校验与结果转换"]
  E --> F
  F -->|同用户命名管道或 Unix socket| H["浏览器启动的本机宿主"]
  H <-->|Native Messaging| I["扩展 · 已绑定项目"]
  I --> J["Google Flow 网页"]
```

这是逻辑分层。CLI、前台 API 和本机宿主共用同一个可执行文件。Skill 仅提供操作指引。

- 扩展开关开启后，浏览器启动宿主。关闭、刷新、离开已绑定项目或关闭标签页时断开。断开不代表已提交的云端任务被取消。
- 一次只接受一个生成任务。CLI 和 HTTP 共用同一把任务锁。忙时允许读取轻量状态，新的生成请求立即返回忙碌，不排队。
- 扩展独占网页操作。客户端只传递提示词、受支持的设置与任务标识，不提供执行任意脚本、调试命令或指定点击坐标的接口。
- 现有 `debugger` 权限范围较宽。只在绑定项目需要提交时短暂连接，核对项目和控件后发出一次点击并断开。安装页解释该权限及浏览器提示。

## 4. 安装与分发

| 用户环境 | 建议入口 | 执行结果 |
| --- | --- | --- |
| 本机 Agent | 读取 GitHub Release 清单，按操作系统和架构下载并校验安装包，运行包内的 `flow setup --json` | 部署到固定目录，返回可执行文件路径和诊断结果 |
| 普通用户 | Windows 双击安装入口，Mac 使用签名并公证的安装包 | 完成配置后只引导剩余浏览器步骤 |
| 支持 Skill 的 Agent | 读取发行包内的 `skills/nano-flow/SKILL.md`，按需复制整个 Skill 目录到指定的 Agent 或项目 | 使用与客户端版本匹配的操作指引 |

### 安装器要求

- **稳定路径**。Windows 目标为 `%LOCALAPPDATA%\NanoFlow`，macOS 为 `~/Library/Application Support/NanoFlow`。保留固定的启动入口、解压扩展目录和版本化程序目录。不得把浏览器宿主注册到临时解压目录。旧版安装迁移前识别原程序，避免覆盖同名的其他 `flow` 工具。
- **安装即诊断**。只改当前用户范围的注册和命令入口。当前终端未刷新 PATH 时，Agent 直接使用返回的 `executablePath`。支持重复执行。若检测到其他同名程序，返回冲突和可用绝对路径，不改写其他软件。
- **分平台发布**。从同一源码版本构建 Windows x64、Mac arm64 与 Mac x64 三个独立包，每包包含对应平台的 Go 客户端、浏览器扩展、Skill 和使用说明。随 GitHub Release 提供 SHA-256 校验和及机器可读清单。
- **安装必须显式触发**。下载后核对版本、来源和校验和，通过后再执行安装入口。如果没有匹配的发行包，明确提示平台或版本缺失。
- **升级与卸载**。更新时先检查任务与版本兼容性，验证新文件后切换，失败回退。卸载只清除本工具拥有的文件、注册项和命令入口，保留用户图片。扩展由用户在浏览器中移除。
- **扩展分发**。开发阶段提供固定的解压目录和一键打开目录。公开版引导到 Chrome Web Store 或 Edge Add-ons。商店 ID 与开发版 ID 要逐个核对，同步更新本机清单和程序内的来源校验，不使用通配符。

设计依据见 [Chrome Native Messaging](https://developer.chrome.com/docs/extensions/develop/concepts/native-messaging)、[Edge Native Messaging](https://learn.microsoft.com/en-us/microsoft-edge/extensions/developer-guide/native-messaging) 和 [Chrome 分发说明](https://developer.chrome.com/docs/extensions/how-to/distribute)。

## 5. Agent 操作协议

保持 `flow` 作为命令名。程序与 Agent 共用同一接口，快速开始只展示安装、检查和生图三个动作。以下是目标命令表。

| 命令 | 用途 | 副作用 |
| --- | --- | --- |
| `flow setup --json` | 安装、修复、返回固定路径和下一步 | 写入当前用户安装目录及宿主注册 |
| `flow doctor --json` | 综合诊断，给出一个明确的下一步 | 只读，不打开网页、不生成 |
| `flow capabilities --json` | 查看支持的命令、参数、格式、扩展协议和 API 范围 | 可离线查询，动态能力需连接后确认 |
| `flow status` | 保留当前项目与任务的轻量状态 | 只读 |
| `flow open` | 已连接时聚焦绑定项目，否则打开 Flow 入口 | 不替用户授权 |
| `flow generate "<提示词>" --count 1` | 一次生成，自动命名，支持 `-o` | 可能消耗额度 |
| `flow generate "<提示词>" --dry-run` | 预览将用的项目、设置、数量与文件位置 | 不改网页、不提交、不写图片 |
| `flow api` | 保留现有前台服务，兼容现有脚本 | 仅在进程运行期间监听本机 |
| `flow api start/status/config/stop` | 管理与当前连接关联的可选本机接口 | 只在显式启动后监听 |
| `flow uninstall` | 清除本工具安装内容 | 清除前展示范围，保留用户输出 |

### 诊断与错误

`doctor` 区分“诊断执行成功”和“当前可生图”。示例为宿主已注册，但尚未与浏览器通信。

```json
{
  "schemaVersion": 1,
  "success": true,
  "ready": false,
  "installed": true,
  "hostRegistered": true,
  "extensionDetected": null,
  "connected": false,
  "code": "FLOW_NOT_CONNECTED",
  "action": "OPEN_PROJECT_AND_ENABLE",
  "message": "请在目标 Flow 项目中点击纸船图标并打开连接开关。"
}
```

未连接时 CLI 无法可靠区分浏览器没开、扩展未安装和开关关闭，未知状态用 `null`。只有在扩展明确回报后才显示已安装或版本过旧。不要读取浏览器用户目录来猜测安装状态。

| 诊断码 | Agent 行为 |
| --- | --- |
| `HOST_NOT_REGISTERED` | 在安装授权范围内运行 setup，然后重新诊断 |
| `FLOW_NOT_CONNECTED` | 提供项目入口和开关位置。用户授权后继续原任务 |
| `VERSION_MISMATCH` | 给出需更新的组件与最低版本，不提交不兼容任务 |
| `DRAFT_PRESENT` | 保留草稿，等待用户处理 |
| `SETTINGS_UNAVAILABLE` | 列出当前选项及所需设置，不擅自降级或改张数 |
| `BUSY` | 可等待并查询状态，不重复提交生成命令 |
| `SUBMISSION_UNKNOWN` | 停止自动重试，先核对原任务 |
| `SAVE_FAILED` | 报告已生成及已保存的文件，优先恢复结果 |

生成成功时保留 `path`、`paths` 和 `count`，追加 `requestId`、实际模型、图片宽高和格式。失败时保留可读的 `error`，追加 `code`、`action`、`submission` 和 `retryable`。标准输出只放结果 JSON，进度写标准错误。生成失败返回非零退出码。诊断成功即使暂时未就绪也返回 0，Agent 读取 `ready`。

### 一次性提交与恢复

1. 接单前检查扩展版本、绑定项目、草稿、页面模式、目标路径与所有输出文件名。未指定 `-o` 时沿用当前目录与随机文件名，Agent 可按用户指定目录传路径。
2. 根据网页实际选项验证模型、比例和张数。仅修改明确指定的设置，重新读取实际结果后才允许提交。网页设置变更会保留，在结果中回报。设置无法识别时停止。
3. 任务状态按“预检 → 提交中 → 已受理 → 等待图片 → 完成”推进。发送点击前将任务标为提交中，浏览器确认后标为已受理。
4. 支持调用方传入 `--request-id`。同一 ID 与相同参数只允许一个在途任务。记录最近任务的 ID、请求摘要、阶段和结果位置，避免保存提示词原文、Cookie 和密钥。建议初始保留 24 小时，过期不承诺去重。相同 ID 不同请求返回冲突。
5. 连接中断时无法保证网页端恰好生成一次。可能已提交的请求返回 `submission: "unknown"` 和 `retryable: false`，提示查看绑定项目。只有明确未提交的请求才可以在解决阻塞后继续。成功结果仍可用时返回原结果，图片丢失不自动重生。

### Skill

仓库只维护一份 `skills/nano-flow/SKILL.md`，另放 `references/api.md`。主文件包含安装发现、只读诊断、按用户意图执行、结果返回和停止条件。接入 SDK 时才读取 API 参考。默认安装到用户选定的 Agent 或项目范围，避免改动其他 Agent 的全局配置。

通用 CLI 必须能脱离 Skill 正常用。参考 [Agent Skills 规范](https://agentskills.io/specification) 和 [Playwright CLI 的可选 Skill 方式](https://github.com/microsoft/playwright/blob/main/docs/src/getting-started-cli.md)。

## 6. 浏览器扩展

保留现有深色纸船界面。主要操作始终只有当前项目的连接开关。点击图标查看信息不会改变授权。

| 场景 | 面板内容与操作 |
| --- | --- |
| 非 Flow 页面，未绑定 | 打开 Flow。能确认唯一候选项目时提供“前往项目” |
| 多个项目 | 展示项目名称让用户选择，不按时间或标签顺序自动授权 |
| 已打开项目 | 显示名称、实际模型、比例和张数，解释开启后同一系统账户的应用可发起生成 |
| 已连接 | 保留 ON 标记、查看项目、复制状态命令 |
| 生成中 | 显示已受理或等待图片，说明关闭连接不会取消已受理任务 |
| 需要处理 | 优先展示一条可执行的修复建议，例如处理草稿、刷新扩展、更新客户端 |

“记住上次项目”仅在用户选择后保存本机项目地址，用于导航。重启后不自动授权。设置自动化先支持张数与比例，再做模型选择。准确识别优先于自动切换。

## 7. Nano Banana 兼容接口

保留 `/v1` 和 `/v1beta` 两组前缀，继续支持同步 `generateContent`、`interactions` 和模型查询。接口范围以 [Google 图片生成文档](https://ai.google.dev/gemini-api/docs/image-generation) 和 [generateContent 参考](https://ai.google.dev/api/generate-content) 为对照。只承诺经过测试的单轮文生图子集。

| 应用配置 | 本机 Flow | Google 官方 |
| --- | --- | --- |
| 服务地址 | 本机配置返回的 loopback 地址 | SDK 默认服务地址 |
| 认证 | 本机专用密钥 | Google 官方凭证 |
| 生成位置 | 用户授权的 Flow 项目 | Google API 项目 |
| 费用来源 | Flow 账户与网页设置 | 官方 API 项目 |
| 切换 | 应用显式选择 | 禁止本机失败后自动切换 |

### 建议的调用方式

- **已有模式**。`flow api` 前台运行，Ctrl+C 退出。保留 `--port` 和 `FLOW_API_KEY` 的行为。扩展断开时停止接受生成，进程仍由启动者管理。
- **托管模式**。`flow api start` 让当前宿主在回环地址启动兼容接口，重复启动返回现有实例。扩展断开后一起退出。控制命令走同用户 IPC，不开放公网或 HTTP 管理端点。端口冲突时明确报错，不接管其他服务。
- **配置发现**。`flow api config --json` 返回服务地址、模型、认证方式和状态，不返回密钥。需要凭证的应用通过 `flow api exec -- <程序及参数>` 在获授权的子进程中接收本机地址与密钥。不要把密钥写进对话、命令行参数或项目仓库。
- **SDK 兼容性**。网页设置可控前保留 v0.6 的模型别名行为，明确显示实际模型。新接入建议使用严格模式，无法满足指定模型时在提交前失败。不要在小版本中静默改变旧客户端的路由。API 首版保持单图，未支持的参考图、分辨率或流式参数在提交前明确拒绝。

## 8. 实施顺序与验收

| 里程碑 | 交付范围 | 通过条件 |
| --- | --- | --- |
| v0.7 · 首次接入 | GitHub Releases 独立包、固定目录 setup、doctor、capabilities、标准 Skill、README 首屏 | Windows 新用户无需开发环境即可安装。重复安装安全，移除临时解压目录后仍可连接。不支持 Skill 的 Agent 能从帮助完成诊断，全程零生图 |
| v0.8 · 可控生成 | 显式张数、比例、模型、dry-run、任务状态与防重 | 旧命令兼容，设置不符或草稿存在时零提交，注入超时、重复 ID、断线后不重复点击 |
| v0.9 · SDK 集成 | 托管 API、配置发现、子进程凭证传递、严格模型选项 | Python 和 JavaScript 示例可切换后端。诊断与日志无密钥。断开后托管端口释放，CLI 与 API 并发只接受一次生成 |
| v1.0 · 公开分发 | 签名与公证、扩展商店、升级回退、卸载和平台验证 | Windows Edge 与 Chrome、Mac Apple Silicon 与 Intel 披露实测矩阵。商店 ID 验证通过，旧版可迁移，卸载保留图片 |

**第一版的完成标准**是用户能给 Agent 一个链接，由 Agent 自己完成可以自动处理的安装和诊断，只在浏览器安装、登录和项目授权等确需用户操作的地方停下。下载量、商店审核、真实费用及 macOS 兼容性均不在验收前作保证。
