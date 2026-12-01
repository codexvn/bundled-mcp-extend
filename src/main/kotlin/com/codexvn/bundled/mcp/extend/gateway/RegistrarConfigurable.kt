package com.codexvn.bundled.mcp.extend.gateway

import com.intellij.openapi.components.service
import com.intellij.openapi.options.Configurable
import com.intellij.openapi.options.ConfigurationException
import com.intellij.ui.components.JBLabel
import com.intellij.ui.components.JBTextField
import com.intellij.util.ui.FormBuilder
import javax.swing.JComponent
import javax.swing.JCheckBox
import javax.swing.JPasswordField
import java.net.URI

class RegistrarConfigurable : Configurable {
    private var urlField: JBTextField? = null
    private var authBox: JCheckBox? = null
    private var tokenField: JPasswordField? = null

    override fun getDisplayName(): String = "MCP Registrar"

    override fun createComponent(): JComponent {
        val field = JBTextField(30)
        val auth = JCheckBox("Use Bearer authentication")
        val token = JPasswordField(30)
        auth.addActionListener { token.isVisible = auth.isSelected }
        urlField = field
        authBox = auth
        tokenField = token
        return FormBuilder.createFormBuilder()
            .addLabeledComponent("Gateway URL:", field)
            .addComponent(auth)
            .addComponent(token)
            .addComponentFillVertically(JBLabel(), 0)
            .panel
    }

    override fun isModified(): Boolean =
        urlField?.text?.trim() != effectiveUrl() || authBox?.isSelected != service<RegistrarSettings>().state.authEnabled || String(tokenField?.password ?: charArrayOf()) != RegistrarSettings.token()

    private fun effectiveUrl(): String {
        val state = service<RegistrarSettings>().state
        return state.url?.takeIf { it.isNotBlank() } ?: "http://127.0.0.1:${state.port}"
    }

    override fun apply() {
        val value = urlField?.text?.trim().orEmpty().trimEnd('/')
        val uri = try { URI(value) } catch (_: java.net.URISyntaxException) { throw ConfigurationException("Invalid Gateway URL.") }
        if (uri.scheme !in listOf("http", "https") || uri.host == null || uri.rawUserInfo != null || uri.rawQuery != null || uri.rawFragment != null) throw ConfigurationException("Gateway URL must be an HTTP or HTTPS URL without credentials, query or fragment.")
        val token = String(tokenField?.password ?: charArrayOf())
        if (authBox?.isSelected == true && token.isBlank()) throw ConfigurationException("Enter a Bearer token.")
        service<RegistrarSettings>().state.url = value
        service<RegistrarSettings>().state.authEnabled = authBox?.isSelected == true
        RegistrarSettings.setToken(token)
    }

    override fun reset() {
        urlField?.text = effectiveUrl()
        authBox?.isSelected = service<RegistrarSettings>().state.authEnabled
        tokenField?.text = RegistrarSettings.token()
        tokenField?.isVisible = authBox?.isSelected == true
    }

    override fun disposeUIResources() {
        urlField = null
        authBox = null
        tokenField = null
    }
}
