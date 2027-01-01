// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package com.alibaba.opencodereview.idea.messages

import com.alibaba.opencodereview.idea.FrontendSources
import com.alibaba.opencodereview.idea.model.SupportedLocale
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.descriptors.elementNames
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Check consistency of frontend and host message discriminators (`type` literals).
 *
 * The frontend `frontend/src/shared/messages.ts` is the source of truth. Kotlin mirrors the contract through
 * inbound `WebviewToHost` `when` branch keys and the `@SerialName` annotations on outbound `HostToWebview`
 * and `ConfigPanelHostToWebview` variants. Both sides must have identical discriminator sets:
 *
 * a new frontend type missing from the host `when` becomes `WebviewToHost.Unknown` and is silently ignored;
 * an unknown host `@SerialName` has no frontend `onMessage` branch, so the UI silently fails to update.
 * Both are hard to detect manually because they produce no error; build-time checks expose this drift.
 */
class MessageContractTest {

    /** Match union member discriminators of the form `type: 'xxx'` or `type: "xxx"`. */
    private val typeLiteralRegex = Regex("""\btype:\s*['"]([^'"]+)['"]""")

    @OptIn(ExperimentalSerializationApi::class)
    private fun variantNames(descriptor: SerialDescriptor): Set<String> =
        descriptor.getElementDescriptor(descriptor.getElementIndex("value")).elementNames.toSet()

    // The shared UI enables workspace selection only when GitState.workspaceFolder
    // is supplied by the host. IDEA does not advertise or implement this feature.
    private val vscodeOnlyInboundTypes = setOf("selectWorkspace")
    private val vscodeOnlyOutboundTypes = setOf("workspaceChanged")

    @Test
    fun `inbound discriminators exactly match frontend WebviewToHost`() {
        val variants = WebviewToHost::class.java.declaredClasses
            .filter { it.superclass == WebviewToHost::class.java }
            .minus(setOf(WebviewToHost.Unknown::class.java, WebviewToHost.Malformed::class.java))
        val fromFrontend = typeLiteralsOf("WebviewToHost")
        assertTrue(fromFrontend.containsAll(vscodeOnlyInboundTypes))
        val parsed = (fromFrontend - vscodeOnlyInboundTypes).map { type ->
            val fields = when (type) {
                "getGitState", "getModeFiles" -> ""","mode":"workspace""""
                "openFileDiff" -> ""","path":"a.go","status":"modified","mode":"workspace""""
                "startReview" -> ""","options":{"mode":"workspace"}"""
                "setConfig" -> ""","key":"model","value":"test""""
                "setConfigBatch", "testConnection" -> ""","entries":[]"""
                "deleteCustomProvider", "activateCustomProvider" -> ""","name":"test""""
                "copyToClipboard" -> ""","text":"test""""
                "jumpToComment" -> ""","index":0"""
                "commentAction" -> ""","index":0,"action":"apply""""
                else -> ""
            }
            val message = parseWebviewMessage("""{"type":"$type"$fields}""", SupportedLocale.EN)
            assertTrue("Failed to parse $type: $message", message.javaClass in variants)
            message.javaClass
        }
        assertEquals(variants.toSet(), parsed.toSet())
        assertEquals(variants.size, parsed.size)
    }

    @Test
    fun `sidebar outbound discriminators exactly match frontend HostToWebview`() {
        val allTypes = typeLiteralsOf("HostToWebview")
        assertTrue(allTypes.containsAll(vscodeOnlyOutboundTypes))
        val fromFrontend = allTypes - vscodeOnlyOutboundTypes
        val outboundSidebarTypes = variantNames(HostToWebview.serializer().descriptor)
        assertEquals(
            "Sidebar outbound contract mismatch. Frontend-only: ${fromFrontend - outboundSidebarTypes}; host-only: ${outboundSidebarTypes - fromFrontend}",
            fromFrontend, outboundSidebarTypes,
        )
    }

    @Test
    fun `configuration panel outbound discriminators exactly match frontend ConfigPanelHostToWebview`() {
        val fromFrontend = typeLiteralsOf("ConfigPanelHostToWebview")
        val outboundConfigPanelTypes = variantNames(ConfigPanelHostToWebview.serializer().descriptor)
        assertEquals(
            "Configuration panel outbound contract mismatch. Frontend-only: ${fromFrontend - outboundConfigPanelTypes}; host-only: ${outboundConfigPanelTypes - fromFrontend}",
            fromFrontend, outboundConfigPanelTypes,
        )
    }

    /**
     * Read the member discriminator set for [unionName] in `messages.ts`.
     *
     * Split at `export type <Name> =` and search only that section to avoid mixing the three unions.
     * Require `isNotEmpty` so upstream syntax changes cannot leave the regex matching nothing and silently passing.
     */
    private fun typeLiteralsOf(unionName: String): Set<String> {
        val ts = FrontendSources.file("src/shared/messages.ts").readText()
        val header = "export type $unionName ="
        val start = ts.indexOf(header)
            .also { check(it >= 0) { "Cannot find $header in messages.ts (has the frontend layout changed?)" } }
        val end = ts.indexOf("export type ", start + header.length).let { if (it < 0) ts.length else it }
        val body = ts.substring(start, end)
        val found = typeLiteralRegex.findAll(body).map { it.groupValues[1] }.toSortedSet()
        assertTrue(
            "No type literals matched in $unionName; upstream syntax changed and this test needs updating",
            found.isNotEmpty(),
        )
        return found
    }
}
