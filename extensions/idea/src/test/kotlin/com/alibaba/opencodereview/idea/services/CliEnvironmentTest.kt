// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package com.alibaba.opencodereview.idea.services

import java.io.File
import java.nio.file.Files
import kotlin.test.Test
import kotlin.test.assertEquals
import org.junit.Assume.assumeTrue

class CliEnvironmentTest {
    @Test
    fun `installed OCR does not require Node or npm`() = verifyEnvironment(false, false, true)

    @Test
    fun `installed OCR does not require npm`() = verifyEnvironment(true, false, true)

    @Test
    fun `npm installation remains available`() = verifyEnvironment(true, true, true)

    @Test
    fun `Node and npm alone are not an OCR installation`() = verifyEnvironment(true, true, false)

    @Test
    fun `missing OCR remains unavailable without installation tools`() = verifyEnvironment(false, false, false)

    private fun verifyEnvironment(node: Boolean, npm: Boolean, ocr: Boolean) {
        assumeTrue("Executable shell fixtures require POSIX", File.separatorChar != '\\')
        assumeTrue("This fixture supplies resolved paths through the shell cache", System.getenv("OCR_SKIP_SHELL_RESOLVE").isNullOrBlank())
        val directory = Files.createTempDirectory("ocr-environment-").toFile()
        val cache = ShellEnv::class.java.getDeclaredField("cachedEnv").apply { isAccessible = true }
        val previousEnv = cache.get(ShellEnv)
        @Suppress("UNCHECKED_CAST")
        val bins = ShellEnv::class.java.getDeclaredField("binCache").apply { isAccessible = true }
            .get(ShellEnv) as MutableMap<String, String>
        val previousBins = bins.toMap()
        try {
            cache.set(ShellEnv, System.getenv() + ("PATH" to directory.absolutePath))
            bins.clear()
            for ((name, available) in listOf("node" to node, "npm" to npm, "ocr" to ocr)) {
                val file = File(directory, name)
                if (available) {
                    file.writeText("#!/bin/sh\nprintf 'v1.0.0\\n'\n")
                    check(file.setExecutable(true))
                }
                bins[name] = file.absolutePath
            }
            val service = CliService()
            val env = service.checkEnvironment()
            assertEquals(node, env.node.ok)
            assertEquals(node && npm, env.npm.ok)
            assertEquals(ocr, env.ocr.ok)
            assertEquals(ocr, service.isAvailable())
            if (ocr) assertEquals("v1.0.0", env.ocr.version)
        } finally {
            cache.set(ShellEnv, previousEnv)
            bins.clear()
            bins.putAll(previousBins)
            directory.deleteRecursively()
        }
    }
}
