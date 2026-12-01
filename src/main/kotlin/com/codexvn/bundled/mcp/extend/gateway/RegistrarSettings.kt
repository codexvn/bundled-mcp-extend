package com.codexvn.bundled.mcp.extend.gateway

import com.intellij.openapi.components.Service
import com.intellij.openapi.components.SimplePersistentStateComponent
import com.intellij.openapi.components.State
import com.intellij.openapi.components.Storage
import com.intellij.credentialStore.CredentialAttributes
import com.intellij.ide.passwordSafe.PasswordSafe

@Service(Service.Level.APP)
@State(name = "BundledMcpRegistrarSettings", storages = [Storage("bundledMcpRegistrar.xml")])
class RegistrarSettings : SimplePersistentStateComponent<RegistrarSettings.SettingsState>(SettingsState()) {
    class SettingsState : com.intellij.openapi.components.BaseState() {
        var port by property(DEFAULT_PORT)
        var url by string("")
        var authEnabled by property(false)
    }

    companion object {
        const val DEFAULT_PORT = 23630
        private val credentials = CredentialAttributes("Bundled MCP Extend Gateway Token")
        fun token(): String = PasswordSafe.instance.getPassword(credentials).orEmpty()
        fun setToken(value: String) = PasswordSafe.instance.setPassword(credentials, value.ifEmpty { null })
    }
}
