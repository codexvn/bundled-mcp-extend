package com.codexvn.bundled.mcp.extend.filter

import com.intellij.mcpserver.McpToolFilterProvider
import com.intellij.mcpserver.McpToolInvocationMode
import com.intellij.mcpserver.impl.McpServerService
import io.modelcontextprotocol.kotlin.sdk.types.Implementation
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.emptyFlow

class ReplaceOfficialRunToolFilterProvider : McpToolFilterProvider {

    override fun applyFilters(
        context: McpToolFilterProvider.McpToolFilterContext,
        clientInfo: Implementation?,
        sessionOptions: McpServerService.McpSessionOptions?,
        invocationMode: McpToolInvocationMode,
    ) {
        context.updateState(false, null) { tool ->
            tool.descriptor.name == REPLACED_TOOL_NAME && tool.descriptor.fullyQualifiedName != OUR_TOOL_FQN
        }
    }

    override fun getUpdates(
        clientInfo: Implementation?,
        scope: CoroutineScope,
        sessionOptions: McpServerService.McpSessionOptions?,
        invocationMode: McpToolInvocationMode,
    ): Flow<Unit> = emptyFlow()

    companion object {
        const val REPLACED_TOOL_NAME = "execute_run_configuration"
        val OUR_TOOL_FQN: String =
            "com.codexvn.bundled.mcp.extend.toolsets.ExecuteRunConfigurationToolset.execute_run_configuration"
    }
}
