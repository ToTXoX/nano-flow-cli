# Nano Flow

让本机 Agent 调用已登录的 Chrome 或 Edge 中的 Google Flow 项目，自动生图并返回原图。v0.8.4 包含轻量扩展、本机客户端、网页控制台和兼容 API。无需 MCP、Node.js、独立浏览器或远程调试端口。

## 第一次使用

1. 解压完整安装包。Windows 双击 `Setup.cmd`，Mac 双击 `Setup.command`。安装器会打开网页控制台。
2. 点击控制台的「连接指南」，复制**安装后的扩展目录**。在 Chrome 打开 `chrome://extensions`，或在 Edge 打开 `edge://extensions`。启用开发者模式，点击「加载解压缩的扩展」，选择刚复制的目录。安装器会在这个目录生成配对文件，不能直接加载压缩包内的扩展。
3. 在已登录的浏览器中打开一个 [Google Flow](https://flow.google.com/) 项目主页。已有页面需刷新一次。进入「所有媒体」，使用控制台或 API 时选择图片模型和 **x1**。
4. 在控制台点击「连接项目」。两款浏览器都启用扩展时可从下拉菜单选择。核对项目和图片设置后即可生成并下载原图。

首次绑定后，后台客户端会记住浏览器配置和项目。扩展图标上的 ON 仅表示已连接本机客户端，项目是否就绪以控制台为准。无需每次点击扩展。使用完可点「断开连接」清除绑定。

### 打开控制台

以后双击安装目录或解压包中的 `Console.cmd`（Windows）或 `Console.command`（Mac），也可运行 `flow web`。控制台和 API 共用 [http://127.0.0.1:8765/](http://127.0.0.1:8765/)。每个系统用户只运行一个服务，重复启动会打开已有控制台。`flow api` 启动同一服务，不自动打开网页。请保留首次启动服务的终端。

- 网页支持提示词、图片比例、最多四张参考图和原图下载。生成记录只保留当前标签页最近八张网页生图结果，刷新前请下载。
- 在「API 服务」中可复制地址、密钥和模型 ID。首次启动读取 `FLOW_API_KEY`，未设置时生成临时密钥。暂停和恢复 API 不影响控制台或当前密钥。运行 `flow api` 也会恢复已暂停的接口。
- 若端口被其他程序占用，会报错并停止。需要改端口时先退出服务，再运行 `flow web --port 8877` 或 `flow api --port 8877`。之后不带端口的启动命令和 `flow api info` 会发现运行中的地址。用 `flow web --no-open` 可以只打印地址。
- 关闭标签页不会停止服务。在「使用帮助」中点击「退出服务」或在首次启动的终端按 Ctrl+C，可同时停止控制台和 API。要断开项目连接，请先点击「断开连接」。

### 只使用命令行

也可以在解压目录运行以下命令。Windows PowerShell 请把 `flow` 换成 `.\flow.exe`，macOS 用 `./flow`。

```sh
flow setup
# 加载 setup 输出的扩展目录并打开项目后继续
flow start
flow doctor --json
```

使用 `flow start --browser edge` 或 `flow start --browser chrome` 明确指定浏览器。如果只有一份扩展在线，直接执行 `flow start` 即可。使用期间保持浏览器和项目标签页打开。切换项目时先运行 `flow stop`，再选择项目并重新连接。

**从 0.7 升级**。等任务结束，停止旧 API，关闭旧版纸船开关并移除旧扩展，再运行新版安装程序。升级会清理受管理的旧宿主注册和校验一致的旧文件。加载新扩展目录后刷新项目页。旧 API 需要用新版程序重启。使用过远程调试预览版的用户可以关闭浏览器的远程调试设置。

## 交给 Agent 安装

把下面这段话发给能在本机执行命令的 Agent。安装包见 [最新正式版](https://github.com/ToTXoX/nano-flow-cli/releases/latest)，Agent 可以直接读取 [最新版本清单](https://github.com/ToTXoX/nano-flow-cli/releases/latest/download/release.json)。

> 帮我安装 Nano Flow，仓库是 https://github.com/ToTXoX/nano-flow-cli 。按 README 检查已有安装，使用我提供的完整安装包或校验过的匹配发行包。运行 setup 和 doctor，告诉我还需要在浏览器做什么。只检查连接，先不要生图。

1. **先检查**。优先检查下表中的固定路径，用 `flow --version` 和 `flow capabilities --json` 核对工具身份。已经安装就先运行 `flow doctor --json`。其他同名程序请保留。
2. **安装一次**。从同一 Release 读取 `release.json`，匹配 `artifacts` 中的 `os` 和 `arch`，下载 `file` 并核对 `sha256`，也可对照 `SHA256SUMS`。找不到匹配版本或校验失败就停止。完整解压，用包内的 `.\flow.exe setup --json` 或 `./flow setup --json`。保留返回的 `executablePath`、`extensionPath` 和 `skillPath`。检查 `capabilities` 中的 `browser.requiresExtension` 是否为 true。PATH 尚未刷新或同名命令冲突时用 `executablePath`。
3. **连接项目**。已有绑定先检查状态。未连接时，由用户在浏览器中加载安装返回的 `extensionPath`，打开项目后运行 `flow start`。同一系统账户下的本机程序可以向绑定项目发起请求。再运行 `doctor --json`，读取 `ready`、`project`、`settings` 和 `count`，无需生成测试图。

| 平台 | 发行包匹配值 | 固定命令路径 |
| --- | --- | --- |
| Windows x64 | `windows / amd64` | `%LOCALAPPDATA%\NanoFlow\bin\flow.exe` |
| Mac Apple Silicon | `darwin / arm64` | `~/Library/Application Support/NanoFlow/bin/flow` |
| Mac Intel | `darwin / amd64` | 同上 |

支持 Skill 的 Agent 可读取 [SKILL.md](skills/nano-flow/SKILL.md)。需要自动发现时，将 `skillPath` 对应的整个 `nano-flow` 文件夹复制到用户指定的 Agent 或项目技能目录。安装器不会改动其他 Agent 的全局配置。

### 读懂诊断

`doctor --json` 不会填写内容、切换模式或生成图片。退出码 0 表示检查完成，`ready: true` 表示可以继续核对当前项目和网页设置。检查不会启动浏览器或发起授权。以下也列出 `start --json` 的连接错误。

| `code` | 下一步 |
| --- | --- |
| `FLOW_NOT_CONNECTED` | 执行 `flow start` |
| `SETUP_REQUIRED` | 从完整包执行 `flow setup`，再加载返回的扩展目录 |
| `EXTENSION_OFFLINE` | 核对是否加载了安装目录中的新版扩展，检查浏览器是否开启 |
| `BIND_REQUIRED` | 扩展已在线，请打开项目并执行 `flow start` |
| `CHOOSE_BROWSER` | 指定 `--browser edge` 或 `--browser chrome`，同一浏览器仅启用一份扩展 |
| `PROJECT_REQUIRED`、`MULTIPLE_PROJECTS` | 只保留一个目标项目主页 |
| `PROJECT_DETAIL`、`PROJECT_CHANGED` | 返回原项目主页，或断开再绑定 |
| `BROWSER_IN_USE` | 执行 `flow stop` 后切换浏览器 |
| `RECONNECTING`、`PAGE_NOT_READY` | 等待扩展和原项目恢复。休眠页面请切回该标签页，首次加载扩展后刷新一次 |
| `VERSION_MISMATCH` | 停止并更新客户端，重启 API |
| `DRAFT_PRESENT` | 请用户处理现有草稿，保留已有内容 |
| `MODE_SWITCH_REQUIRED` | 生成时自动切换。要提前确认设置，可执行 `flow prepare --json` |
| `SETTINGS_UNAVAILABLE` | 确认已进入所有媒体并选择图片模式，检查张数 |
| `BUSY` | 等待任务结束后再检查 |
| `READY` | 对照用户需求检查模型、比例和张数。仅在用户要求生成时提交 |

## 日常生图

**Agent 查询命令时请用 `flow --help` 或 `flow capabilities --json`**。两者都在本机离线执行。旧版可能把 `flow generate --help` 当成提示词，不能用它探测版本。

当 `capabilities` 返回的 `generate.flags` 包含 `--prompt` 时，可以用 `flow help generate`、`flow generate --help` 或 `flow generate -h` 查看生图帮助。即使已传入提示词，独立的帮助参数也会让命令直接返回。未知选项、缺少提示词或重复指定提示词都会报错并停止。

```sh
flow doctor --json
flow generate "一只蓝色纸船"
flow generate "参考这只纸船的折痕，放到清晨的湖面上" --ratio 9:16 --reference ./boat.png -o ./lake.png
```

新版保留上述写法，也支持 `flow generate --prompt "一只蓝色纸船"`。Agent 在用户明确要求生图后，可用单个参数 `--prompt=提示词` 传入原文，包括以 `-` 开头的文本。

生成可能消耗 Flow 额度。CLI 和 API 会在生成前按需收起智能体侧栏、关闭“Flow 智能体”，并将视频模式切换为图片模式。切换后保持直接生图模式，沿用网页记住的图片模型和张数。用户只要一张时，请先确认网页为 **x1**。

`flow status`、`flow doctor --json` 和 `flow api info --json` 分别返回模型（`modelId`、`modelName`）、比例（`aspectRatio`）和张数（`count`）。例如，Flow 的 `crop_portrait` 对应 `3:4`，`crop_landscape` 对应 `4:3`。比例无法识别时 `aspectRatio` 为 `null`，仍可识别模型。未指定比例时保留网页设置，指定比例时会在提交前核对选择结果。

CLI 和 API 都通过 Flow 的「下载 → 原始大小」获取文件。结果卡片仅用于识别新图。无法取得原图时会报错，不会回退到预览图或重新生成。

- `--ratio 9:16`（也可写 `--aspect-ratio`）让客户端自动选择网页里的宽高比。省略则沿用当前设置。比例以模型菜单为准，无法选择时会停止。成功切换后网页保留新比例。
- `--reference ./boat.png`（也可写 `--ref`）可以重复传入。最多 4 张 PNG、JPEG 或 WebP，合计不超过 12 MiB。只传有权上传的图片。原文件内容会上传至 Google Flow，可能留在项目中，即使随后生成失败。未确认素材添加成功时不会提交，请先检查提示框。
- 两个参数都可单独使用。图片路径只由 CLI 读取，HTTP 客户端须传图片数据。

### 连接恢复

扩展会自动重连本机客户端。每次请求都重新定位已绑定的项目主页。查看大图时暂停，返回主页或刷新后即可继续。重启浏览器后请在原个人资料中打开同一项目。重启电脑后运行 `flow web`、`flow api` 或 `flow start` 恢复后台。切换 Google 账号前请先断开。连接恢复不会重试生图。

客户端不覆盖草稿，也不自动重放中断的任务。项目路径、提示词、素材和生成设置都会在点击前核对。网页改版、登录限制、锁屏、后台节流等可能影响执行。休眠时本地任务会暂停。此版本尚未验证真实 Google 登录和锁屏生图。Mac 构建未签名或公证。

CLI 和 API 都会在点击前记录已有图片，提交后跟踪新卡片和媒体 ID。标题大小写或末尾句号变化不影响匹配。Flow 改写标题时，客户端也能通过生成中的卡片追踪结果。如果提交前页面没有媒体卡片、设置为 x1，且提交后提示框已清空、只有一张新图持续出现至少一秒，客户端也可直接回传这张图。等待期间请保持项目页打开，避免同时手动生成或切换项目。若无法确认图片归属，客户端会报错，不会自动重试。

未设置 PATH 时使用 `.\flow.exe` 或 `./flow` 代替 `flow`。**省略 `-o` 可保留原文件字节和元数据**，在当前目录自动保存为 `flow-<请求 ID>.jpg` 或 `.png`。指定 `-o boat.png`、`.jpg` 或 `.jpeg` 时，仅当格式不同时按原始宽高转码，转码可能丢失元数据，JPEG 编码有损。多张结果按顺序命名为 `boat.png`、`boat-2.png` 等。请使用空闲文件名，默认不覆盖。每张原文件上限 20 MiB，每边最多 8192 像素。

成功时退出码为 0，标准输出为一行 JSON。例如单张结果可能如下。

```json
{"success":true,"count":1,"path":"D:\\images\\boat.png","paths":["D:\\images\\boat.png"]}
```

失败时退出码非 0，读取 `success: false`、`error`、`code`、`action` 和 `submission`。`SUBMISSION_UNKNOWN` 表示可能已提交。`SAVE_FAILED` 时先检查 `paths` 和原项目，优先找回已生成图片。同一时间只处理一个请求。提交后即使退出 CLI，已提交的云端任务也可能继续。出现超时、连接中断、图片缺失时，先检查 Flow 项目，不要自动重试。

## Nano Banana API 兼容模式

已有程序或技能可以继续用 Google Gen AI SDK。开发时把客户端的服务地址和密钥换成本机配置，发布时切回 Google。仅实现 [Nano Banana 图片生成](https://ai.google.dev/gemini-api/docs/image-generation) 和 [generateContent](https://ai.google.dev/api/generate-content) 的同步单轮子集。此项目独立于 Google。

### 查询 Model ID 和接入信息

```sh
flow api models
flow api info
```

- `flow api models` 离线列出网页模型名称和本机可填的 **Model ID**。例如网页选中 Nano Banana 2 时，可以填 `gemini-3.1-flash-image`。这些 ID 是本机兼容名称，切换到 Google 官方服务时请核对官方支持的模型。
- `flow api info` 显示 **Base URL**、服务状态、密钥来源、认证头、当前网页模型、比例、张数和 REST 地址。自定义端口用 `flow api info --port 8877`。两个查询都不会启动服务或生成图片。查询结果不显示密钥。在运行服务的终端输入 `c` 并回车，即可复制当前密钥。
- Agent 可用 `flow api models --json` 或 `flow api info --json`（也可写作 `flow api config --json`）。读取 `baseUrl`、`modelId` 和 `models[].id`。无法确认网页模型时 `modelId` 为 `null`。检查 `ready` 判断本机服务和网页设置是否就绪，密钥有效性需另外通过认证请求确认。

### 启动

1. 用同一新版安装包更新 CLI，重启 API 服务并按上文连接项目。API 会在切换到直接生图模式后检查 Nano Banana 模型、指定的比例和 **x1**。设置不符时不会提交。
2. 在终端运行 `flow api`。默认只监听 `http://127.0.0.1:8765`，按 Ctrl+C 停止。需要其他端口时运行 `flow api --port 8877`，同时修改客户端的地址。
3. 要在启动时直接复制密钥，运行 `flow api --copy-key`，此时终端不会打印密钥。也可在服务终端输入 `c` 并回车再次复制。注意系统剪贴板历史可能保留密钥。首次用 `flow api` 启动且未设置 `FLOW_API_KEY` 时，终端会显示本次运行的随机密钥。把它填入客户端的 API Key 配置。若要更换固定密钥，请退出服务后用新的 `FLOW_API_KEY` 重新启动。请单独生成本机密钥，不要向本机接口发送 Google 密钥。
4. 将 SDK 的 `baseUrl`（Python 为 `base_url`）设为 `http://127.0.0.1:8765`。SDK 会追加版本号，直接发 REST 请求时需在路径中包含版本号。建议超时 250 秒，关闭自动重试，防止重复提交。

### 同一程序切换本机和官方服务

[Python 示例](examples/nano_banana.py) 使用 `models.generate_content`。[JavaScript 示例](examples/nano-banana.mjs) 使用 `interactions.create`。任选一个运行，每次调用会请求生成一张图片。在另一个终端进入解压目录，把下面的占位值替换为本机密钥。

```powershell
# Windows PowerShell
$env:FLOW_API_KEY = "替换为本机密钥"
$env:IMAGE_PROVIDER = "flow"
python -m pip install google-genai
python examples/nano_banana.py "白色背景上的一只纸船"
```

```sh
# macOS
export FLOW_API_KEY='替换为本机密钥'
export IMAGE_PROVIDER=flow
npm install @google/genai
node examples/nano-banana.mjs "白色背景上的一只纸船"
```

以上两个示例都能在 Windows 和 macOS 使用。依赖只需为示例程序安装。建议在独立目录运行示例，避免改变现有项目依赖。

| 示例配置 | 本机 Flow | Google 官方 |
| --- | --- | --- |
| `IMAGE_PROVIDER` | `flow`（默认） | `google` |
| 密钥变量 | `FLOW_API_KEY` | `GEMINI_API_KEY` |
| 地址 | `http://127.0.0.1:8765` | 使用 SDK 默认地址，清除自定义地址覆盖 |
| 实际模型 | 网页选中的模型 | 请求指定的模型 |

`IMAGE_PROVIDER` 是这两个示例的开关。已有应用可使用自己的配置方式。官方模式直接由应用调用 Google，按对应账号计费。本机连接失败时示例不会自动切换到官方服务。

### REST 与兼容范围

两个版本前缀 `/v1` 和 `/v1beta` 均可使用。用请求头 `x-goog-api-key` 传本机密钥，也兼容 `?key=`。为避免密钥出现在日志中，优先使用请求头。服务面向本机程序，不开放跨站浏览器请求。

| 方法和路径 | 输入与输出 |
| --- | --- |
| `GET /v1beta/models` | 列出本机识别的模型名，不触发生图 |
| `GET /v1beta/models/{model}` | 查询某个兼容名称 |
| `POST /v1beta/models/{model}:generateContent` | 在 `contents[0].parts` 传 `text` 和可选的 `inlineData`，读取 `candidates[0].content.parts[0].inlineData.data` |
| `POST /v1beta/interactions` | 输入 `model` 和 `input`（字符串或 text、image 块数组），读取 `steps[0].content[0].data` 或 SDK 的 `output_image.data` |

例如，下面是发给 `/v1beta/models/gemini-3.1-flash-image:generateContent` 的 JSON 请求体。

```json
{
  "contents": [{"role":"user","parts":[{"text":"白色背景上的一只纸船"}]}],
  "generationConfig": {"responseModalities":["IMAGE"],"imageConfig":{"aspectRatio":"16:9"}}
}
```

使用参考图时，在上述 `parts` 数组中加入 `{"inlineData":{"mimeType":"image/png","data":"<Base64>"}}`。保留描述目标的文字块。`interactions` 对应的 `input` 可传 `[{"type":"text","text":"把纸船放到湖面上"},{"type":"image","mime_type":"image/png","data":"<Base64>"}]`。将 `<Base64>` 换为纯 Base64 字符串，不带 data URL 前缀。两种接口都不读取本机路径或远程 URL。

- 模型名用于兼容已有调用，不会自动切换网页模型。可使用 `gemini-nano-banana-3`、`gemini-3.1-flash-image-preview`、`gemini-3-pro-image-preview` 等。实际模型见响应头 `X-Flow-Model` 和响应的 `modelVersion` 或 `model`。如果必须使用指定模型，先在网页选好。
- 每次只提交一张，默认返回原文件的 Base64。按 `inlineData.mimeType` 或 `mime_type` 识别 JPEG 或 PNG。仅在需要转码时指定 `generationConfig.imageConfig.mimeType` 或 `response_format.mime_type` 为 `image/png` 或 `image/jpeg`，宽高保持不变。接口在内存中处理图片，文件由客户端保存。提示词和生成结果会保留在当前 Flow 项目中。提示词最长 10000 字符，含 Base64 的请求体上限 18 MiB。
- 可用 `imageConfig.aspectRatio` 或 `response_format.aspect_ratio` 自动设置比例，无法应用时不提交。比例省略时沿用网页设置。支持 `IMAGE` 或 `TEXT` 与 `IMAGE` 的组合，结果只包含图片。不支持指定分辨率、多轮会话、工具、流式或批量任务。
- 错误采用 `error.code`、`error.status`、`error.message`。401 表示密钥不匹配，409 表示接口忙。400 请查看参数或连接状态。若在提交后超时或中断，先检查项目，避免重复生成。

## 工作原理与隐私

CLI 和 API 通过当前用户的 Windows 命名管道或 macOS 的 `~/.flow-cli/bridge.sock` 连接后台进程。扩展主动连接 `ws://127.0.0.1:8768/bridge`。安装器在本机生成随机配对密钥，双方通过随机挑战校验身份。请勿分享安装目录中的 `extension/pair.json`。该密钥与 API 密钥相互独立。

扩展只向 `https://flow.google.com/` 注入页面脚本，使用本地存储记住浏览器配置标识，用定时器和闹钟恢复连接。提交时短暂使用 `debugger` 权限在目标页点击生成按钮，浏览器可能显示调试提示条。无需访问 Google 登录凭据。客户端将浏览器名称、配置标识和项目路径写入安装目录中的 `.nano-flow-project.json`。同一系统账户下的程序可以向绑定项目发起请求。

## 卸载

1. 等生图完成，先退出网页控制台并从浏览器扩展管理页移除 Nano Flow。使用 `flow api` 时先按 Ctrl+C 停止服务。
2. 在解压包或安装目录双击 **Uninstall.cmd**（Windows）或 **Uninstall.command**（Mac），按 `Y` 确认。也可以直接执行 `flow uninstall`，Agent 使用 `flow uninstall --json`。命令行不会再次询问。

卸载会断开空闲连接，移除安装器添加的 PATH、客户端及随包安装的 Skill。浏览器资料、用户图片、解压包和自行复制到其他地方的 Skill 会保留。

<details>
<summary>卸载入口位置、旧版兼容与 Agent 返回码</summary>

| 平台 | 已安装的卸载入口 |
| --- | --- |
| Windows | `%LOCALAPPDATA%\NanoFlow\Uninstall.cmd` |
| macOS | `~/Library/Application Support/NanoFlow/Uninstall.command` |

已打开的终端需要重开才能看到 PATH 变化。

- **旧版用户**。v0.7.0 的 `setup` 用户可直接运行新版解压包中的卸载入口，无需先升级。请先关掉旧版纸船开关。旧版 Windows 没有记录 PATH 来源，只清理与固定安装目录完全匹配的 `NanoFlow\bin` 项。通过 `flow install` 原地注册的用户只移除本工具的注册，保留原程序。
- **Agent**。生成中返回 `BUSY`，不会中断任务。若返回 `DISCONNECT_REQUIRED`，关闭旧版开关再试。已卸载时再次用包内程序运行会返回 `NOT_INSTALLED`。浏览器自身的扩展条目由用户移除。

</details>

## 源码构建与测试

在 `cli` 目录执行 `go test ./...`、`go vet ./...` 和 `go build -o ../flow.exe .`。macOS 构建使用 `GOOS=darwin GOARCH=arm64 go build -o ../flow .`，Intel 机器使用 `amd64`。在仓库根目录运行 `npm ci` 和 `npm test` 测试模拟 DOM。测试不会触发真实生图。设置 `NANO_FLOW_BROWSER_TEST=1` 后运行 `go test -count=1 -run TestConsoleBrowser` 检查控制台。使用支持命令行加载测试扩展的浏览器，可设置 `NANO_FLOW_EXTENSION_TEST=edge` 或 `chrome`，执行 `go test -count=1 -run TestExtensionBrowser -v` 在临时浏览器中验证本地模拟项目、原图回传及断开重连。测试 Chrome 时用 `NANO_FLOW_TEST_CHROME` 指定 Chrome for Testing 的可执行文件路径。另设 `NANO_FLOW_IDLE_TEST=1` 可验证空闲保活。

### 自动构建安装包

[GitHub Actions 工作流](.github/workflows/release.yml) 复用同一份打包脚本。普通分支提交不会触发发布，生成的压缩包无需提交到 Git。

- **试构建**。在 Actions → Build Nano Flow → Run workflow 选择分支。完成后从 Artifacts 下载 `nano-flow-packages`，内含三个安装包、`release.json` 和 `SHA256SUMS`。手动运行不会创建 Release。
- **自动发布**。更新 `cli/agent.go` 中的版本，先推送版本提交，再单独推送对应的 `vX.Y.Z` 标签。工作流检查版本、测试网页操作脚本并交叉编译。Windows x64、Mac Apple Silicon 和 Mac Intel 分别执行 Go 测试，核对压缩包并离线运行对应的 CLI。全部通过后，工作流自动公开发布 GitHub Release，并检查三个安装包、`release.json` 和 `SHA256SUMS` 的上传状态。测试不会启动浏览器或消耗生成额度。

### 本地复现

在仓库根目录运行 `python scripts/package.py`，用 Go 和 Python 3.9+ 构建三平台独立包、`release.json` 与 `SHA256SUMS`，输出到 `dist/v<版本号>/`。构建脚本只打包清单中的文件，不对外发布。浏览器 DOM 测试使用 npm，用户安装和 Agent 调用均不依赖 npm。
可在对应系统运行 `python scripts/verify_package.py dist/v<版本号>`，核对当前平台的包并离线执行 `capabilities --json`。
