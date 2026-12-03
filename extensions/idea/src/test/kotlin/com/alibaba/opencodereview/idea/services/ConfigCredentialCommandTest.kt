// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package com.alibaba.opencodereview.idea.services

import com.alibaba.opencodereview.idea.model.OcrJson
import kotlinx.serialization.encodeToString
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ConfigCredentialCommandTest {
    @Test
    fun `custom command credentials are ready without exposing the command`() {
        val config = parseConfig(
            """{"provider":"fixture","custom_providers":{"fixture":{"url":"https://example.test","protocol":"openai","model":"fixture-model","api_key_cmd":"printf fixture-credential"}}}""",
        )!!
        assertTrue(isConfigReady(config))
        val serialized = OcrJson.encodeToString(config)
        assertTrue(serialized.contains("\"hasApiKeyCommand\":true"))
        assertFalse(serialized.contains("printf fixture-credential"))
        assertFalse(serialized.contains("api_key_cmd"))
    }

    @Test
    fun `legacy command credentials are ready without exposing the command`() {
        val config = parseConfig(
            """{"llm":{"url":"https://example.test","model":"fixture-model","auth_token_cmd":"printf fixture-credential"}}""",
        )!!
        assertTrue(isConfigReady(config))
        val serialized = OcrJson.encodeToString(config)
        assertTrue(serialized.contains("\"hasAuthTokenCommand\":true"))
        assertFalse(serialized.contains("printf fixture-credential"))
        assertFalse(serialized.contains("auth_token_cmd"))
    }

    @Test
    fun `empty and non-string commands are not credentials`() {
        for (value in listOf("\"\"", "\"   \"", "42", "false", "{}")) {
            val custom = parseConfig(
                """{"provider":"fixture","custom_providers":{"fixture":{"url":"https://example.test","protocol":"openai","model":"fixture-model","api_key_cmd":$value}}}""",
            )!!
            val legacy = parseConfig(
                """{"llm":{"url":"https://example.test","model":"fixture-model","auth_token_cmd":$value}}""",
            )!!
            assertFalse(isConfigReady(custom))
            assertFalse(isConfigReady(legacy))
        }
    }

    @Test
    fun `a command does not replace missing endpoint settings`() {
        for (field in listOf("url", "protocol", "model")) {
            val raw = """{"provider":"fixture","custom_providers":{"fixture":{"url":"https://example.test","protocol":"openai","model":"fixture-model","api_key_cmd":"printf fixture-credential"}}}"""
            val incomplete = raw.replace(Regex("\"$field\":\"[^\"]*\""), "\"$field\":\"\"")
            assertFalse(isConfigReady(parseConfig(incomplete)))
        }
    }
}
