# Nano Flow

让本机 Agent 用你登录的 Google Flow 项目生图，返回 Flow 原图。Windows x64、macOS Apple Silicon 和 Intel 各有独立包。只需要 Chrome 或 Edge 以及包内的程序和扩展，无需 MCP、Node.js 或常驻 HTTP 服务。

## 交给 Agent 安装

把下面这段话发给能在本机执行命令的 Agent。安装包见 [最新正式版](https://github.com/ToTXoX/nano-flow-cli/releases/latest)，Agent 可以直接读取 [最新版本清单](https://github.com/ToTXoX/nano-flow-cli/releases/latest/download/release.json)。

> 帮我安装 Nano Flow，仓库是 https://github.com/ToTXoX/nano-flow-cli 。按 README 检查已有安装，使用我提供的完整安装包或校验过的匹配发行包。运行 setup 和 doctor，告诉我还需要在浏览器做什么。只检查连接，先不要生图。

1. **先检查**。优先检查下表中的固定路径，用 `flow --version` 和 `flow capabilities --json` 核对工具身份。已经安装就先运行 `flow doctor --json`。其他同名程序请保留。
2. **安装一次**。从同一 Release 读取 `release.json`，匹配 `artifacts` 中的 `os` 和 `arch`，下载 `file` 并核对 `sha256`，也可对照 `SHA256SUMS`。找不到匹配版本或校验失败就停止。完整解压，用包内的 `.\flow.exe setup --json` 或 `./flow setup --json`。保留返回的 `executablePath`、`extensionPath` 和 `skillPath`。安装器在当前用户下注册 Chrome、Edge 并尝试添加命令目录。首次安装或 `pathStatus` 为 `conflict`、`manual` 时请直接用 `executablePath`。
3. **连接项目**。首次使用由用户在 `edge://extensions` 或 `chrome://extensions` 开启开发人员模式，选择“加载解压缩的扩展”，选中 `extensionPath`。登录 [Google Flow](https://flow.google.com/)，进入目标项目，点击橙色纸船，打开连接开关。开启后同一系统账户下的程序都能向这个项目提交生图请求。再次运行 `doctor --json`，读取 `ready`、`project`、`settings` 和 `count`，无需生成测试图。

| 平台 | 发行包匹配值 | 固定命令路径 |
| --- | --- | --- |
| Windows x64 | `windows / amd64` | `%LOCALAPPDATA%\NanoFlow\bin\flow.exe` |
| Mac Apple Silicon | `darwin / arm64` | `~/Library/Application Support/NanoFlow/bin/flow` |
| Mac Intel | `darwin / amd64` | 同上 |

支持 Skill 的 Agent 可读取 [SKILL.md](skills/nano-flow/SKILL.md)。需要自动发现时，将 `skillPath` 对应的整个 `nano-flow` 文件夹复制到用户指定的 Agent 或项目技能目录。安装器不会改动其他 Agent 的全局配置。

### 自己安装

完整解压，Windows 双击 `Setup.cmd`，Mac 双击 `Setup.command`，然后按上面的第 3 步连接。安装成功后会自动打开固定扩展目录。Mac 两种架构均已通过 GitHub Actions 离线测试，尚未签名、公证或验证浏览器生图，系统可能阻止直接打开。Windows Edge 已实测自动生成，v0.7 安装和连接检查可独立于生图执行。

首次安装请从固定目录加载扩展。以前从别处加载过的用户请先检查加载位置，切换到新目录后再删除旧副本。重复安装可以修复缺失的文件。更新后在浏览器重载扩展并刷新项目，重新打开连接。旧命令 `flow install` 仍只注册当前程序路径，移动该程序后需重新注册。

### 读懂诊断

`doctor --json` 只读，不会打开网页、修改草稿或试生成。退出码 0 表示检查完成，`ready: true` 表示可以继续核对当前项目和网页设置。`extensionDetected: null` 表示尚未确认扩展状态。

| `code` | 下一步 |
| --- | --- |
| `HOST_NOT_REGISTERED` | 用完整包执行 `setup --json` |
| `FLOW_NOT_CONNECTED` | 核对已加载扩展并在目标项目中开启连接 |
| `VERSION_MISMATCH` | 加载支持的 0.6.x 或 0.7.x 扩展，刷新并重连 |
| `DRAFT_PRESENT` | 请用户处理现有草稿，保留已有内容 |
| `MODE_SWITCH_REQUIRED` | 生成时自动切换。要提前确认设置，可执行 `flow prepare --json` |
| `SETTINGS_UNAVAILABLE` | 确认已进入所有媒体并选择图片模式，检查张数 |
| `BUSY` | 等待任务结束后再检查 |
| `READY` | 对照用户需求检查模型、比例和张数。仅在用户要求生成时提交 |

## 日常生图

```sh
flow doctor --json
flow generate "一只蓝色纸船"
flow generate "参考这只纸船的折痕，放到清晨的湖面上" --ratio 9:16 --reference ./boat.png -o ./lake.png
```

生成可能消耗 Flow 额度。CLI 和 API 会在生成前按需收起智能体侧栏、关闭“Flow 智能体”，并将视频模式切换为图片模式。切换后保持直接生图模式，沿用网页记住的图片模型和张数。用户只要一张时，请先确认网页为 **x1**。

从 v0.7.3 起，CLI 和 API 都通过 Flow 的「下载 → 原始大小」获取文件。结果卡片仅用于识别新图。无法取得原图时会报错，不会回退到预览图，也不会重新生成。`flow status` 中的 `originalImages: true` 表示扩展支持原图。更新时请一起更换客户端、本机宿主和扩展，重启 API 并刷新项目页。

- `--ratio 9:16`（也可写 `--aspect-ratio`）让扩展自动选择网页里的宽高比。省略则沿用当前设置。比例以模型菜单为准，无法选择时会停止。成功切换后网页保留新比例。
- `--reference ./boat.png`（也可写 `--ref`）可以重复传入。最多 4 张 PNG、JPEG 或 WebP，合计不超过 12 MiB。只传有权上传的图片。原文件内容会上传至 Google Flow，可能留在项目中，即使随后生成失败。未确认素材添加成功时不会提交，请先检查提示框。
- 两个参数都可单独使用。图片路径只由 CLI 读取，HTTP 客户端须传图片数据。

`flow status`、`flow doctor --json`、`flow api info` 和打开扩展面板都不会切换模式。智能体模式下图片设置可能不可见。可选的 `flow prepare --json` 会切换模式并返回当前设置，不填写提示词、不生成图片。已有草稿或参考素材时会停止。若切换过程中断开连接、切换项目或无法确认控件，扩展也会停止。

1. 打开 [Google Flow](https://flow.google.com/) 的目标项目，选择“所有媒体”并保持在顶部。先处理提示框中的草稿和参考素材。
2. 选择模型和张数，检查费用。未传比例时使用页面设置。如果选了 x2，会提交一次请求并等待两张图。
3. 在项目页点击橙色纸船图标 **Flow CLI**，核对弹窗里的项目、模型和输出规格，再打开连接开关。出现 **已连接** 和 **ON** 后，本机同一系统账户下的程序都能发起生成。浏览器会自动启动一个本机进程。
4. 点击图标只会打开面板，查看状态不会改变连接。点底部命令可以复制，点「查看项目」可以回到已绑定的标签页。开关绑定当前标签页、账号和项目。手动关掉开关、关闭标签页、切换账号或离开项目会解除绑定。先调用状态命令确认项目和张数。生图时请留在项目主页，避免同时编辑提示词或切换页面。生成可能消耗 Flow 点数。
5. `flow status` 中的 `autoSubmit: true` 表示当前扩展支持自动提交。`flow generate` 会自动点击一次“开始生成”，等待新图片并传回 CLI。无需手动点击。若按钮被遮挡、项目切换或设置发生变化，扩展会停止，避免误提交。

**连接恢复**（扩展 v0.7.4 起）

- 在同一标签页点开项目内的图片详情，扩展显示「已暂停」，开关仍开启。返回项目主页后自动恢复。刷新主页或网页连接意外中断时，扩展会自动重连同一项目，保留本机宿主连接。无需重启 API。
- 暂停或重连时，`flow status` 显示 `connected: true`、`ready: false` 和原因 `reason`。此时生成请求会被拒绝，不会排队。可用 `flow doctor --json` 检查项目是否就绪。
- 重连只恢复连接，不会重发中断的生图请求。若生成过程中刷新或离开主页，请先检查项目里的结果和草稿。浏览器重启、扩展重载或本机宿主退出后，需要手动重新绑定。

CLI 和 API 都会在点击前记录已有图片，提交后跟踪新卡片和媒体 ID。标题大小写或末尾句号变化不影响匹配。Flow 改写标题时，扩展也能通过生成中的卡片追踪结果。如果提交前页面没有媒体卡片、设置为 x1，且提交后提示框已清空、只有一张新图持续出现至少一秒，扩展也可直接回传这张图。等待期间请保持项目页打开，避免同时手动生成或切换项目。若无法确认图片归属，扩展会报错，不会自动重试。

未设置 PATH 时使用 `.\flow.exe` 或 `./flow` 代替 `flow`。**省略 `-o` 可保留原文件字节和元数据**，在当前目录自动保存为 `flow-<请求 ID>.jpg` 或 `.png`。指定 `-o boat.png`、`.jpg` 或 `.jpeg` 时，仅当格式不同时按原始宽高转码，转码可能丢失元数据，JPEG 编码有损。多张结果按顺序命名为 `boat.png`、`boat-2.png` 等。请使用空闲文件名，默认不覆盖。每张原文件上限 20 MiB，每边最多 8192 像素。

成功时退出码为 0，标准输出为一行 JSON。例如单张结果可能如下。

```json
{"success":true,"count":1,"path":"D:\\images\\boat.png","paths":["D:\\images\\boat.png"]}
```

失败时退出码非 0，读取 `success: false`、`error`、`code`、`action` 和 `submission`。`SUBMISSION_UNKNOWN` 表示可能已提交。`SAVE_FAILED` 时先检查 `paths` 和原项目，优先找回已生成图片。同一时间只处理一个请求。提交后即使关闭开关或退出 CLI，已提交的云端任务也可能继续。出现超时、连接中断、图片缺失时，先检查 Flow 项目，不要自动重试。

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

1. 用同一新版安装包更新 CLI、本机宿主和扩展，重启 API 服务并按上文连接项目。API 会在切换到直接生图模式后检查 Nano Banana 模型、指定的比例和 **x1**。设置不符时不会提交。
2. 在终端运行 `flow api`。默认只监听 `http://127.0.0.1:8765`，按 Ctrl+C 停止。需要其他端口时运行 `flow api --port 8877`，同时修改客户端的地址。
3. 要在启动时直接复制密钥，运行 `flow api --copy-key`，此时终端不会打印密钥。也可在服务终端输入 `c` 并回车再次复制。注意系统剪贴板历史可能保留密钥。默认启动且未设置 `FLOW_API_KEY` 时，终端会显示本次运行的随机密钥。把它填入客户端的 API Key 配置。也可以在两个终端预先设置相同的 `FLOW_API_KEY`。请单独生成本机密钥，不要向本机接口发送 Google 密钥。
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

## 自动点击权限

从 0.4.0 起，扩展使用浏览器的 `debugger` 权限。该权限范围较广，浏览器在执行时可能短暂显示调试提示。代码只在生成请求就绪时连接已绑定的 Flow 标签页，重新核对项目、提示词和按钮位置，发送一次鼠标按下和松开事件后断开。状态查询、等待出图和取图都不需要调试连接。CLI 不能指定点击坐标或调试命令。若提示无法连接，请检查其他调试工具是否占用该标签页，并先核实项目中是否已有任务。

## 工作原理

扩展用 Native Messaging 连接由浏览器启动的同一份 CLI 程序。Windows 使用当前用户的命名管道，macOS 使用 `~/.flow-cli/flow.sock`。仅绑定一个标签页和一个项目，支持普通和多账号的项目地址。工具不导出 Google 登录凭证。通信设计参考 [Blade Bridge](https://github.com/LLRHook/claude-extension-communication)。

## 卸载

从 **v0.7.1** 起，Windows 和 Mac 都可以自动卸载。

1. 等生图完成后，在 `edge://extensions` 或 `chrome://extensions` 移除橙色纸船扩展。使用 `flow api` 时先按 Ctrl+C 停止服务。
2. 在解压包或安装目录双击 **Uninstall.cmd**（Windows）或 **Uninstall.command**（Mac），按 `Y` 确认。也可以直接执行 `flow uninstall`，Agent 使用 `flow uninstall --json`。命令行不会再次询问。

卸载会断开空闲连接，移除当前用户的宿主注册、安装器添加的 PATH、客户端、扩展文件及随包安装的 Skill。用户图片、解压包和自行复制到其他地方的 Skill 会保留。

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

在 `cli` 目录执行 `go test ./...`、`go vet ./...` 和 `go build -o ../flow.exe .`。macOS 构建使用 `GOOS=darwin GOARCH=arm64 go build -o ../flow .`，Intel 机器使用 `amd64`。在仓库根目录运行 `npm ci` 和 `npm test` 测试模拟 DOM。测试不会触发真实生图。

### 自动构建安装包

[GitHub Actions 工作流](.github/workflows/release.yml) 复用同一份打包脚本。普通分支提交不会触发发布，生成的压缩包无需提交到 Git。

- **试构建**。在 Actions → Build Nano Flow → Run workflow 选择分支。完成后从 Artifacts 下载 `nano-flow-packages`，内含三个安装包、`release.json` 和 `SHA256SUMS`。手动运行不会创建 Release。
- **自动发布**。让 `cli/agent.go` 中的版本和 `extension/manifest.json` 保持一致，先推送版本提交，再单独推送对应的 `vX.Y.Z` 标签。工作流检查版本、测试扩展并交叉编译。Windows x64、Mac Apple Silicon 和 Mac Intel 分别执行 Go 测试，核对压缩包并离线运行对应的 CLI。全部通过后，工作流自动公开发布 GitHub Release，并检查三个安装包、`release.json` 和 `SHA256SUMS` 的上传状态。测试不会启动浏览器或消耗生成额度。

### 本地复现

在仓库根目录运行 `python scripts/package.py`，用 Go 和 Python 3.9+ 构建三平台独立包、`release.json` 与 `SHA256SUMS`，输出到 `dist/v<版本号>/`。构建脚本只打包清单中的文件，不对外发布。浏览器 DOM 测试使用 npm，用户安装和 Agent 调用均不依赖 npm。
可在对应系统运行 `python scripts/verify_package.py dist/v<版本号>`，核对当前平台的包并离线执行 `capabilities --json`。
