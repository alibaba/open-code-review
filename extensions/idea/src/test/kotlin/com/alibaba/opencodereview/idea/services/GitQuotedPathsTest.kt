// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package com.alibaba.opencodereview.idea.services

import java.io.File
import java.nio.file.Files
import kotlin.test.Test
import kotlin.test.assertEquals
import org.junit.Assume.assumeTrue

class GitQuotedPathsTest {
    private val paths = listOf("na\u00efve \"file\".ts", "\u4e2d\u6587\tfile.ts", "emoji \uD83D\uDE00\"file.ts", "ascii \"file\".ts")

    @Test
    fun `decodes both literal and octal UTF-8 within C quotes`() {
        val cases = listOf(
            "\"na\u00efve\\\"file.ts\"" to "na\u00efve\"file.ts",
            "\"\u4e2d\u6587\\tfile.ts\"" to "\u4e2d\u6587\tfile.ts",
            "\"emoji \uD83D\uDE00\\\"file.ts\"" to "emoji \uD83D\uDE00\"file.ts",
            "\"na\\303\\257ve\\\"file.ts\"" to "na\u00efve\"file.ts",
        )
        for ((quoted, expected) in cases) assertEquals(expected, unquoteGitPath(quoted))
    }

    @Test
    fun `preserves quoted Unicode in untracked workspace files`() = verifyGitPaths("untracked")

    @Test
    fun `preserves quoted Unicode in tracked workspace files`() = verifyGitPaths("workspace")

    @Test
    fun `preserves quoted Unicode in commit files`() = verifyGitPaths("commit")

    @Test
    fun `preserves quoted Unicode in branch files`() = verifyGitPaths("branch")

    private fun verifyGitPaths(mode: String) {
        assumeTrue("Quotes and tabs are not legal Windows filenames", File.separatorChar != '\\')
        assumeTrue("git is not on PATH", runCatching {
            ProcessBuilder("git", "--version").redirectErrorStream(true).start().waitFor() == 0
        }.getOrDefault(false))
        val repo = Files.createTempDirectory("ocr-idea-quoted-paths-").toFile()
        try {
            git(repo, "init", "-q")
            git(repo, "config", "user.email", "test@example.com")
            git(repo, "config", "user.name", "Test User")
            git(repo, "config", "commit.gpgsign", "false")
            File(repo, "base.ts").writeText("export const base = true;\n")
            if (mode == "workspace") {
                paths.forEach { File(repo, it).writeText("export const value = 1;\n") }
            }
            git(repo, "add", ".")
            git(repo, "commit", "-q", "-m", "base")
            git(repo, "branch", "-M", "main")
            if (mode == "branch") git(repo, "checkout", "-q", "-b", "feature")
            paths.forEach { File(repo, it).writeText("export const value = 2;\n") }
            if (mode == "commit" || mode == "branch") {
                git(repo, "add", ".")
                git(repo, "commit", "-q", "-m", "change")
            }

            // The IDE always uses false. True also checks the original octal-byte contract.
            for (quotePath in listOf("false", "true")) {
                fun output(vararg args: String) = git(repo, "-c", "core.quotepath=$quotePath", *args)
                val files = when (mode) {
                    "commit" -> parseNameStatus(output(*commitShowNameStatusArgs("HEAD")))
                    "branch" -> parseNameStatus(output("diff", "--name-status", "main...feature"))
                    else -> buildWorkspaceFiles(
                        output("diff", "--name-status", "HEAD"),
                        output("diff", "--cached", "--name-status"),
                        output("ls-files", "--others", "--exclude-standard"),
                    )
                }
                assertEquals(paths.sorted(), files.map { it.path }.sorted(), "$mode core.quotepath=$quotePath")
                for (file in files) assertEquals("export const value = 2;\n", File(repo, file.path).readText())
            }
        } finally {
            repo.deleteRecursively()
        }
    }

    private fun git(repo: File, vararg args: String): String {
        val process = ProcessBuilder(listOf("git") + args).directory(repo).redirectErrorStream(true).start()
        val output = process.inputStream.bufferedReader().use { it.readText() }
        assertEquals(0, process.waitFor(), "git ${args.joinToString(" ")} failed: $output")
        return output
    }
}
