#!/usr/bin/env bash
# Copyright (c) 2026 Lark Technologies Pte. Ltd.
# SPDX-License-Identifier: MIT
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
test_root="$(mktemp -d "${TMPDIR:-/tmp}/workmapctl-test.XXXXXX")"
trap 'rm -rf "$test_root"' EXIT
source_dir="$test_root/source"
prefix="$test_root/prefix"
test_home="$test_root/home"
app_dir="$prefix/libexec/lark-work-map-cli"
mkdir -p "$source_dir/skills/work-map" "$source_dir/skills/lark-shared" "$source_dir/bin" "$app_dir" "$prefix/bin" "$test_home/.lark-cli"
source_dir="$(cd "$source_dir" && pwd)"
printf 'work-map\n' > "$source_dir/skills/work-map-managed-skills.txt"
printf 'map v1\n' > "$source_dir/skills/work-map/SKILL.md"
printf 'shared\n' > "$source_dir/skills/lark-shared/SKILL.md"
printf '#!/usr/bin/env bash\nprintf "work map"\n' > "$app_dir/lark-cli"
chmod +x "$app_dir/lark-cli"
printf 'memory executable\n' > "$prefix/bin/lark-memory-cli"
printf 'lark executable\n' > "$prefix/bin/lark-cli"
printf 'shared auth config\n' > "$test_home/.lark-cli/config.json"
protected_skills=("lark-memory" "memory-get" "memory-list" "memory-graph-range" "memory-graph-one-hop" "memory-graph-search" "memory-writing-style")
for root in .agents .codex; do
  for skill in "${protected_skills[@]}"; do
    mkdir -p "$test_home/$root/skills/$skill"
    printf '%s\n' "$skill unchanged" > "$test_home/$root/skills/$skill/SKILL.md"
  done
done

fail() { printf 'workmapctl.test: %s\n' "$*" >&2; exit 1; }
run_control() {
  HOME="$test_home" LARK_CLI_WORK_MAP_DIR="$source_dir" LARK_CLI_WORK_MAP_PREFIX="$prefix" \
    bash "$repo_root/scripts/workmapctl.sh" "$@"
}
assert_memory_intact() {
  grep -qxF 'memory executable' "$prefix/bin/lark-memory-cli" || fail 'Memory executable changed'
  grep -qxF 'lark executable' "$prefix/bin/lark-cli" || fail 'lark-cli executable changed'
  grep -qxF 'shared auth config' "$test_home/.lark-cli/config.json" || fail 'auth config changed'
  for root in .agents .codex; do
    for skill in "${protected_skills[@]}"; do
      grep -qxF "$skill unchanged" "$test_home/$root/skills/$skill/SKILL.md" || fail "$skill changed"
    done
  done
}

run_control enable >/dev/null
test -x "$prefix/bin/lark-work-map-cli" || fail 'work map wrapper missing'
test -f "$test_home/.agents/skills/work-map/SKILL.md" || fail 'work map skill missing'
assert_memory_intact

