# Bundled MCP Extend

![Build and Release](https://github.com/codexvn/bundled-mcp-extend/actions/workflows/build.yml/badge.svg)

面向 JetBrains IDE 内置的 Model Context Protocol（MCP）Server 的通用扩展插件。它解决的核心问题是：官方 MCP 工具集无法停止或重启正在运行的配置，本插件为此提供了一个带 `forceRestart` 开关的替换实现。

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

### 安装

1. 从 Releases 页面下载最新的 zip，或者按下一节自行构建。
2. 打开 IDE，进入 Settings → Plugins，点击右上角的齿轮图标，选择 Install Plugin from Disk，选中下载的 zip 文件。
3. 重启 IDE。安装完成后，工具清单中的 `execute_run_configuration` 就是替换版本。

### 从源码构建

```bash
./gradlew buildPlugin
```

默认配置会从 JetBrains 仓库解析 IntelliJ IDEA 2026.3 平台依赖，构建过程需要访问外网；首次构建会自动下载 Gradle 发行版与 Java 25 工具链。本机已经安装 IDEA 2026.3 或更高版本时，可以追加 `-PideLocalPath=<IDE 安装路径>` 直接使用本地副本加速构建。构建产物位于 `build/distributions/` 目录。

### 通过 MCP 客户端调用

连接 IDE 内置 MCP Server 之后，替换后的工具签名如下：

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

### 注意事项

- 安装本插件后，官方的 `execute_run_configuration` 会被替换，官方支持的 `filePath + line` 临时配置运行模式随之不可用；卸载插件即可恢复官方行为。
- 当前已在 IntelliJ IDEA 2026.3（build 263）上完成安装与端到端验证；平台要求 2026.3 及以上版本。欢迎通过 issue 反馈在其他 IDE 上的使用情况。
