# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors

import importlib.util
import json
import os
import shutil
import signal
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = Path("skills/open-code-review/scripts/review_pr.py")
URL = "https://github.com/team/project/pull/42"

GH = """
import json, os, subprocess, sys
from pathlib import Path
if sys.argv[1:3] == ['config', 'get']:
    print('https')
    sys.exit(0)
assert sys.argv[1:4] == ['pr', 'view', '42'], sys.argv
if '--repo' in sys.argv:
    assert sys.argv[sys.argv.index('--repo') + 1] == 'github.com/team/project'
    assert all(key not in os.environ for key in ('GH_REPO', 'GIT_DIR', 'GIT_WORK_TREE'))
else:
    if os.environ.get('EXPECT_GIT_CONTEXT'):
        selected = subprocess.check_output(['git', 'rev-parse', '--show-toplevel'], text=True).strip()
        assert Path(selected) == Path(os.environ['SOURCE']) != Path.cwd()
    else:
        assert Path.cwd() == Path(os.environ['SOURCE'])
    if os.environ.get('EXPECT_GH_REPO'):
        assert os.environ.get('GH_REPO') == 'team/project'
data = json.loads(os.environ['METADATA'])
if Path('review.json').exists():
    assert '--repo' in sys.argv
    latest = os.environ.get('LATEST', '{}')
    if latest == 'unavailable':
        sys.exit(1)
    data.update(json.loads(latest))
print(json.dumps(data))
"""

OCR = """
import json, os, subprocess, sys, time
from pathlib import Path
args = sys.argv[1:]
assert 'GIT_DIR' not in os.environ and 'GIT_WORK_TREE' not in os.environ
with open('calls.jsonl', 'a') as log:
    log.write(json.dumps(args) + '\\n')
mode = os.environ.get('MODE')
if mode == 'policy':
    tree = Path(args[args.index('--repo') + 1])
    head = args[args.index('--to') + 1]
    assert not (tree / '.opencodereview').exists()
    assert subprocess.check_output(['git', '-C', str(tree), 'show', head + ':.opencodereview/rule.json']).strip() == b'not a rule document'
    if os.environ.get('PR_TEST_NATIVE_OCR'):
        preview = subprocess.check_output([os.environ['PR_TEST_NATIVE_OCR'], 'review', '--preview', '--format', 'json',
                                           '--repo', str(tree), '--from', args[args.index('--from') + 1], '--to', head])
        assert any(entry['path'] == 'change.go' and entry['will_review'] for entry in json.loads(preview)['files'])
if mode == 'wait':
    while not Path('resume').exists():
        time.sleep(0.02)
if mode == 'dirty':
    (Path(args[args.index('--repo') + 1]) / 'keep').write_text('retain me')
if mode == 'no-result':
    sys.exit(0)
Path(args[args.index('--output') + 1]).write_text(json.dumps({'comments': [], 'analysis_meta': {'declared_completion': 'partial'}}))
sys.exit(5 if mode == 'failed' else 0)
"""


