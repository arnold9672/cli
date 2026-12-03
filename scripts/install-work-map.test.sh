#!/usr/bin/env bash
# Copyright (c) 2026 Lark Technologies Pte. Ltd.
# SPDX-License-Identifier: MIT
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
test_root="$(mktemp -d "${TMPDIR:-/tmp}/work-map-install-test.XXXXXX")"
trap 'rm -rf "$test_root"' EXIT
mkdir -p "$test_root/bin"
test_path="$test_root/bin:/usr/bin:/bin:/usr/sbin:/sbin"

# Download the maintained controller from the fixture instead of the network.
cat > "$test_root/bin/curl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
while [[ $# -gt 0 ]]; do
  case "$1" in
    -o) cp "$WORK_MAP_TEST_CONTROLLER" "$2"; exit 0 ;;
    *) shift ;;
  esac
done
exit 1
EOF
chmod +x "$test_root/bin/curl"

for mode in legacy recorded; do
  test_home="$test_root/$mode"
  source_dir="$test_home/.lark-cli-work-map"
  if [[ "$mode" == recorded ]]; then
    source_dir="$test_home/custom-source"
  fi
  prefix="$test_home/.local"
  app_dir="$prefix/libexec/lark-work-map-cli"
  mkdir -p "$source_dir/skills/work-map" "$app_dir" "$prefix/bin"
  mkdir -p "$test_home/.agents/skills/work-map" "$source_dir/bin"
  source_dir="$(cd "$source_dir" && pwd)"
  printf 'work-map\n' > "$source_dir/skills/work-map-managed-skills.txt"
  printf 'work map\n' > "$source_dir/skills/work-map/SKILL.md"
  touch "$app_dir/lark-cli" "$prefix/bin/lark-work-map-cli" "$source_dir/bin/workmapctl"
  touch "$prefix/bin/lark-cli" "$source_dir/retained-notes"
  if [[ "$mode" == recorded ]]; then
    git config --file "$app_dir/update-source" install.sourceDir "$source_dir"
    git config --file "$app_dir/update-source" install.edition work-map
  fi

  # This is the same stdin entry point used by the one-line uninstall.
  HOME="$test_home" PATH="$test_path" \
    LARK_CLI_WORK_MAP_DIR="" LARK_CLI_WORK_MAP_PREFIX="" \
    WORK_MAP_TEST_CONTROLLER="$repo_root/scripts/workmapctl.sh" \
    bash -s -- --uninstall < "$repo_root/scripts/install-work-map.sh"
  for path in "$app_dir/lark-cli" "$prefix/bin/lark-work-map-cli" "$source_dir/bin/workmapctl" "$test_home/.agents/skills/work-map"; do
    [[ ! -e "$path" ]] || { printf 'Uninstall left %s\n' "$path" >&2; exit 1; }
  done
  [[ -f "$source_dir/retained-notes" && -f "$prefix/bin/lark-cli" ]] || exit 1
done

