#!/usr/bin/env bash
# Copyright (c) 2026 Lark Technologies Pte. Ltd.
# SPDX-License-Identifier: MIT
set -euo pipefail

# Kept for work map releases that installed bin/memoryctl before the rename.
if [[ "${BASH_SOURCE[0]}" == */bin/memoryctl ]]; then
  installed_source="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
else
  installed_source="$HOME/.lark-cli-memory"
fi
source_dir="${LARK_CLI_MEMORY_DIR:-$installed_source}"
prefix="${LARK_CLI_PREFIX:-}"
if [[ -z "$prefix" ]]; then
  prefix="$(git -C "$source_dir" config --local --get larkMemory.prefix 2>/dev/null)" || prefix="$HOME/.local"
fi
LARK_CLI_WORK_MAP_DIR="$source_dir" LARK_CLI_WORK_MAP_PREFIX="$prefix" \
  LARK_CLI_WORK_MAP_LEGACY_INSTALL=1 bash "$source_dir/scripts/workmapctl.sh" "$@"
