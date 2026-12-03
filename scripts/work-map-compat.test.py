#!/usr/bin/env python3
# Copyright (c) 2026 Lark Technologies Pte. Ltd.
# SPDX-License-Identifier: MIT
"""Exercise installed release binaries against the next release's actual assets."""

import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile


REPO = Path(__file__).resolve().parent.parent
BIN_VARS = ("WORK_MAP_TEST_CLI_BIN", "WORK_MAP_TEST_LEGACY_BIN",
            "WORK_MAP_TEST_PREVIOUS_BIN", "WORK_MAP_TEST_MEMORY_BIN")
MAP_BRANCH = "codex/work-map-only"
MEMORY_SKILLS = ("lark-memory", "memory-get", "memory-list", "memory-writing-style",
                 "memory-graph-range", "memory-graph-one-hop", "memory-graph-search")
MAP_ASSETS = ("scripts/workmapctl.sh", "scripts/work-map-upgrade.sh", "scripts/memoryctl.sh",
              "scripts/memory-upgrade.sh", "skills/work-map-managed-skills.txt",
              "skills/memory-managed-skills.txt", "skills/work-map/SKILL.md",
              "skills/memory-get/SKILL.md", "skills/lark-shared/SKILL.md")


def run(args, **kwargs):
    result = subprocess.run(args, capture_output=True, text=True, timeout=120, **kwargs)
    if result.returncode:
        raise AssertionError(f"{args}: exit {result.returncode}\n{result.stdout}\n{result.stderr}")
    return result.stdout


def git(directory, *args):
    return run(["git", "-C", str(directory), *args]).strip()


def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)


def scenario(root, name, input_binary, replacement, legacy=False, memory=False, disabled=False):
    home = root / name
    home.mkdir()
    seed = home / "release"
    seed.mkdir()
    branch = "jhn_memory" if memory else MAP_BRANCH
    git(seed, "init", "-q", "-b", branch)
    git(seed, "config", "user.name", "Update compatibility test")
    git(seed, "config", "user.email", "test@example.invalid")
    write(seed / "marker", "installed release\n")
    git(seed, "add", ".")
    git(seed, "commit", "-qm", "installed release")
    source = home / (".lark-cli-memory" if legacy or memory else ".lark-cli-work-map")
    run(["git", "clone", "-q", str(seed), str(source)])
    if memory:
        write(seed / "skills/memory-managed-skills.txt", "\n".join(MEMORY_SKILLS) + "\n")
        for skill in MEMORY_SKILLS:
            write(seed / "skills" / skill / "SKILL.md", skill + " unchanged\n")
        write(seed / "scripts/memoryctl.sh", "#!/bin/sh\nexit 0\n")
    else:
        for path in MAP_ASSETS:
            target = seed / path
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(REPO / path, target)
    write(seed / "skills/lark-shared/SKILL.md", "shared\n")
    write(seed / "marker", "next release\n")
    git(seed, "add", ".")
    git(seed, "commit", "-qm", "next release")
    command = "lark-memory-cli" if legacy or memory else "lark-work-map-cli"
    app = home / ".local/libexec" / command
    app.mkdir(parents=True)
    shutil.copy2(input_binary, app / "lark-cli")
    wrapper = home / ".local/bin" / command
    write(wrapper, f'#!/bin/sh\nexec "{app}/lark-cli" "$@"\n')
    wrapper.chmod(0o755)
    selector = "memory-get" if legacy else "work-map"
    skill_root = home / ".agents/skills"
    target = skill_root / (".disabled" if disabled else "") / selector / "SKILL.md"
    write(target, "installed selector\n")
    if not memory:
        git(app, "config", "--file", "update-source", "install.sourceDir", str(source))
        git(app, "config", "--file", "update-source", "install.branch", branch)
        if not legacy:
            git(app, "config", "--file", "update-source", "install.edition", "work-map")
    protected = ("work-map",) if memory else MEMORY_SKILLS if not legacy else ()
    for skill in protected:
        write(skill_root / skill / "SKILL.md", skill + " unchanged\n")
    env = os.environ.copy()
    env.update(HOME=str(home), LARK_CLI_MEMORY_DIR=str(source), LARK_CLI_WORK_MAP_DIR=str(source),
               LARKSUITE_CLI_CONFIG_DIR=str(home / "config"), LARKSUITE_CLI_REMOTE_META="off",
               LARKSUITE_CLI_NO_UPDATE_NOTIFIER="1", LARKSUITE_CLI_NO_SKILLS_NOTIFIER="1",
               GO_BIN=str(root / "go"), WORK_MAP_COMPAT_REPLACEMENT=str(replacement))
    for attempt in range(2):
        data = json.loads(run([str(wrapper), "--update", "--json"], env=env))
        assert data["ok"] is True and data["branch"] == branch, data
        assert data["install_method"] == ("memory_source" if memory or legacy and attempt == 0 else "work_map_source"), data
        assert target.exists(), f"selector state changed: {name}"
        if disabled:
            assert not (skill_root / selector).exists(), f"selector enabled: {name}"
        for skill in protected:
            assert (skill_root / skill / "SKILL.md").read_text() == skill + " unchanged\n", skill
        if memory:
            for skill in MEMORY_SKILLS:
                assert (skill_root / skill / "SKILL.md").read_text() == skill + " unchanged\n", skill
        if legacy:
            assert not (skill_root / "work-map").exists(), "installed a selector for an absent command"
    checked = json.loads(run([str(wrapper), "--update", "--check", "--json"], env=env))
    assert checked["ok"] and checked["branch"] == branch, checked
    if legacy:
        assert git(app, "config", "--file", "update-source", "--get", "install.edition") == "work-map"
        # The old control command still works after both generations updated it.
        run(["bash", str(source / "bin/memoryctl"), "status", "--json"], env=env)
    print(f"{name}: two updates, branch, controller, and selector checks passed", flush=True)


def main():
    if not all(os.environ.get(name) for name in BIN_VARS):
        print("work-map-compat.test: set " + ", ".join(BIN_VARS) + " for release compatibility tests")
        return
    fixed, yesterday, previous, memory = (Path(os.environ[name]).resolve() for name in BIN_VARS)
    with tempfile.TemporaryDirectory(prefix="work-map-compat-") as directory:
        root = Path(directory)
        write(root / "go", '''#!/usr/bin/env bash
set -euo pipefail
case "$1" in
  version) printf 'go version go1.24.1 audit/arch\\n' ;;
  list) printf 'code.byted.org/lark_search/larksuite-cli\\n' ;;
  build)
    while [[ $# -gt 0 && "$1" != -o ]]; do shift; done
    shift
    cp "$WORK_MAP_COMPAT_REPLACEMENT" "$1"
    chmod +x "$1"
    ;;
esac
''')
        (root / "go").chmod(0o755)
        scenario(root, "yesterday-work-map", yesterday, fixed, legacy=True)
        scenario(root, "yesterday-disabled-skill", yesterday, fixed, legacy=True, disabled=True)
        scenario(root, "previous-3b65ab01", previous, fixed)
        scenario(root, "current-release", fixed, fixed)
        scenario(root, "normal-memory", memory, memory, memory=True)
        older_memory = os.environ.get("WORK_MAP_TEST_OLDER_MEMORY_BIN")
        if older_memory:
            scenario(root, "older-memory-before-work-map", Path(older_memory).resolve(), memory, memory=True)


if __name__ == "__main__":
    main()
