#!/usr/bin/env bash
# Copyright (c) 2026 Lark Technologies Pte. Ltd.
# SPDX-License-Identifier: MIT
set -euo pipefail

# Older bootstrap URLs continue to target the work map at its original path.
source_dir="${LARK_CLI_MEMORY_DIR:-$HOME/.lark-cli-memory}"
prefix="${LARK_CLI_PREFIX:-}"
if [[ -z "$prefix" ]]; then
  prefix="$(git -C "$source_dir" config --local --get larkMemory.prefix 2>/dev/null)" || prefix="$HOME/.local"
fi
LARK_CLI_WORK_MAP_DIR="$source_dir" LARK_CLI_WORK_MAP_PREFIX="$prefix" \
  LARK_CLI_WORK_MAP_UPDATE_BIN="${LARK_CLI_MEMORY_UPDATE_BIN:-$prefix/bin/lark-memory-cli}" \
  LARK_CLI_WORK_MAP_CONTROL_BIN="$source_dir/bin/memoryctl" \
  LARK_CLI_WORK_MAP_GO_CANDIDATES_ONLY="${LARK_CLI_MEMORY_GO_CANDIDATES_ONLY:-0}" \
  bash "$source_dir/scripts/work-map-upgrade.sh" "$@"
