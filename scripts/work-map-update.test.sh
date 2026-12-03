#!/usr/bin/env bash
# Copyright (c) 2026 Lark Technologies Pte. Ltd.
# SPDX-License-Identifier: MIT
set -euo pipefail

if [[ -z "${WORK_MAP_TEST_CLI_BIN:-}" || -z "${WORK_MAP_TEST_MEMORY_BIN:-}" ]]; then
  printf 'work-map-update.test: set WORK_MAP_TEST_CLI_BIN and WORK_MAP_TEST_MEMORY_BIN for the two-CLI update test\n'
  exit 0
fi
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
test_root="$(mktemp -d "${TMPDIR:-/tmp}/work-map-update-test.XXXXXX")"
trap 'rm -rf "$test_root"' EXIT
test_home="$test_root/home"
prefix="$test_home/.local"
mkdir -p "$test_root/tools" "$prefix/bin"

cat > "$test_root/tools/go" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
case "$1" in
  version) printf 'go version go1.24.1 darwin/arm64\n' ;;
  list) printf 'code.byted.org/lark_search/larksuite-cli\n' ;;
  build)
    while [[ $# -gt 0 && "$1" != "-o" ]]; do shift; done
    shift
    if [[ -f skills/work-map-managed-skills.txt ]]; then label="work map ready"; else label="memory ready"; fi
    printf '#!/bin/sh\nprintf "%s\\n"\n' "$label" > "$1"
    chmod +x "$1"
    ;;
esac
EOF
chmod +x "$test_root/tools/go"

for edition in memory work-map; do
  seed="$test_root/seed-$edition"
  source="$test_home/.lark-cli-$edition"
  branch=jhn_memory
  skill_names=("lark-memory" "memory-get" "memory-list" "memory-graph-range" "memory-graph-one-hop" "memory-graph-search" "memory-writing-style")
  manifest=memory-managed-skills.txt
  control=memoryctl
  command_name=lark-memory-cli
  input_binary="$WORK_MAP_TEST_MEMORY_BIN"
  if [[ "$edition" == work-map ]]; then
    branch=codex/work-map-only
    skill_names=("work-map")
    manifest=work-map-managed-skills.txt
    control=workmapctl
    command_name=lark-work-map-cli
    input_binary="$WORK_MAP_TEST_CLI_BIN"
  fi
  mkdir -p "$seed/scripts" "$seed/skills/lark-shared"
  git -C "$seed" init -q -b "$branch"
  git -C "$seed" config user.name "CLI update test"
  git -C "$seed" config user.email "test@example.invalid"
  for skill in "${skill_names[@]}"; do
    mkdir -p "$seed/skills/$skill" "$test_home/.agents/skills/$skill"
    printf '%s unchanged\n' "$skill" > "$seed/skills/$skill/SKILL.md"
    cp "$seed/skills/$skill/SKILL.md" "$test_home/.agents/skills/$skill/SKILL.md"
  done
  printf '%s\n' "${skill_names[@]}" > "$seed/skills/$manifest"
  printf 'shared\n' > "$seed/skills/lark-shared/SKILL.md"
  printf '#!/bin/sh\nexit 0\n' > "$seed/scripts/$control.sh"
  git -C "$seed" add .
  git -C "$seed" commit -qm 'seed release'
  git clone -q --branch "$branch" "$seed" "$source"
  printf 'next release\n' > "$seed/release-marker"
  git -C "$seed" add release-marker
  git -C "$seed" commit -qm 'next release'
  app="$prefix/libexec/$command_name"
  mkdir -p "$app"
  cp "$input_binary" "$app/lark-cli"
  chmod +x "$app/lark-cli"
  printf '#!/bin/sh\nexec "%s/lark-cli" "$@"\n' "$app" > "$prefix/bin/$command_name"
  chmod +x "$prefix/bin/$command_name"
  if [[ "$edition" == work-map ]]; then
    git config --file "$app/update-source" install.sourceDir "$source"
    git config --file "$app/update-source" install.branch "$branch"
    git config --file "$app/update-source" install.edition work-map
  fi
done

run_cli() {
  env HOME="$test_home" \
    LARK_CLI_MEMORY_DIR="$test_home/.lark-cli-memory" \
    LARK_CLI_WORK_MAP_DIR="$test_home/.lark-cli-work-map" \
    LARKSUITE_CLI_CONFIG_DIR="$test_home/config" \
    LARKSUITE_CLI_REMOTE_META=off \
    LARKSUITE_CLI_NO_UPDATE_NOTIFIER=1 \
    LARKSUITE_CLI_NO_SKILLS_NOTIFIER=1 \
    GO_BIN="$test_root/tools/go" "$@"
}
cp "$prefix/libexec/lark-memory-cli/lark-cli" "$test_root/memory-before"
run_cli "$prefix/bin/lark-work-map-cli" --update --json > "$test_root/map-result.json"
grep -Fq '"branch": "codex/work-map-only"' "$test_root/map-result.json"
cmp "$test_root/memory-before" "$prefix/libexec/lark-memory-cli/lark-cli"
grep -qxF 'memory-get unchanged' "$test_home/.agents/skills/memory-get/SKILL.md"
cp "$prefix/libexec/lark-work-map-cli/lark-cli" "$test_root/map-before"
run_cli "$prefix/bin/lark-memory-cli" --update --json > "$test_root/memory-result.json"
grep -Fq '"branch": "jhn_memory"' "$test_root/memory-result.json"
cmp "$test_root/map-before" "$prefix/libexec/lark-work-map-cli/lark-cli"
grep -qxF 'work-map unchanged' "$test_home/.agents/skills/work-map/SKILL.md"
[[ "$("$prefix/bin/lark-memory-cli")" == "memory ready" ]]
[[ "$("$prefix/bin/lark-work-map-cli")" == "work map ready" ]]
printf 'Two-CLI update isolation passed\n'
