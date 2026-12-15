# Flow CLI

通过当前用户已登录的 Chrome 或 Edge 项目生成 PNG。支持 Windows x64、macOS Apple Silicon 和 Intel。运行只需要浏览器扩展和一个可执行文件。无需 MCP、Node.js 或本地网络端口。

已在 Windows Edge 用 x1 实测自动填写提示词、点击“开始生成”、等待结果和保存 PNG。macOS 两种架构已交叉编译，尚未实机验证。

## 安装

解压到固定目录。以下命令假设当前目录是解压后的目录。

- Windows PowerShell 运行 `.\flow.exe install`。
- macOS 终端运行 `chmod +x ./flow`，然后运行 `./flow install`。Mac 构建尚未签名或公证。
- 安装命令将当前程序的绝对路径注册到当前用户的 Edge 和 Chrome。移动程序后请重新运行。它不会修改 PATH。可选用 PATH 内的固定位置存放程序，或直接使用绝对路径调用。
- 在 `edge://extensions` 或 `chrome://extensions` 开启开发人员模式，选择“加载解压缩的扩展”，选中 `extension` 文件夹。更新扩展后重新加载扩展并刷新项目。

## 使用

1. 打开 [Google Flow](https://flow.google.com/) 的目标项目，选择“所有媒体”并保持在顶部。收起聊天侧栏，关闭“Flow 智能体”，选择图片模式，清空提示框和参考素材。
2. 选择模型、比例和张数，检查费用。生成命令沿用页面设置。如果选了 x2，会提交一次请求并等待两张图。
3. 在项目页点击橙色纸船图标 **Flow CLI**，核对弹窗里的项目、模型和输出规格，再打开连接开关。出现 **已连接** 和 **ON** 后，本机同一系统账户下的程序都能发起生成。浏览器会自动启动一个本机进程。
4. 点击图标只会打开面板，查看状态不会改变连接。点底部命令可以复制，点「查看项目」可以回到已绑定的标签页。关闭开关、刷新、在已绑定的标签页离开项目或关闭该页都会断开连接。先调用状态命令确认项目和张数。生图时保持该页面打开，不要同时编辑提示词或切换页面。生成可能消耗 Flow 点数。
5. `flow status` 中的 `autoSubmit: true` 表示当前扩展支持自动提交。`flow generate` 会自动点击一次“开始生成”，等待新图片并传回 CLI。无需手动点击。若按钮被遮挡、项目切换或设置发生变化，扩展会停止，避免误提交。

```sh
flow status
flow generate "一只蓝色纸船" -o ./boat.png
```

未设置 PATH 时使用 `.\flow.exe` 或 `./flow` 代替 `flow`。省略 `-o` 时写入当前目录，以随机文件名保存。多张结果按返回顺序命名为 `boat.png`、`boat-2.png` 等。请使用空闲文件名，默认不覆盖。保存网页结果图块的实际像素，统一输出 PNG，单张上限 20 MiB。

成功时退出码为 0，标准输出为一行 JSON。例如单张结果可能如下。

```json
{"success":true,"count":1,"path":"D:\\images\\boat.png","paths":["D:\\images\\boat.png"]}
```

失败时退出码非 0，返回 `success: false` 和 `error`。同一时间只处理一个请求。提交后即使关闭开关或退出 CLI，已提交的云端任务也可能继续。出现超时、连接中断、图片缺失时，先检查 Flow 项目，不要自动重试。

## 自动点击权限

从 0.4.0 起，扩展使用浏览器的 `debugger` 权限。该权限范围较广，浏览器在执行时可能短暂显示调试提示。代码只在生成请求就绪时连接已绑定的 Flow 标签页，重新核对项目、提示词和按钮位置，发送一次鼠标按下和松开事件后断开。状态查询、等待出图和取图都不需要调试连接。CLI 不能指定点击坐标或调试命令。若提示无法连接，请检查其他调试工具是否占用该标签页，并先核实项目中是否已有任务。

## 工作原理

扩展用 Native Messaging 连接由浏览器启动的同一份 CLI 程序。Windows 使用当前用户的命名管道，macOS 使用 `~/.flow-cli/flow.sock`。仅绑定一个标签页和一个项目，支持普通和多账号的项目地址。工具不导出 Google 登录凭证。通信设计参考 [Blade Bridge](https://github.com/LLRHook/claude-extension-communication)。

### 移除

先关掉开关，并从浏览器移除扩展。仅删除本工具创建的注册项和文件。Windows 的注册项位于 `HKCU\Software\Microsoft\Edge\NativeMessagingHosts\com.googleflow.bridge` 和 `HKCU\Software\Google\Chrome\NativeMessagingHosts\com.googleflow.bridge`，配置文件为 `%APPDATA%\FlowCLI\com.googleflow.bridge.json`。macOS 的配置文件名是 `com.googleflow.bridge.json`，位于 `~/Library/Application Support/` 下的 `Google/Chrome/NativeMessagingHosts/` 与 `Microsoft Edge/NativeMessagingHosts/`。最后可删除 CLI 文件。

## 源码构建与测试

在 `cli` 目录执行 `go test ./...`、`go vet ./...` 和 `go build -o ../flow.exe .`。macOS 构建使用 `GOOS=darwin GOARCH=arm64 go build -o ../flow .`，Intel 机器使用 `amd64`。在仓库根目录运行 `npm ci` 和 `npm test` 测试模拟 DOM。测试不会触发真实生图。