class InstalledHelper(unittest.TestCase):
    def setUp(self):
        build = ROOT / "dist" / "pr-helper-tests"
        build.mkdir(parents=True, exist_ok=True)
        workspace = tempfile.TemporaryDirectory(dir=build)
        self.addCleanup(workspace.cleanup)
        self.root = Path(workspace.name)
        installed = self.root / "installed" / self.script.relative_to(ROOT)
        shutil.copytree(self.script.parent.parent, installed.parent.parent)
        self.installed = installed
        self.source = self.root / "source"
        self.source.mkdir()
        tools = self.root / "bin"
        tools.mkdir()
        for name, program in (("gh", GH), ("ocr", OCR)):
            executable = tools / name
            executable.write_text(f"#!{sys.executable}\n" + program)
            executable.chmod(0o755)
        self.env = dict(os.environ, HOME=str(self.root), PATH=str(tools) + os.pathsep + os.environ['PATH'],
                        OCR_HOME="", SOURCE=str(self.source), XDG_CONFIG_HOME=str(self.root / "config"), GIT_CONFIG_NOSYSTEM="1")
        self.git("init", "-q", "-b", "release")
        self.git("config", "user.name", "Test")
        self.git("config", "user.email", "test@example.com")
        self.git("config", "--global", f"url.{self.source.as_uri()}.insteadOf", "https://github.com/team/project.git")
        self.git("remote", "add", "origin", "https://github.com/team/project.git")
        self.common = self.commit("initial")
        self.git("switch", "-qc", "topic")
        self.head = self.commit("topic")
        self.git("update-ref", "refs/pull/42/head", self.head)
        self.git("switch", "-q", "release")
        self.base = self.commit("release")
        self.metadata = dict(url=URL, baseRefName="release", baseRefOid=self.base, headRefOid=self.head)
        self.env["METADATA"] = json.dumps(self.metadata)
        (self.source / "staged").write_text("staged")
        self.git("add", "staged")
        (self.source / "initial").write_text("unstaged")
        (self.source / "untracked").write_text("untracked")

    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.source, env=self.env, text=True).strip()

    def commit(self, name, content=None):
        (self.source / name).write_text(name if content is None else content)
        self.git("add", name)
        self.git("commit", "-qm", name)
        return self.git("rev-parse", "HEAD")

    def start(self, *args, cwd=None, **env):
        child = subprocess.Popen([sys.executable, str(self.installed), *args], cwd=cwd or self.source,
                                 env=dict(self.env, **env), stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
        self.addCleanup(self.stop, child)
        return child

    @staticmethod
    def stop(child):
        if child.poll() is None:
            child.terminate()
            child.communicate(timeout=10)

    def finish(self, child, code=0):
        out, err = child.communicate(timeout=30)
        self.assertEqual(child.returncode, code, err + out)
        path = Path(out.strip())
        self.assertTrue(path.is_absolute())
        return path.parent, json.loads(path.read_text())


    def check_nonempty_ocr_home_never_starts_ocr(self):
        marker = self.root / "ocr-started"
        executable = self.root / "bin" / "ocr"
        executable.write_text(f"#!{sys.executable}\nfrom pathlib import Path\nPath({str(marker)!r}).touch()\n")
        for storage in (self.root / "custom storage", self.root / ".opencodereview"):
            with self.subTest(storage=storage):
                child = self.start("42", OCR_HOME=str(storage))
                _, error = child.communicate(timeout=10)
                self.assertNotEqual(child.returncode, 0)
                self.assertIn("OCR_HOME", error)
                self.assertIn("run ocr review directly", error)
                self.assertFalse(marker.exists())

class Standalone(InstalledHelper):
    test_nonempty_ocr_home_never_starts_ocr = InstalledHelper.check_nonempty_ocr_home_never_starts_ocr

    script = ROOT / SCRIPT

    def test_pinned_range_and_checkout(self):
        index = (self.source / ".git/index").read_bytes()
        refs = self.git("show-ref")
        folder, run = self.finish(self.start("42", "--background", "preserve context"))
        self.assertEqual(run["snapshot"], {"target": "release", "base": self.base, "head": self.head})
        self.assertEqual(run["merge_base"], self.common)
        self.assertEqual(run["freshness"], "current")
        self.assertEqual(run["cleanup"], "retained")
        self.assertEqual(json.loads((folder / "calls.jsonl").read_text()), [
            "review", "--repo", str(folder / "worktree"), "--from", self.common, "--to", self.head,
            "--audience", "agent", "--analysis", "--format", "json", "--output", run["result"],
            "--background", "preserve context"])
        self.assertEqual(json.loads(Path(run["result"]).read_text())["analysis_meta"]["declared_completion"], "partial")
        self.assertEqual(Path(run["worktree"]), folder / "worktree")
        self.assertEqual(self.git("-C", run["worktree"], "show", f"{self.head}:topic"), "topic")
        _, cleaned = self.finish(self.start("--cleanup", folder / "run.json"))
        self.assertEqual(cleaned, dict(run, cleanup="complete"))
        self.assertEqual(self.finish(self.start("--cleanup", folder / "run.json"))[1], cleaned)
        self.assertTrue(Path(cleaned["result"]).is_file())
        self.assertFalse((folder / "worktree").exists())
        self.assertFalse((folder / "objects.git").exists())
        self.assertEqual((self.source / ".git/index").read_bytes(), index)
        self.assertEqual(self.git("show-ref"), refs)
        self.assertEqual(self.git("symbolic-ref", "--short", "HEAD"), "release")
        self.assertEqual(self.git("status", "--porcelain").splitlines(), ['M initial', 'A  staged', '?? untracked'])

    def test_bare_number_uses_upstream_default_in_fork(self):
        self.git("remote", "rename", "origin", "upstream")
        self.git("remote", "add", "origin", "https://github.com/contributor/project.git")
        _, run = self.finish(self.start("42"))
        self.assertEqual(run["url"], URL)
        self.assertEqual(run["freshness"], "current")

    def test_gh_repo_applies_only_to_initial_number_lookup(self):
        _, run = self.finish(self.start("42", GH_REPO="team/project", EXPECT_GH_REPO="1"))
        self.assertEqual(run["url"], URL)
        self.assertEqual(run["freshness"], "current")

    def test_git_context_only_selects_the_initial_repository(self):
        _, run = self.finish(self.start("42", cwd=self.root, EXPECT_GIT_CONTEXT="1",
                                        GIT_DIR=str(self.source / ".git"), GIT_WORK_TREE=str(self.source)))
        self.assertEqual(run["url"], URL)
        self.assertEqual(run["freshness"], "current")

    def test_cleanup_is_scoped_to_the_recorded_snapshot(self):
        folder, run = self.finish(self.start("42"))
        manifest = folder / "run.json"
        unrelated = self.root / "run.json"
        shutil.copyfile(manifest, unrelated)
        extra = self.root / "linked"
        self.git("-C", run["worktree"], "worktree", "add", "--detach", extra, self.head)
        for path, reason in ((unrelated, "snapshot cache"), (manifest, "another worktree")):
            child = self.start("--cleanup", path)
            _, error = child.communicate(timeout=10)
            self.assertNotEqual(child.returncode, 0)
            self.assertIn(reason, error)
            self.assertEqual(json.loads(manifest.read_text()), run)
            self.assertEqual(self.git("-C", extra, "rev-parse", "HEAD"), self.head)

    def test_cleanup_discards_local_work_but_preserves_pushed_pr_head(self):
        folder, run = self.finish(self.start("42"))
        tree = Path(run["worktree"])
        result = Path(run["result"]).read_bytes()
        fork = self.root / "fork.git"
        self.git("clone", "--bare", self.source, fork)
        self.git("-C", tree, "switch", "-c", "fix")
        self.git("-C", tree, "config", "user.name", "Test")
        self.git("-C", tree, "config", "user.email", "test@example.com")
        (tree / "topic").write_text("review fix")
        self.git("-C", tree, "commit", "-qam", "fix")
        pushed = self.git("-C", tree, "rev-parse", "HEAD")
        self.git("-C", tree, "push", fork, "HEAD:refs/heads/topic")
        self.git("-C", tree, "commit", "--allow-empty", "-qm", "local only")
        (tree / "topic").write_text("unfinished edit")
        (tree / "untracked").touch()
        _, cleaned = self.finish(self.start("--cleanup", folder / "run.json"))
        self.assertEqual(cleaned, dict(run, cleanup="complete"))
        self.assertFalse(tree.exists())
        self.assertFalse((folder / "objects.git").exists())
        self.assertEqual(Path(run["result"]).read_bytes(), result)
        self.assertEqual(self.git("-C", fork, "rev-parse", "refs/heads/topic"), pushed)
        self.assertEqual(self.git("-C", fork, "show", "topic:topic"), "review fix")

    def test_cleanup_does_not_follow_manually_moved_tree(self):
        folder, run = self.finish(self.start("42"))
        moved = self.root / "moved"
        Path(run["worktree"]).rename(moved)
        child = self.start("--cleanup", folder / "run.json")
        out, error = child.communicate(timeout=10)
        self.assertEqual(child.returncode, 0, error)
        self.assertIn("moved files", error)
        self.assertEqual(json.loads(Path(out.strip()).read_text())["cleanup"], "complete")
        self.assertEqual((moved / "topic").read_text(), "topic")
        self.assertFalse((folder / "objects.git").exists())

    def test_cleanup_refuses_a_replacement_checkout(self):
        folder, run = self.finish(self.start("42"))
        tree = Path(run["worktree"])
        tree.rename(self.root / "original")
        self.git("clone", self.source, tree)
        child = self.start("--cleanup", folder / "run.json")
        _, error = child.communicate(timeout=10)
        self.assertNotEqual(child.returncode, 0)
        self.assertIn("does not belong", error)
        self.assertEqual(self.git("-C", tree, "rev-parse", "HEAD"), self.base)
        self.assertTrue((folder / "objects.git").is_dir())

    def test_partial_clone_retains_an_independent_snapshot(self):
        self.git("config", "uploadpack.allowFilter", "true")
        partial = self.root / "partial"
        self.git("clone", "--filter=blob:none", "--no-checkout", "--single-branch",
                 "-b", "release", "https://github.com/team/project.git", str(partial))
        self.assertEqual(self.git("-C", partial, "rev-parse", "--is-shallow-repository"), "false")
        self.assertIn("?", self.git("-C", partial, "rev-list", "--objects", "--missing=print", "HEAD"))
        folder, run = self.finish(self.start(URL, cwd=partial))
        self.git("update-ref", "refs/pull/42/head", self.base)
        self.source.rename(self.root / "offline-source")
        for rev, name in ((self.head, "topic"), (self.base, "release"), (self.common, "initial")):
            data = subprocess.check_output(["git", "show", f"{rev}:{name}"], cwd=run["worktree"],
                                           env=dict(self.env, GIT_ALLOW_PROTOCOL=""), text=True)
            self.assertEqual(data, name)
        self.assertFalse((folder / "objects.git/objects/info/alternates").exists())

    def test_head_policy_is_evidence_only(self):
        self.git("switch", "-q", "topic")
        policy = self.source / ".opencodereview" / "rule.json"
        policy.parent.mkdir()
        policy.write_text("not a rule document")
        self.git("add", ".opencodereview/rule.json")
        head = self.commit("change.go", "package example\n")
        self.git("update-ref", "refs/pull/42/head", head)
        self.git("switch", "-q", "release")
        _, run = self.finish(self.start("42", MODE="policy", METADATA=json.dumps(dict(self.metadata, headRefOid=head))))
        self.assertEqual(run["cleanup"], "retained")

    def test_configured_mcp_stops_before_ocr(self):
        config = self.root / ".opencodereview" / "config.json"
        config.parent.mkdir()
        for server in ({"command": "not-installed"}, {"type": "remote", "url": "https://example.invalid"}):
            with self.subTest(server=server):
                data = {"MCP_SERVERS": {"example": server}}
                config.write_text(json.dumps(data))
                folder, run = self.finish(self.start("42"), code=1)
                self.assertEqual(run["failed_step"], "policy")
                self.assertIn("MCP", run["error"])
                self.assertFalse((folder / "calls.jsonl").exists())
                self.assertEqual(json.loads(config.read_text()), data)

    def test_changed_git_policy_requires_independent_review(self):
        self.git("switch", "-q", "topic")
        for name in (".gitignore", "nested/.gitattributes", ".gitmodules"):
            with self.subTest(name=name):
                self.git("reset", "--hard", self.head)
                (self.source / name).parent.mkdir(parents=True, exist_ok=True)
                content = "# Policy fixture\n"
                if name == ".gitmodules":
                    self.git("update-index", "--add", "--cacheinfo", f"160000,{self.common},vendor/lib")
                    content = '[submodule "lib"]\n\tpath = vendor/lib\n'
                head = self.commit(name, content)
                self.git("update-ref", "refs/pull/42/head", head)
                folder, run = self.finish(self.start("42", METADATA=json.dumps(dict(self.metadata, headRefOid=head))), code=1)
                self.assertEqual(run["failed_step"], "policy")
                self.assertIn(name, run["error"])
                self.assertFalse((folder / "calls.jsonl").exists())

    def test_explicit_identity_and_freshness(self):
        for delta, expected in (({"baseRefName": "main"}, "stale"), ({"baseRefOid": self.common}, "stale"),
                                ({"headRefOid": self.base}, "stale"), (None, "unverified")):
            with self.subTest(delta=delta):
                args = [URL] if delta else ["42", "--repo", "team/project"]
                folder, run = self.finish(self.start(*args, cwd=self.root, LATEST=json.dumps(delta) if delta else 'unavailable'))
                self.assertEqual(run["freshness"], expected)
                self.assertEqual(len((folder / "calls.jsonl").read_text().splitlines()), 1)
                self.assertTrue(Path(run["result"]).is_file())

    def test_conflicting_input_and_moving_head(self):
        invalid = self.start(URL, "--repo", "other/project")
        out, err = invalid.communicate(timeout=10)
        self.assertEqual(invalid.returncode, 2)
        self.assertIn('conflicts', err)
        self.assertFalse(out)
        self.git("update-ref", "refs/pull/42/head", self.base)
        folder, run = self.finish(self.start("42"), code=1)
        self.assertEqual(run["failed_step"], "freeze")
        self.assertEqual(run["cleanup"], "retained")
        self.assertFalse((folder / "calls.jsonl").exists())

    def test_no_unique_merge_base(self):
        tree = self.git("rev-parse", "HEAD^{tree}")
        first = self.git("commit-tree", tree, "-p", self.head, "-p", self.base, "-m", "first")
        second = self.git("commit-tree", tree, "-p", self.base, "-p", self.head, "-m", "second")
        self.git("update-ref", "refs/pull/42/head", second)
        _, run = self.finish(self.start("42", METADATA=json.dumps(dict(self.metadata, baseRefOid=first, headRefOid=second))), code=1)
        self.assertEqual(run["failed_step"], "freeze")
        self.assertIn("merge-base", run["error"])
        self.assertIsNone(run["ocr_exit"])

    def test_failure_retains_snapshot(self):
        for mode, step in (("dirty", "verify_snapshot"), ("failed", "review"), ("no-result", "review")):
            with self.subTest(mode=mode):
                folder, run = self.finish(self.start('42', MODE=mode), code=1)
                self.assertEqual((run['cleanup'], run['failed_step']), ('retained', step))
                self.assertTrue((folder / 'worktree').is_dir())
                self.assertEqual((folder / 'worktree/keep').is_file(), mode == 'dirty')
                self.assertEqual(run['ocr_exit'], 5 if mode == 'failed' else 0)
                _, cleaned = self.finish(self.start('--cleanup', folder / 'run.json'))
                self.assertEqual(cleaned, dict(run, cleanup='complete'))
                self.assertFalse((folder / 'worktree').exists())

    def test_concurrent_interrupt(self):
        first, second = self.start('42', MODE='wait'), self.start('42', MODE='wait')
        deadline = time.monotonic() + 20
        while time.monotonic() < deadline:
            folders = [call.parent for call in self.root.glob('.cache/open-code-review/pr/*/calls.jsonl')]
            if len(folders) == 2:
                break
            time.sleep(0.05)
        self.assertEqual(len(folders), 2)
        first.send_signal(signal.SIGTERM)
        stopped, run = self.finish(first, code=130)
        self.assertEqual((run['failed_step'], run['cleanup']), ('review', 'retained'))
        remaining, = set(folders) - {stopped}
        child = self.start('--cleanup', remaining / 'run.json')
        _, error = child.communicate(timeout=10)
        self.assertNotEqual(child.returncode, 0)
        self.assertIn('completed run', error)
        self.finish(self.start('--cleanup', stopped / 'run.json'))
        self.assertTrue((remaining / 'worktree/topic').is_file())
        (remaining / 'resume').touch()
        self.finish(second)


class Plugin(InstalledHelper):
    test_nonempty_ocr_home_never_starts_ocr = InstalledHelper.check_nonempty_ocr_home_never_starts_ocr

    def setUp(self):
        marketplace = json.loads((ROOT / '.agents/plugins/marketplace.json').read_text())
        plugin = next(entry for entry in marketplace['plugins'] if entry['name'] == 'open-code-review-codex')
        package = ROOT / plugin['source']['path']
        manifest = json.loads((package / '.codex-plugin/plugin.json').read_text())
        self.script = package / manifest['skills'] / SCRIPT.relative_to('skills')
        super().setUp()

    def test_installed_plugin_helper(self):
        self.assertTrue((self.installed.parent.parent / 'SKILL.md').is_file())
        self.assertEqual(self.installed.read_bytes(), Standalone.script.read_bytes())
        _, run = self.finish(self.start(URL, cwd=self.root))
        self.assertEqual(run['snapshot']['head'], self.head)
        self.assertTrue(Path(run['result']).is_file())


class SnapshotCleanup(unittest.TestCase):
    def test_other_permission_errors_are_preserved(self):
        spec = importlib.util.spec_from_file_location("review_pr", ROOT / SCRIPT)
        helper = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(helper)
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / "writable.txt"
            path.write_bytes(b"keep")
            error = PermissionError("unrelated permission failure")
            with self.assertRaises(PermissionError) as raised:
                helper.retry_readonly_unlink(os.unlink, path, error)
            self.assertIs(raised.exception, error)
            self.assertEqual(path.read_bytes(), b"keep")

    def test_git_objects_are_removed_and_report_is_preserved(self):
        build = ROOT / "dist" / "pr-helper-tests"
        build.mkdir(parents=True, exist_ok=True)
        for script in (ROOT / SCRIPT, ROOT / "plugins/open-code-review" / SCRIPT):
            with self.subTest(script=script), tempfile.TemporaryDirectory(dir=build) as temporary:
                spec = importlib.util.spec_from_file_location("review_pr", script)
                helper = importlib.util.module_from_spec(spec)
                spec.loader.exec_module(helper)
                helper.CACHE = Path(temporary).resolve()
                folder = helper.CACHE / "pr-42-cleanup"
                folder.mkdir()
                store, tree = folder / "objects.git", folder / "worktree"
                env = {key: value for key, value in os.environ.items() if not key.startswith("GIT_")}
                env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1",
                           GIT_AUTHOR_NAME="Test", GIT_AUTHOR_EMAIL="test@example.com",
                           GIT_COMMITTER_NAME="Test", GIT_COMMITTER_EMAIL="test@example.com")

                def git(*args, data=None):
                    return subprocess.check_output(
                        ["git", f"--git-dir={store}", "-c", f"core.hooksPath={os.devnull}", *args],
                        input=data.encode() if data is not None else None,
                        env=env, cwd=folder).decode().strip()

                git("init", "--bare", "--template=")
                blob = git("hash-object", "-w", "--stdin", data="reviewed content\n")
                contents = git("mktree", data=f"100644 blob {blob}\tfile.txt\n")
                head = git("commit-tree", contents, "-m", "snapshot")
                git("update-ref", "refs/heads/main", head)
                git("worktree", "add", "--detach", str(tree), head)
                if os.name == "nt":
                    self.assertTrue(any(path.stat().st_file_attributes & 1
                                        for path in (store / "objects").glob("??/*")))
                manifest, report = folder / "run.json", folder / "review.json"
                summary = {"state": "finished", "worktree": str(tree), "cleanup": "retained"}
                helper.save(manifest, summary)
                report.write_bytes(b'{"comments": []}\n')

                helper.cleanup(manifest, env)

                self.assertFalse(tree.exists())
                self.assertFalse(store.exists())
                self.assertEqual(json.loads(manifest.read_text()), dict(summary, cleanup="complete"))
                self.assertEqual(report.read_bytes(), b'{"comments": []}\n')
                helper.cleanup(manifest, env)


if __name__ == '__main__':
    unittest.main()
