package com.codexvn.bundled.mcp.extend.gateway

import com.intellij.mcpserver.impl.McpServerService
import com.intellij.openapi.application.ApplicationInfo
import com.intellij.openapi.application.ApplicationNamesInfo
import com.intellij.openapi.components.Service
import com.intellij.openapi.components.service
import com.intellij.openapi.diagnostic.logger
import com.intellij.openapi.project.Project
import com.intellij.openapi.startup.ProjectActivity
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.io.IOException
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.time.Duration
import java.util.UUID
import java.util.Locale
import java.util.concurrent.atomic.AtomicBoolean

class RegistrarStartupActivity : ProjectActivity {
    override suspend fun execute(project: Project) {
        service<McpRegistrar>().start()
    }
}

@Service(Service.Level.APP)
class McpRegistrar(private val scope: CoroutineScope) {
    private val started = AtomicBoolean(false)
    private val registrationId = UUID.randomUUID().toString()
    private val client = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(2)).build()
    private val log = logger<McpRegistrar>()

    fun start() {
        if (!started.compareAndSet(false, true)) return
        scope.launch(Dispatchers.IO) {
            while (isActive) {
                try {
                    register()
                } catch (e: CancellationException) {
                    throw e
                } catch (e: IOException) {
                    log.debug("Unable to register with the local MCP gateway", e)
                } catch (e: InterruptedException) {
                    Thread.currentThread().interrupt()
                    throw CancellationException("MCP gateway registration interrupted").apply { initCause(e) }
                }
                delay(HEARTBEAT_INTERVAL_MS)
            }
        }
    }

    private fun register() {
        val mcp = McpServerService.getInstance()
        if (!mcp.isRunning || mcp.port !in 1..65535) return
        val settings = service<RegistrarSettings>().state
        val gatewayPort = settings.port
        if (gatewayPort !in 1..65535) {
            log.warn("Configured MCP gateway port must be between 1 and 65535")
            return
        }
        val payload = buildJsonObject {
            put("product", productName())
            put("port", mcp.port)
            put("registrationId", registrationId)
        }
        val baseUrl = settings.url?.takeIf { it.isNotBlank() } ?: "http://127.0.0.1:$gatewayPort"
        val builder = HttpRequest.newBuilder(URI.create("${baseUrl.trimEnd('/')}/register"))
            .timeout(Duration.ofSeconds(3))
            .header("Content-Type", "application/json")
            .POST(HttpRequest.BodyPublishers.ofString(Json.encodeToString(payload)))
        if (settings.authEnabled) builder.header("Authorization", "Bearer ${RegistrarSettings.token()}")
        val request = builder.build()
        val response = client.send(request, HttpResponse.BodyHandlers.discarding())
        if (response.statusCode() !in 200..299) {
            log.warn("MCP gateway registration failed with HTTP ${response.statusCode()}")
        }
    }

    private fun productName(): String {
        val code = ApplicationInfo.getInstance().build.productCode
        return when (code) {
            "IU", "IC" -> "intellijidea"
            "WS" -> "webstorm"
            "PY", "PC" -> "pycharm"
            "RD" -> "rider"
            "GO" -> "goland"
            "DB" -> "datagrip"
            "CL" -> "clion"
            "PS" -> "phpstorm"
            "RM" -> "rubymine"
            "RR" -> "rustrover"
            "DS" -> "dataspell"
            else -> {
                val name = ApplicationNamesInfo.getInstance().fullProductName
                    .lowercase(Locale.ROOT)
                    .replace(Regex("[^a-z0-9]+"), "")
                require(name.isNotEmpty() && name.first().isLetter()) { "IDE product name is invalid" }
                name
            }
        }
    }

    private companion object {
        const val HEARTBEAT_INTERVAL_MS = 10_000L
    }
}
