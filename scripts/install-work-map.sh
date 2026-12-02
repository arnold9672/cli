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

repo="${LARK_CLI_MEMORY_REPO:-https://github.com/arnold9672/cli.git}"
branch="${LARK_CLI_MEMORY_BRANCH:-codex/work-map-only}"
[[ "$(git check-ref-format --branch "$branch")" == "$branch" ]] || exit 1
source_dir="${LARK_CLI_MEMORY_DIR:-$HOME/.lark-cli-memory}"
prefix="${LARK_CLI_PREFIX:-$HOME/.local}"
app_dir="$prefix/libexec/lark-memory-cli"

if [[ "$action" == "--uninstall" ]]; then
  if [[ -z "${LARK_CLI_MEMORY_DIR:-}" && -f "$app_dir/update-source" ]]; then
    source_dir="$(git config --file "$app_dir/update-source" --get install.sourceDir)"
  fi
  if [[ -z "${LARK_CLI_PREFIX:-}" ]]; then
    prefix="$(git -C "$source_dir" config --local --get larkMemory.prefix 2>/dev/null)" || prefix="$HOME/.local"
  fi
  if [[ ! -f "$source_dir/skills/memory-managed-skills.txt" ]]; then
    printf 'Cannot locate the installed CLI source at %s. Set LARK_CLI_MEMORY_DIR for a custom installation.\n' "$source_dir" >&2
    exit 1
  fi
  control="$(mktemp "${TMPDIR:-/tmp}/work-map-uninstall.XXXXXX")"
  trap 'rm -f "$control"' EXIT
  curl -fsSL "https://raw.githubusercontent.com/arnold9672/cli/$branch/scripts/memoryctl.sh" -o "$control"
  LARK_CLI_MEMORY_DIR="$source_dir" LARK_CLI_PREFIX="$prefix" bash "$control" uninstall
  exit 0
fi

if [[ -d "$source_dir/.git" ]]; then
  cd "$source_dir"
  origin_url="$(git config --get remote.origin.url)"
  case "${origin_url%.git}" in
    git@code.byted.org:lark_search/larksuite-cli|https://code.byted.org/lark_search/larksuite-cli|ssh://git@code.byted.org/lark_search/larksuite-cli)
      git ls-remote --exit-code --heads "$repo" "refs/heads/$branch" >/dev/null
      git remote set-url origin "$repo" ;;
  esac
  if [[ -n "${LARK_CLI_MEMORY_REPO:-}" && "$(git config --get remote.origin.url)" != "$repo" ]]; then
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
go_bin="$(bash scripts/memory-upgrade.sh --print-go)"
unset GOROOT
export GOTOOLCHAIN=local
mkdir -p "$app_dir" "$source_dir/bin"
tmp_bin="$(mktemp "$app_dir/.lark-cli.XXXXXX")"
record="$(mktemp "$app_dir/.update-source.XXXXXX")"
trap 'rm -f "$tmp_bin" "$record"' EXIT
git config --file "$record" install.sourceDir "$source_dir"
git config --file "$record" install.branch "$branch"
module=code.byted.org/lark_search/larksuite-cli
version="$(git describe --tags --always --dirty)"
build_date="$(date +%Y-%m-%d)"
"$go_bin" build -trimpath -ldflags "-s -w -X ${module}/internal/build.Version=$version -X ${module}/internal/build.Date=$build_date" -o "$tmp_bin" .
chmod 755 "$tmp_bin"
mv -f "$tmp_bin" "$app_dir/lark-cli"
mv -f "$record" "$app_dir/update-source"
git config --local larkMemory.prefix "$prefix"
install -m 755 scripts/memoryctl.sh "$source_dir/bin/memoryctl"
LARK_CLI_MEMORY_DIR="$source_dir" LARK_CLI_PREFIX="$prefix" "$source_dir/bin/memoryctl" enable
