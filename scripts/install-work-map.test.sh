#!/usr/bin/env bash
# Copyright (c) 2026 Lark Technologies Pte. Ltd.
# SPDX-License-Identifier: MIT
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
test_root="$(mktemp -d "${TMPDIR:-/tmp}/work-map-install-test.XXXXXX")"
trap 'rm -rf "$test_root"' EXIT
mkdir -p "$test_root/bin"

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
  source_dir="$test_home/.lark-cli-memory"
  if [[ "$mode" == recorded ]]; then
    source_dir="$test_home/custom-source"
  fi
  prefix="$test_home/.local"
  app_dir="$prefix/libexec/lark-memory-cli"
  mkdir -p "$source_dir/skills/memory-get" "$app_dir" "$prefix/bin"
  mkdir -p "$test_home/.agents/skills/memory-get" "$source_dir/bin"
  source_dir="$(cd "$source_dir" && pwd)"
  printf 'memory-get\n' > "$source_dir/skills/memory-managed-skills.txt"
  printf 'work map\n' > "$source_dir/skills/memory-get/SKILL.md"
  touch "$app_dir/lark-cli" "$prefix/bin/lark-memory-cli" "$source_dir/bin/memoryctl"
  touch "$prefix/bin/lark-cli" "$source_dir/retained-notes"
  if [[ "$mode" == recorded ]]; then
    git config --file "$app_dir/update-source" install.sourceDir "$source_dir"
  fi

  # This is the same stdin entry point used by the one-line uninstall.
  HOME="$test_home" PATH="$test_root/bin:$PATH" \
    LARK_CLI_MEMORY_DIR="" LARK_CLI_PREFIX="" \
    WORK_MAP_TEST_CONTROLLER="$repo_root/scripts/memoryctl.sh" \
    bash -s -- --uninstall < "$repo_root/scripts/install-work-map.sh"
  for path in "$app_dir/lark-cli" "$prefix/bin/lark-memory-cli" "$source_dir/bin/memoryctl" "$test_home/.agents/skills/memory-get"; do
    [[ ! -e "$path" ]] || { printf 'Uninstall left %s\n' "$path" >&2; exit 1; }
  done
  [[ -f "$source_dir/retained-notes" && -f "$prefix/bin/lark-cli" ]] || exit 1
done

if bash "$repo_root/scripts/install-work-map.sh" --unknown >/dev/null 2>&1; then
  printf 'Installer accepted an unknown option\n' >&2
  exit 1
fi
