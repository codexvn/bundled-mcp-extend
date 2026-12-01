# Bundled MCP Extend

![Build and Release](https://github.com/codexvn/bundled-mcp-extend/actions/workflows/build.yml/badge.svg)

面向 JetBrains IDE 内置的 Model Context Protocol（MCP）Server 的通用扩展插件。插件扩展运行配置工具，并可将 IDE 的 MCP 地址注册到本地 Gateway，由 Gateway 提供稳定的连接入口。

## 项目背景与目的

JetBrains 从 2025.2 起在各个 IDE 中内置了 MCP Server，让 Claude Code、Codex 等外部编码代理可以直接操作 IDE。然而在运行配置这个场景上，官方工具集没有提供「停止」或「重启」能力：`execute_run_configuration` 走的是未经封装的底层启动接口，当配置已经在运行时再次调用，IDE 不会像点击 Run 按钮那样提示「关闭并重跑」，而是并行启动第二个实例，随后两个实例争抢同一个端口（官方仓库的 [issue #13](https://github.com/JetBrains/mcp-jetbrains/issues/13) 记录了这个行为）。对于用 IDE 运行 Spring Boot 这类常驻服务的开发者来说，代理无法自助完成「改完代码后重启服务」这个最常见的操作。

本插件通过 MCP Server 插件开放的两个扩展点补上这块能力：

- `mcpServer.mcpToolset`：注册一个与官方同名的 `execute_run_configuration` 工具作为替换实现；
- `mcpServer.mcpToolFilterProvider`：按 fullyQualifiedName 隐藏官方同名工具，只保留替换版本。

启动逻辑复用官方工具内部使用的执行函数，因此「构建先行、输出落盘、退出码上报」等行为与原生工具保持一致。

## 目前的功能

替换后的 `execute_run_configuration` 在官方参数（`configurationName`、`timeout`、`waitForExit`）的基础上新增两个开关：

- `forceRestart`（默认 false）：为 true 时，先对该配置的所有运行实例执行优雅停止（单个实例最多等待 15 秒，超时则中止重启并报告原因），然后启动新实例；返回值中的 `stoppedSessions` 列出被停止的会话。为 false 且配置正在运行时，调用直接失败并提示传入 `forceRestart`，不再静默地启动第二个实例。
- `isDebug`（默认 false）：为 true 时以 Debug 执行器启动进程。调用在进程启动后即返回，不等待断点挂起；断点交互仍使用官方 `xdebug_*` 工具族。

该插件只依赖平台层与各 IDE 内置的 MCP Server 插件，没有使用任何 IDEA 专属模块，因此同一份构建产物可以安装在 IntelliJ IDEA、WebStorm、PyCharm、Rider 等基于 IntelliJ 平台的 IDE 上。

## 使用方法

本插件覆盖两个场景。只需要重启运行配置时，安装插件后直接连接 IDE 内置 MCP Server 即可。需要让多个 IDE 使用稳定入口时，同时启动 Gateway 并启用注册器。

### 场景一：重启运行配置

1. 按「安装」一节安装插件并重启 IDE。
2. 在 MCP 客户端中连接 IDE 内置 MCP Server；各 IDE 会显示自己的端口，端口变化时需要同步更新客户端配置。
3. 调用替换后的 `execute_run_configuration` 工具。

替换后的工具在官方参数（`configurationName`、`timeout`、`waitForExit`）的基础上新增两个开关：

- `forceRestart`（默认 false）：为 true 时，先对该配置的所有运行实例执行优雅停止（单个实例最多等待 15 秒，超时则中止重启并报告原因），然后启动新实例；返回值中的 `stoppedSessions` 列出被停止的会话。为 false 且配置正在运行时，调用直接失败并提示传入 `forceRestart`，不再静默地启动第二个实例。
- `isDebug`（默认 false）：为 true 时以 Debug 执行器启动进程。调用在进程启动后即返回，不等待断点挂起；断点交互仍使用官方 `xdebug_*` 工具族。

```text
execute_run_configuration(
    configurationName: String,     // 要执行的运行配置名称
    timeout: Int = 10000,          // waitForExit=true 时的等待上限（毫秒）
    waitForExit: Boolean = true,   // false 表示进程启动后立即返回
    forceRestart: Boolean = false, // true 表示先停止所有运行实例再启动
    isDebug: Boolean = false,      // true 表示使用 Debug 执行器
)
```

重启常驻服务（例如 Spring Boot 后端）的典型调用方式是传入 `configurationName=<服务名>, forceRestart=true, waitForExit=false`：进程启动后调用立即返回，返回值中的 `fullOutputPath` 指向运行日志的临时文件，可以据此确认启动进度。

### 场景二：统一注册和转发 MCP 地址

在这个场景中，插件把每个 IDE 的内置 MCP Server 地址持续上报给本地 Gateway；MCP 客户端只需要连接按产品划分的固定地址。IDE 端口变化或 IDE 重启后，插件会继续上报当前地址，客户端配置不需要跟着修改。

#### 启动 Gateway

Gateway 使用 Go 1.23 或更高版本构建。在仓库根目录执行：

```bash
cd gateway
go build -o jetbrains-mcp-gateway .
./jetbrains-mcp-gateway
```

在 Windows PowerShell 中，使用以下命令构建和启动：

```powershell
cd gateway
go build -o ../build/jetbrains-mcp-gateway.exe .
../build/jetbrains-mcp-gateway.exe
```

Gateway 监听本机 `127.0.0.1:23630`，打开 `http://127.0.0.1:23630/` 可以查看已注册的 IDE。启动时可通过 `-port` 指定端口，通过 `-token` 为注册接口启用 Bearer 鉴权；不指定令牌时注册接口不要求鉴权。MCP 转发接口不要求鉴权，本机进程均可访问。命令行参数可能被本机进程查看，请谨慎使用令牌。

Gateway 首次启动时会在运行账户的用户配置目录中创建 `JetBrainsMcpGateway/port` 文件，默认内容为 `23630`。Windows 默认路径为 `%APPDATA%\JetBrainsMcpGateway\port`；修改该文件后需要重启 Gateway，监听端口不能被其他程序占用。每个 IDE 在 Settings → Tools → MCP Registrar 中独立配置 Gateway URL；启用鉴权时填写对应令牌，令牌由 IDE 的密码管理器保存。保存设置后，注册器会在下次续约时使用新配置。

插件在项目打开后自动上报 IDE 产品名称和内置 MCP Server 的当前端口，每 10 秒续约一次。IDE 退出或 MCP Server 停止后，注册记录最多在 35 秒内过期。Gateway 启动时 IDE 已经运行，插件也会在下一次续约时注册。

#### 连接 MCP 客户端

每个产品名称有一个固定的 Streamable HTTP 入口，格式为 `http://127.0.0.1:23630/mcp/<产品名称>`，例如 IntelliJ IDEA 使用 `intellijidea`，WebStorm 使用 `webstorm`。产品名称使用完整的小写名称，状态页面会显示当前已注册产品的入口。其他 IDE 无需预先配置产品名单。工具调用中的 `projectPath` 由 IDE 内置 MCP Server 处理。

如果不发布到 JetBrains Marketplace，也可以把本仓库作为自定义插件仓库：在 Settings → Plugins → Manage Plugin Repositories 中添加 `https://raw.githubusercontent.com/codexvn/bundled-mcp-extend/main/updatePlugins.xml`。发布流程会维护该索引，并让插件 ZIP 从 GitHub Release 的 HTTPS 地址下载。

如果同一产品同时有多个有效注册，Gateway 返回错误，直到只剩一个有效注册。Gateway 不主动清理 MCP 会话；客户端显式结束会话，或 IDE 地址变化使会话失去对应注册时，客户端需要重新初始化。Gateway 只监听本机，转发 IDE 的 Streamable HTTP 接口，不提供旧版 SSE 入口。

### 安装

1. 从 Releases 页面下载最新的 zip，或者按下一节自行构建。
2. 打开 IDE，进入 Settings → Plugins，点击右上角的齿轮图标，选择 Install Plugin from Disk，选中下载的 zip 文件。
3. 重启 IDE。安装完成后，工具清单中的 `execute_run_configuration` 就是替换版本。

如果之前安装过插件 ID 为 `com.codexvn.idea-mcp-extend` 的旧版 MCP Extend，先禁用或卸载旧版，再安装新版，避免两个插件同时提供同名工具。

### 从源码构建

```bash
./gradlew buildPlugin
```

默认配置会从 JetBrains 仓库解析 IntelliJ IDEA 2026.3 平台依赖，构建过程需要访问外网；首次构建会自动下载 Gradle 发行版与 Java 25 工具链。本机已经安装 IDEA 2026.3 或更高版本时，可以追加 `-PideLocalPath=<IDE 安装路径>` 直接使用本地副本加速构建。构建产物位于 `build/distributions/` 目录。

### 注意事项

- 安装本插件后，官方的 `execute_run_configuration` 会被替换，官方支持的 `filePath + line` 临时配置运行模式随之不可用；卸载插件即可恢复官方行为。
- 当前已在 IntelliJ IDEA 2026.3（build 263）上完成安装与端到端验证；平台要求 2026.3 及以上版本。欢迎通过 issue 反馈在其他 IDE 上的使用情况。