# A restored legacy controller operates only on a verified old work map install.
legacy_home="$test_root/legacy-home"
legacy_source="$legacy_home/.lark-cli-memory"
legacy_prefix="$legacy_home/.local"
legacy_app="$legacy_prefix/libexec/lark-memory-cli"
mkdir -p "$legacy_source/scripts" "$legacy_source/bin" "$legacy_source/skills/memory-get" "$legacy_app" "$legacy_prefix/bin"
cp "$repo_root/scripts/workmapctl.sh" "$repo_root/scripts/memoryctl.sh" "$legacy_source/scripts/"
cp "$repo_root/scripts/memoryctl.sh" "$legacy_source/bin/memoryctl"
printf 'memory-get\n' > "$legacy_source/skills/memory-managed-skills.txt"
printf 'legacy map selector\n' > "$legacy_source/skills/memory-get/SKILL.md"
printf '#!/bin/sh\nexit 0\n' > "$legacy_app/lark-cli"
chmod +x "$legacy_app/lark-cli"
printf 'current map command unchanged\n' > "$legacy_prefix/bin/lark-work-map-cli"
git config --file "$legacy_app/update-source" install.sourceDir "$legacy_source"
git config --file "$legacy_app/update-source" install.branch codex/work-map-only
run_legacy_control() {
  HOME="$legacy_home" LARK_CLI_MEMORY_DIR="$legacy_source" LARK_CLI_PREFIX="$legacy_prefix" \
    bash "$legacy_source/bin/memoryctl" "$@"
}
run_legacy_control enable >/dev/null
git config --file "$legacy_app/update-source" install.edition memory
if run_legacy_control disable >/dev/null 2>&1; then fail 'legacy shim accepted generic Memory ownership'; fi
test -f "$legacy_prefix/bin/lark-memory-cli" || fail 'wrong-owner action changed the wrapper'
git config --file "$legacy_app/update-source" --unset install.edition
run_legacy_control disable >/dev/null
run_legacy_control refresh >/dev/null
test ! -e "$legacy_prefix/bin/lark-memory-cli" || fail 'legacy refresh enabled the wrapper'
test -f "$legacy_home/.agents/skills/.disabled/memory-get/SKILL.md" || fail 'legacy disabled selector missing'
run_legacy_control uninstall >/dev/null
test ! -e "$legacy_app/lark-cli" || fail 'legacy uninstall left its binary'
grep -qxF 'current map command unchanged' "$legacy_prefix/bin/lark-work-map-cli" || fail 'legacy controller changed current work map'

mkdir -p "$test_home/.codex/skills/work-map"
printf 'work map duplicate\n' > "$test_home/.codex/skills/work-map/SKILL.md"
run_control refresh >/dev/null
test ! -e "$test_home/.codex/skills/work-map" || fail 'work map duplicate remains'
test -f "$test_home/.codex/skills/.disabled/lark-work-map-cli-duplicates/work-map/SKILL.md" || fail 'duplicate was not archived'
assert_memory_intact

printf 'map v2\n' > "$source_dir/skills/work-map/SKILL.md"
run_control disable >/dev/null
run_control refresh >/dev/null
test ! -e "$prefix/bin/lark-work-map-cli" || fail 'disabled wrapper was enabled'
grep -qxF 'map v2' "$test_home/.agents/skills/.disabled/work-map/SKILL.md" || fail 'disabled skill was not refreshed'
run_control enable >/dev/null
assert_memory_intact

mkdir -p "$source_dir/skills/memory-get"
printf 'other\n' > "$source_dir/skills/memory-get/SKILL.md"
printf 'work-map\nmemory-get\n' > "$source_dir/skills/work-map-managed-skills.txt"
if run_control refresh >/dev/null 2>&1; then fail 'accepted a Memory skill as managed'; fi
printf 'work-map\n' > "$source_dir/skills/work-map-managed-skills.txt"
assert_memory_intact

git config --file "$app_dir/update-source" install.sourceDir "$source_dir"
git config --file "$app_dir/update-source" install.edition memory
if run_control uninstall >/dev/null 2>&1; then fail 'accepted a Memory installation record'; fi
test -f "$app_dir/lark-cli" || fail 'wrong-owner uninstall changed the binary'
git config --file "$app_dir/update-source" install.edition work-map
touch "$source_dir/retained-notes"
run_control disable >/dev/null
run_control uninstall >/dev/null
for path in "$prefix/bin/lark-work-map-cli" "$prefix/bin/.disabled/lark-work-map-cli" "$app_dir/lark-cli" "$app_dir/update-source" "$test_home/.agents/skills/.disabled/work-map"; do
  test ! -e "$path" || fail "uninstall left $path"
done
test -f "$source_dir/retained-notes" || fail 'source notes were removed'
assert_memory_intact
