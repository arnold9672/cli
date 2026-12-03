#!/usr/bin/env bash
# Copyright (c) 2026 Lark Technologies Pte. Ltd.
# SPDX-License-Identifier: MIT
set -euo pipefail

action="${1:-install}"
if [[ $# -gt 1 ]]; then
  printf 'Usage: install-work-map.sh [--uninstall]\n' >&2
  exit 1
fi
case "$action" in
  install|--uninstall) ;;
  -h|--help)
    printf 'Usage: install-work-map.sh [--uninstall]\n'
    exit 0
    ;;
  *)
    printf 'Unknown option: %s\n' "$action" >&2
    exit 1
    ;;
esac

repo="${LARK_CLI_WORK_MAP_REPO:-https://github.com/arnold9672/cli.git}"
branch="codex/work-map-only"
[[ "$(git check-ref-format --branch "$branch")" == "$branch" ]] || exit 1
source_dir="${LARK_CLI_WORK_MAP_DIR:-$HOME/.lark-cli-work-map}"
prefix="${LARK_CLI_WORK_MAP_PREFIX:-}"
if [[ -z "$prefix" ]]; then
  prefix="$(git -C "$source_dir" config --local --get larkWorkMap.prefix 2>/dev/null)" || prefix=""
fi
if [[ -z "$prefix" ]]; then
  installed_command="$(command -v lark-work-map-cli 2>/dev/null || true)"
  if [[ "$installed_command" == /* && -f "$installed_command" ]]; then
    candidate_prefix="$(cd "$(dirname "$installed_command")/.." && pwd)"
    candidate_record="$candidate_prefix/libexec/lark-work-map-cli/update-source"
    if [[ -f "$candidate_record" && "$(git config --file "$candidate_record" --get install.edition)" == "work-map" ]]; then
      prefix="$candidate_prefix"
    fi
  fi
fi
prefix="${prefix:-$HOME/.local}"
[[ "$prefix" == /* ]] || { printf 'Work map install prefix must be absolute: %s\n' "$prefix" >&2; exit 1; }
app_dir="$prefix/libexec/lark-work-map-cli"

if [[ -f "$app_dir/update-source" ]]; then
  [[ "$(git config --file "$app_dir/update-source" --get install.edition)" == "work-map" ]] || {
    printf 'Installation record does not belong to the work map CLI.\n' >&2
    exit 1
  }
  if [[ -z "${LARK_CLI_WORK_MAP_DIR:-}" ]]; then
    source_dir="$(git config --file "$app_dir/update-source" --get install.sourceDir)"
  fi
fi
[[ "$source_dir" == /* ]] || { printf 'Work map source directory must be absolute: %s\n' "$source_dir" >&2; exit 1; }

if [[ "$action" == "--uninstall" ]]; then
  if [[ ! -f "$source_dir/skills/work-map/SKILL.md" ]]; then
    printf 'Cannot locate the installed CLI source at %s. Set LARK_CLI_WORK_MAP_DIR for a custom installation.\n' "$source_dir" >&2
    exit 1
  fi
  control="$(mktemp "${TMPDIR:-/tmp}/work-map-uninstall.XXXXXX")"
  trap 'rm -f "$control"' EXIT
  curl -fsSL "https://raw.githubusercontent.com/arnold9672/cli/$branch/scripts/workmapctl.sh" -o "$control"
  LARK_CLI_WORK_MAP_DIR="$source_dir" LARK_CLI_WORK_MAP_PREFIX="$prefix" bash "$control" uninstall
  exit 0
fi

if [[ -d "$source_dir/.git" ]]; then
  if [[ -f "$source_dir/skills/memory-managed-skills.txt" && ! -f "$source_dir/skills/work-map-managed-skills.txt" ]]; then
    printf 'Source directory belongs to the Memory CLI. Choose a separate LARK_CLI_WORK_MAP_DIR.\n' >&2
    exit 1
  fi
  cd "$source_dir"
  origin_url="$(git config --get remote.origin.url)"
  case "${origin_url%.git}" in
    git@code.byted.org:lark_search/larksuite-cli|https://code.byted.org/lark_search/larksuite-cli|ssh://git@code.byted.org/lark_search/larksuite-cli)
      git ls-remote --exit-code --heads "$repo" "refs/heads/$branch" >/dev/null
      git remote set-url origin "$repo" ;;
  esac
  if [[ -n "${LARK_CLI_WORK_MAP_REPO:-}" && "$(git config --get remote.origin.url)" != "$repo" ]]; then
    printf 'Checkout origin differs from the requested repository: %s\n' "$source_dir" >&2
    exit 1
  fi
  git fetch origin "refs/heads/$branch:refs/remotes/origin/$branch"
  if git show-ref --verify --quiet "refs/heads/$branch"; then
    git checkout "$branch"
    git merge --ff-only "refs/remotes/origin/$branch"
  else
    git checkout -b "$branch" "refs/remotes/origin/$branch"
  fi
else
  git clone --branch "$branch" "$repo" "$source_dir"
  cd "$source_dir"
fi

source_dir="$PWD"
managed="$(awk '!/^[[:space:]]*(#|$)/ { print $0 }' skills/work-map-managed-skills.txt)"
[[ "$managed" == "work-map" && -f skills/work-map/SKILL.md ]] || {
  printf 'Source checkout is not a work-map release.\n' >&2
  exit 1
}
go_bin="$(bash scripts/work-map-upgrade.sh --print-go)"
unset GOROOT
export GOTOOLCHAIN=local
mkdir -p "$app_dir" "$source_dir/bin"
tmp_bin="$(mktemp "$app_dir/.lark-cli.XXXXXX")"
record="$(mktemp "$app_dir/.update-source.XXXXXX")"
trap 'rm -f "$tmp_bin" "$record"' EXIT
git config --file "$record" install.sourceDir "$source_dir"
git config --file "$record" install.branch "$branch"
git config --file "$record" install.edition work-map
module=code.byted.org/lark_search/larksuite-cli
version="$(git describe --tags --always --dirty)"
build_date="$(date +%Y-%m-%d)"
"$go_bin" build -trimpath -ldflags "-s -w -X ${module}/internal/build.Version=$version -X ${module}/internal/build.Date=$build_date" -o "$tmp_bin" .
chmod 755 "$tmp_bin"
mv -f "$tmp_bin" "$app_dir/lark-cli"
mv -f "$record" "$app_dir/update-source"
git config --local larkWorkMap.prefix "$prefix"
install -m 755 scripts/workmapctl.sh "$source_dir/bin/workmapctl"
LARK_CLI_WORK_MAP_DIR="$source_dir" LARK_CLI_WORK_MAP_PREFIX="$prefix" "$source_dir/bin/workmapctl" enable