seed="$test_root/release"
test_home="$test_root/install"
prefix="$test_home/.local"
mkdir -p "$seed/scripts" "$seed/skills/work-map" "$seed/skills/memory-get" "$seed/skills/lark-shared" "$prefix/bin"
cp "$repo_root/scripts/workmapctl.sh" "$repo_root/scripts/work-map-upgrade.sh" "$seed/scripts/"
printf 'work-map\n' > "$seed/skills/work-map-managed-skills.txt"
printf 'work map\n' > "$seed/skills/work-map/SKILL.md"
printf 'memory-get\n' > "$seed/skills/memory-managed-skills.txt"
printf 'legacy work map selector\n' > "$seed/skills/memory-get/SKILL.md"
printf 'shared\n' > "$seed/skills/lark-shared/SKILL.md"
git -C "$seed" init -q -b codex/work-map-only
git -C "$seed" config user.name "Installer test"
git -C "$seed" config user.email "test@example.invalid"
git -C "$seed" add .
git -C "$seed" commit -qm 'work map release'
cat > "$test_root/bin/go" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ "$1" == version ]]; then printf 'go version go1.24.1 darwin/arm64\n'; exit 0; fi
while [[ $# -gt 0 && "$1" != -o ]]; do shift; done
shift
printf '#!/bin/sh\nprintf "work map ready\\n"\n' > "$1"
EOF
chmod +x "$test_root/bin/go"
mkdir -p "$test_home/.agents/skills/memory-get" "$test_home/.lark-cli-memory"
printf 'memory ready\n' > "$prefix/bin/lark-memory-cli"
printf 'memory skill unchanged\n' > "$test_home/.agents/skills/memory-get/SKILL.md"
printf 'source unchanged\n' > "$test_home/.lark-cli-memory/marker"
HOME="$test_home" PATH="$test_path" GO_BIN="$test_root/bin/go" LARK_CLI_WORK_MAP_REPO="$seed" \
  LARK_CLI_WORK_MAP_DIR="" LARK_CLI_WORK_MAP_PREFIX="" \
  LARK_CLI_MEMORY_DIR="$test_home/.lark-cli-memory" \
  bash -s < "$repo_root/scripts/install-work-map.sh" >/dev/null
[[ "$("$prefix/bin/lark-work-map-cli")" == "work map ready" ]]
[[ "$(git config --file "$prefix/libexec/lark-work-map-cli/update-source" --get install.edition)" == work-map ]]
[[ "$(git config --file "$prefix/libexec/lark-work-map-cli/update-source" --get install.branch)" == codex/work-map-only ]]
grep -qxF 'memory ready' "$prefix/bin/lark-memory-cli"
grep -qxF 'memory skill unchanged' "$test_home/.agents/skills/memory-get/SKILL.md"
grep -qxF 'source unchanged' "$test_home/.lark-cli-memory/marker"

# Reinstall into a recorded custom prefix without exporting the prefix again.
test_home="$test_root/custom-prefix"
custom_prefix="$test_home/custom"
HOME="$test_home" PATH="$test_path" GO_BIN="$test_root/bin/go" LARK_CLI_WORK_MAP_REPO="$seed" \
  LARK_CLI_WORK_MAP_DIR="" LARK_CLI_WORK_MAP_PREFIX="$custom_prefix" \
  bash -s < "$repo_root/scripts/install-work-map.sh" >/dev/null
HOME="$test_home" PATH="$test_path" GO_BIN="$test_root/bin/go" LARK_CLI_WORK_MAP_REPO="$seed" \
  LARK_CLI_WORK_MAP_DIR="" LARK_CLI_WORK_MAP_PREFIX="" \
  bash -s < "$repo_root/scripts/install-work-map.sh" >/dev/null
[[ -x "$custom_prefix/bin/lark-work-map-cli" && ! -e "$test_home/.local/libexec/lark-work-map-cli" ]]
[[ "$(git -C "$test_home/.lark-cli-work-map" config --get larkWorkMap.prefix)" == "$custom_prefix" ]]

# A custom source is recovered through the installed command's record.
test_home="$test_root/custom-source-and-prefix"
custom_prefix="$test_home/custom"
custom_source="$test_home/source"
HOME="$test_home" PATH="$test_path" GO_BIN="$test_root/bin/go" LARK_CLI_WORK_MAP_REPO="$seed" \
  LARK_CLI_WORK_MAP_DIR="$custom_source" LARK_CLI_WORK_MAP_PREFIX="$custom_prefix" \
  bash -s < "$repo_root/scripts/install-work-map.sh" >/dev/null
HOME="$test_home" PATH="$custom_prefix/bin:$test_path" GO_BIN="$test_root/bin/go" LARK_CLI_WORK_MAP_REPO="$seed" \
  LARK_CLI_WORK_MAP_DIR="" LARK_CLI_WORK_MAP_PREFIX="" \
  bash -s < "$repo_root/scripts/install-work-map.sh" >/dev/null
[[ ! -e "$test_home/.local/libexec/lark-work-map-cli" && ! -e "$test_home/.lark-cli-work-map" ]]
[[ "$(git config --file "$custom_prefix/libexec/lark-work-map-cli/update-source" --get install.sourceDir)" == "$custom_source" ]]

if bash "$repo_root/scripts/install-work-map.sh" --unknown >/dev/null 2>&1; then
  printf 'Installer accepted an unknown option\n' >&2
  exit 1
fi
