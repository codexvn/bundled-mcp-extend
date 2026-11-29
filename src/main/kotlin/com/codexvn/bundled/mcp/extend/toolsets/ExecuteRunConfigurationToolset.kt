package com.codexvn.bundled.mcp.extend.toolsets

import com.intellij.execution.ExecutionManager
import com.intellij.execution.ui.RunContentDescriptor
import com.intellij.mcpserver.McpToolset
import com.intellij.mcpserver.annotations.McpDescription
import com.intellij.mcpserver.annotations.McpTool
import com.intellij.mcpserver.mcpFail
import com.intellij.mcpserver.project
import com.intellij.mcpserver.toolsets.util.RunConfigurationExecutionOutput
import com.intellij.mcpserver.toolsets.util.executeRunConfiguration
import com.intellij.openapi.util.Condition
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable

class ExecuteRunConfigurationToolset : McpToolset {

    override fun displayName(): String = "Bundled MCP Extend · Execution"

    @McpTool(name = "execute_run_configuration")
    @McpDescription(
        """
        Run an existing run configuration by name — drop-in replacement for the built-in tool,
        adding a `forceRestart` flag.

        - If the configuration is already running and `forceRestart` is not set, the call fails
          with a clear message instead of silently starting a second instance.
        - With `forceRestart=true`, all running instances of the configuration are stopped first
          (graceful destroy, up to 15 seconds each), then a fresh instance is started with the
          configured launch values.

        Launch behavior matches the built-in tool: with `waitForExit=true` the call waits up to
        `timeout` milliseconds for process termination and omits `exitCode` when the timeout
        expires; with `waitForExit=false` it returns right after the process starts.
        `fullOutputPath` points to a temp file with the full raw output that keeps growing while
        the process is alive. With `isDebug=true` the process starts with the Debug executor; the
        call does not wait for breakpoint suspension — use the xdebug_* tools for breakpoint
        interaction.
        """
    )
    suspend fun execute_run_configuration(
        @McpDescription("Name of the existing run configuration to execute")
        configurationName: String,
        timeout: Int = 10000,
        waitForExit: Boolean = true,
        @McpDescription("When true, all running instances of the configuration are stopped before starting a fresh one.")
        forceRestart: Boolean = false,
        @McpDescription("When true, the process is launched with the Debug executor instead of Run.")
        isDebug: Boolean = false,
    ): RestartResult {
        val project = currentCoroutineContext().project
        val running: List<RunContentDescriptor> =
            ExecutionManager.getInstance(project).getRunningDescriptors(
                Condition { it.name == configurationName }
            )
        if (running.isNotEmpty() && !forceRestart) {
            mcpFail(
                "Run configuration '$configurationName' is already running (${running.size} instance(s)). " +
                    "Call again with forceRestart=true to stop it and start a fresh instance."
            )
        }
        val stoppedSessions = mutableListOf<String>()
        if (forceRestart) {
            for (descriptor in running) {
                val handler = descriptor.processHandler ?: continue
                if (handler.isProcessTerminated) continue
                val sessionName = descriptor.displayName ?: "execution-${descriptor.executionId}"
                handler.destroyProcess()
                val terminated = withContext(Dispatchers.IO) { handler.waitFor(STOP_TIMEOUT_MS) }
                if (!terminated) {
                    mcpFail("Instance '$sessionName' did not terminate within ${STOP_TIMEOUT_MS / 1000} s; aborting restart.")
                }
                stoppedSessions += sessionName
            }
        }
        val output: RunConfigurationExecutionOutput = executeRunConfiguration(
            configurationName = configurationName,
            filePath = null,
            line = null,
            timeout = timeout,
            waitForExit = waitForExit,
            programArguments = null,
            workingDirectory = null,
            envs = null,
            isDebug = isDebug,
        )
        return RestartResult(
            stoppedSessions = stoppedSessions,
            exitCode = output.exitCode,
            output = output.output,
            fullOutputPath = output.outputPath?.toString(),
        )
    }

    private companion object {
        const val STOP_TIMEOUT_MS: Long = 15_000L
    }
}

@Serializable
data class RestartResult(
    val stoppedSessions: List<String>,
    val exitCode: Int? = null,
    val output: String? = null,
    val fullOutputPath: String? = null,
)
