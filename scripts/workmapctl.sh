#!/usr/bin/env bash
# Copyright (c) 2026 Lark Technologies Pte. Ltd.
# SPDX-License-Identifier: MIT
set -euo pipefail

if [[ "${BASH_SOURCE[0]}" == */bin/workmapctl ]]; then
  installed_source="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
else
  installed_source="$HOME/.lark-cli-work-map"
fi
SOURCE_DIR="${LARK_CLI_WORK_MAP_DIR:-$installed_source}"
PREFIX="${LARK_CLI_WORK_MAP_PREFIX:-}"
if [[ -z "$PREFIX" ]]; then
  PREFIX="$(git -C "$SOURCE_DIR" config --local --get larkWorkMap.prefix 2>/dev/null)" || PREFIX="$HOME/.local"
fi
APP_DIR="$PREFIX/libexec/lark-work-map-cli"
APP_BIN="$APP_DIR/lark-cli"
WRAPPER="$PREFIX/bin/lark-work-map-cli"
DISABLED_BIN_DIR="$PREFIX/bin/.disabled"
DISABLED_WRAPPER="$DISABLED_BIN_DIR/lark-work-map-cli"
MANAGED_SKILLS_FILE="$SOURCE_DIR/skills/work-map-managed-skills.txt"
MANAGED_SKILLS=()
PRIMARY_SKILL="work-map"
LEGACY_PRIMARY_SKILL="work-map"
CONTROL_NAME="workmapctl"
COMMAND_NAME="lark-work-map-cli"
if [[ "${LARK_CLI_WORK_MAP_LEGACY_INSTALL:-0}" == "1" ]]; then
  record="$PREFIX/libexec/lark-memory-cli/update-source"
  if [[ -f "$record" ]]; then
    recorded_branch="$(git config --file "$record" --get install.branch)"
    recorded_edition="$(git config --file "$record" --get install.edition || true)"
    [[ "$recorded_branch" == "codex/work-map-only" && ( -z "$recorded_edition" || "$recorded_edition" == "work-map" ) ]] || {
      printf 'memoryctl: installation does not belong to the legacy work map CLI\n' >&2
      exit 1
    }
  else
    [[ "$(git -C "$SOURCE_DIR" symbolic-ref --short HEAD)" == "codex/work-map-only" ]] || {
      printf 'memoryctl: cannot identify a legacy work map installation\n' >&2
      exit 1
    }
  fi
  APP_DIR="$PREFIX/libexec/lark-memory-cli"
  APP_BIN="$APP_DIR/lark-cli"
  WRAPPER="$PREFIX/bin/lark-memory-cli"
  DISABLED_WRAPPER="$DISABLED_BIN_DIR/lark-memory-cli"
  MANAGED_SKILLS_FILE="$SOURCE_DIR/skills/memory-managed-skills.txt"
  PRIMARY_SKILL="memory-get"
  LEGACY_PRIMARY_SKILL="memory-get"
  CONTROL_NAME="memoryctl"
  COMMAND_NAME="lark-memory-cli"
fi
SHARED_SKILL="lark-shared"
SKILL_LABELS=("agents")
SKILL_ROOTS=("$HOME/.agents/skills")
SKILL_STATES=()
CODEX_SKILL_ROOT="$HOME/.codex/skills"
CODEX_DUPLICATE_ARCHIVE_ROOT="$CODEX_SKILL_ROOT/.disabled/lark-work-map-cli-duplicates"
CODEX_DUPLICATES=()
ARCHIVED_CODEX_DUPLICATES=()
AGENT_RETIRED_ARCHIVE_ROOT="$HOME/.agents/skills/.disabled/lark-work-map-cli-retired"
ACTIVE_RETIRED_AGENT_SKILLS=()
ARCHIVED_RETIRED_AGENT_SKILLS=()

usage() {
  cat <<'EOF'
Usage:
  workmapctl status [--json]
  workmapctl enable [--json]
  workmapctl refresh [--json]
  workmapctl disable [--json] [--skills-only]
  workmapctl uninstall [--json]

Environment:
  LARK_CLI_WORK_MAP_DIR    source checkout, default: $HOME/.lark-cli-work-map
  LARK_CLI_WORK_MAP_PREFIX        install prefix, default: $HOME/.local
EOF
}

fail() {
  printf 'workmapctl: %s\n' "$*" >&2
  exit 1
}

load_managed_skills() {
  [[ -f "$MANAGED_SKILLS_FILE" ]] || fail "managed skills manifest not found: $MANAGED_SKILLS_FILE"
  local raw skill
  while IFS= read -r raw || [[ -n "$raw" ]]; do
    skill="${raw%%#*}"
    skill="${skill#"${skill%%[![:space:]]*}"}"
    skill="${skill%"${skill##*[![:space:]]}"}"
    [[ -z "$skill" ]] && continue
    [[ "$skill" =~ ^[a-z0-9][a-z0-9-]*$ ]] || fail "invalid managed skill name: $skill"
    local existing
    for existing in "${MANAGED_SKILLS[@]:-}"; do
      [[ "$existing" != "$skill" ]] || fail "duplicate managed skill name: $skill"
    done
    [[ -d "$SOURCE_DIR/skills/$skill" ]] || fail "managed skill source not found: $SOURCE_DIR/skills/$skill"
    MANAGED_SKILLS+=("$skill")
  done < "$MANAGED_SKILLS_FILE"
  [[ ${#MANAGED_SKILLS[@]} -gt 0 ]] || fail "managed skills manifest is empty: $MANAGED_SKILLS_FILE"
  local found_primary=false
  local existing
  for existing in "${MANAGED_SKILLS[@]}"; do
    [[ "$existing" != "$PRIMARY_SKILL" ]] || found_primary=true
  done
  [[ "$found_primary" == true ]] || fail "managed skills manifest must include $PRIMARY_SKILL"
  [[ ${#MANAGED_SKILLS[@]} -eq 1 ]] || fail "work map installation must manage only the $PRIMARY_SKILL skill"
}

load_managed_skills

json_escape() {
  local s="${1:-}"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  s="${s//$'\n'/\\n}"
  s="${s//$'\r'/\\r}"
  s="${s//$'\t'/\\t}"
  printf '%s' "$s"
}

path_state() {
  local active="$1"
  local disabled="$2"
  if [[ -e "$active" && -e "$disabled" ]]; then
    printf 'conflict'
  elif [[ -e "$active" ]]; then
    printf 'active'
  elif [[ -e "$disabled" ]]; then
    printf 'disabled'
  else
    printf 'missing'
  fi
}

copy_dir_atomic() {
  local src="$1"
  local dst="$2"
  [[ -d "$src" ]] || fail "skill source not found: $src"
  mkdir -p "$(dirname "$dst")"
  local tmp
  tmp="$(dirname "$dst")/.$(basename "$dst").tmp.$$"
  rm -rf "$tmp"
  mkdir -p "$tmp"
  cp -R "$src"/. "$tmp"/
  rm -rf "$dst"
  mv "$tmp" "$dst"
}

write_wrapper() {
  local target="$1"
  [[ -x "$APP_BIN" ]] || fail "memory binary not found or not executable: $APP_BIN"
  mkdir -p "$(dirname "$target")"
  {
    printf '%s\n' '#!/usr/bin/env bash'
    printf '%s\n' 'export LARKSUITE_CLI_REMOTE_META="${LARKSUITE_CLI_REMOTE_META:-off}"'
    printf 'exec "%s" "$@"\n' "$APP_BIN"
  } > "$target"
  chmod +x "$target"
}

enable_wrapper() {
  local state
  state="$(path_state "$WRAPPER" "$DISABLED_WRAPPER")"
  case "$state" in
    active)
      write_wrapper "$WRAPPER"
      ;;
    disabled)
      mkdir -p "$(dirname "$WRAPPER")"
      mv "$DISABLED_WRAPPER" "$WRAPPER"
      write_wrapper "$WRAPPER"
      ;;
    missing)
      write_wrapper "$WRAPPER"
      ;;
    conflict)
      fail "wrapper exists in both active and disabled locations: $WRAPPER and $DISABLED_WRAPPER"
      ;;
  esac
}

disable_wrapper() {
  local state
  state="$(path_state "$WRAPPER" "$DISABLED_WRAPPER")"
  case "$state" in
    active)
      mkdir -p "$DISABLED_BIN_DIR"
      mv "$WRAPPER" "$DISABLED_WRAPPER"
      ;;
    disabled|missing)
      ;;
    conflict)
      fail "wrapper exists in both active and disabled locations: $WRAPPER and $DISABLED_WRAPPER"
      ;;
  esac
}

refresh_wrapper() {
  local state
  state="$(path_state "$WRAPPER" "$DISABLED_WRAPPER")"
  case "$state" in
    active)
      write_wrapper "$WRAPPER"
      ;;
    disabled)
      write_wrapper "$DISABLED_WRAPPER"
      ;;
    missing)
      ;;
    conflict)
      fail "wrapper exists in both active and disabled locations: $WRAPPER and $DISABLED_WRAPPER"
      ;;
  esac
}

ensure_shared_skill() {
  local root="$1"
  local active="$root/$SHARED_SKILL"
  local src="$SOURCE_DIR/skills/$SHARED_SKILL"
  if [[ ! -e "$active" && -d "$src" ]]; then
    copy_dir_atomic "$src" "$active"
  fi
}

enable_named_skill_root() {
  local root="$1"
  local skill="$2"
  local active="$root/$skill"
  local disabled="$root/.disabled/$skill"
  local src="$SOURCE_DIR/skills/$skill"
  local state
  state="$(path_state "$active" "$disabled")"
  case "$state" in
    active)
      copy_dir_atomic "$src" "$active"
      ;;
    disabled)
      mkdir -p "$root"
      mv "$disabled" "$active"
      copy_dir_atomic "$src" "$active"
      ;;
    missing)
      copy_dir_atomic "$src" "$active"
      ;;
    conflict)
      fail "skill exists in both active and disabled locations: $active and $disabled"
      ;;
  esac
}

enable_skill_root() {
  local root="$1"
  local skill
  for skill in "${MANAGED_SKILLS[@]}"; do
    enable_named_skill_root "$root" "$skill"
  done
  ensure_shared_skill "$root"
}

disable_named_skill_root() {
  local root="$1"
  local skill="$2"
  local active="$root/$skill"
  local disabled="$root/.disabled/$skill"
  local state
  state="$(path_state "$active" "$disabled")"
  case "$state" in
    active)
      mkdir -p "$(dirname "$disabled")"
      mv "$active" "$disabled"
      ;;
    disabled|missing)
      ;;
    conflict)
      fail "skill exists in both active and disabled locations: $active and $disabled"
      ;;
  esac
}

disable_skill_root() {
  local root="$1"
  local skill
  for skill in "${MANAGED_SKILLS[@]}"; do
    disable_named_skill_root "$root" "$skill"
  done
}

refresh_named_skill_root() {
  local root="$1"
  local skill="$2"
  local primary_state="$3"
  local active="$root/$skill"
  local disabled="$root/.disabled/$skill"
  local src="$SOURCE_DIR/skills/$skill"
  local state target
  state="$(path_state "$active" "$disabled")"
  case "$state" in
    active)
      target="$active"
      ;;
    disabled)
      target="$disabled"
      ;;
    missing)
      if [[ "$primary_state" == "disabled" ]]; then
        target="$disabled"
      else
        target="$active"
      fi
      ;;
    conflict)
      fail "skill exists in both active and disabled locations: $active and $disabled"
      ;;
  esac
  copy_dir_atomic "$src" "$target"
}

refresh_skill_root() {
  local root="$1"
  local primary_state
  primary_state="$(path_state "$root/$PRIMARY_SKILL" "$root/.disabled/$PRIMARY_SKILL")"
  [[ "$primary_state" != "conflict" ]] || fail "$PRIMARY_SKILL exists in both active and disabled locations under $root"
  if [[ "$primary_state" == "missing" ]]; then
    primary_state="$(path_state "$root/$LEGACY_PRIMARY_SKILL" "$root/.disabled/$LEGACY_PRIMARY_SKILL")"
    if [[ "$primary_state" == "missing" && -e "$CODEX_SKILL_ROOT/.disabled/$LEGACY_PRIMARY_SKILL" ]]; then
      primary_state="disabled"
    fi
  fi
  local skill
  for skill in "${MANAGED_SKILLS[@]}"; do
    refresh_named_skill_root "$root" "$skill" "$primary_state"
  done
  ensure_shared_skill "$root"
}

next_skill_archive_path() {
  local archive_root="$1"
  local skill="$2"
  local suffix=0
  local candidate
  while ((suffix < 1000)); do
    candidate="$archive_root/$skill"
    ((suffix == 0)) || candidate="$candidate.$suffix"
    if [[ ! -e "$candidate" ]]; then
      printf '%s\n' "$candidate"
      return 0
    fi
    suffix=$((suffix + 1))
  done
  fail "no available skill archive path for $skill under $archive_root"
}

next_duplicate_archive_path() {
  next_skill_archive_path "$CODEX_DUPLICATE_ARCHIVE_ROOT" "$1"
}

archive_codex_duplicate() {
  local skill="$1"
  local active="$CODEX_SKILL_ROOT/$skill"
  [[ -e "$active" ]] || return 0
  local target
  target="$(next_duplicate_archive_path "$skill")"
  mkdir -p "$(dirname "$target")"
  mv "$active" "$target"
  ARCHIVED_CODEX_DUPLICATES+=("$target")
}

archive_codex_duplicates() {
  ARCHIVED_CODEX_DUPLICATES=()
  local skill
  for skill in "${MANAGED_SKILLS[@]}"; do
    archive_codex_duplicate "$skill"
  done
}

collect_codex_duplicates() {
  CODEX_DUPLICATES=()
  local skill
  for skill in "${MANAGED_SKILLS[@]}"; do
    [[ ! -e "$CODEX_SKILL_ROOT/$skill" ]] || CODEX_DUPLICATES+=("$CODEX_SKILL_ROOT/$skill")
  done
}

archive_retired_agent_skills() {
  ARCHIVED_RETIRED_AGENT_SKILLS=()
}

collect_retired_agent_skills() {
  ACTIVE_RETIRED_AGENT_SKILLS=()
}

source_branch() {
  if [[ -d "$SOURCE_DIR/.git" ]]; then
    git -C "$SOURCE_DIR" rev-parse --abbrev-ref HEAD 2>/dev/null || true
  fi
}

source_commit() {
  if [[ -d "$SOURCE_DIR/.git" ]]; then
    git -C "$SOURCE_DIR" rev-parse --short HEAD 2>/dev/null || true
  fi
}

command_path() {
  command -v "$COMMAND_NAME" 2>/dev/null || true
}

overall_status() {
  local wrapper_state="$1"
  local app_exists="$2"
  shift 2
  local active_count=0
  local conflict_count=0
  local expected_count
  expected_count=$((${#SKILL_ROOTS[@]} * ${#MANAGED_SKILLS[@]}))
  local state
  for state in "$@"; do
    [[ "$state" == "active" ]] && active_count=$((active_count + 1))
    [[ "$state" == "conflict" ]] && conflict_count=$((conflict_count + 1))
  done

  if [[ "$wrapper_state" == "conflict" || "$conflict_count" -gt 0 || ${#CODEX_DUPLICATES[@]} -gt 0 || ${#ACTIVE_RETIRED_AGENT_SKILLS[@]} -gt 0 ]]; then
    printf 'partial'
  elif [[ "$wrapper_state" == "active" && "$app_exists" == "true" && "$active_count" -eq "$expected_count" ]]; then
    printf 'enabled'
  elif [[ "$wrapper_state" == "active" && "$active_count" -eq 0 ]]; then
    printf 'skills_disabled'
  elif [[ "$wrapper_state" != "active" && "$active_count" -eq 0 ]]; then
    printf 'disabled'
  else
    printf 'partial'
  fi
}

collect_skill_states() {
  local i skill
  SKILL_STATES=()
  for ((i = 0; i < ${#SKILL_ROOTS[@]}; i++)); do
    local root="${SKILL_ROOTS[$i]}"
    for skill in "${MANAGED_SKILLS[@]}"; do
      SKILL_STATES+=("$(path_state "$root/$skill" "$root/.disabled/$skill")")
    done
  done
}

print_status_text() {
  local wrapper_state app_exists cmd_path in_path branch commit status
  wrapper_state="$(path_state "$WRAPPER" "$DISABLED_WRAPPER")"
  app_exists=false
  [[ -x "$APP_BIN" ]] && app_exists=true
  cmd_path="$(command_path)"
  in_path=false
  [[ "$cmd_path" == "$WRAPPER" ]] && in_path=true
  branch="$(source_branch)"
  commit="$(source_commit)"
  collect_skill_states
  collect_codex_duplicates
  collect_retired_agent_skills
  status="$(overall_status "$wrapper_state" "$app_exists" "${SKILL_STATES[@]}")"

  printf 'work-map status: %s\n\n' "$status"
  printf 'binary:\n'
  printf '  app:     %s  %s\n' "$APP_BIN" "$([[ "$app_exists" == true ]] && printf ok || printf missing)"
  printf '  wrapper: %s  %s\n' "$WRAPPER" "$wrapper_state"
  printf '  path:    %s' "$in_path"
  [[ -n "$cmd_path" ]] && printf ' (%s)' "$cmd_path"
  printf '\n\n'
  printf 'skills:\n'
  local i skill state_index=0
  for ((i = 0; i < ${#SKILL_ROOTS[@]}; i++)); do
    for skill in "${MANAGED_SKILLS[@]}"; do
      printf '  %-6s %s/%s  %s\n' "${SKILL_LABELS[$i]}:" "${SKILL_ROOTS[$i]}" "$skill" "${SKILL_STATES[$state_index]}"
      state_index=$((state_index + 1))
    done
  done
  if [[ ${#CODEX_DUPLICATES[@]} -gt 0 ]]; then
    printf '\nduplicate Codex skills:\n'
    printf '  %s\n' "${CODEX_DUPLICATES[@]}"
    printf '  run workmapctl refresh to archive these duplicate selector entries\n'
  fi
  if [[ ${#ARCHIVED_CODEX_DUPLICATES[@]} -gt 0 ]]; then
    printf '\narchived duplicate Codex skills:\n'
    printf '  %s\n' "${ARCHIVED_CODEX_DUPLICATES[@]}"
  fi
  if [[ ${#ACTIVE_RETIRED_AGENT_SKILLS[@]} -gt 0 ]]; then
    printf '\nretired Agent selectors still active:\n'
    printf '  %s\n' "${ACTIVE_RETIRED_AGENT_SKILLS[@]}"
    printf '  run workmapctl refresh to archive these retired selector entries\n'
  fi
  if [[ ${#ARCHIVED_RETIRED_AGENT_SKILLS[@]} -gt 0 ]]; then
    printf '\narchived retired Agent selectors:\n'
    printf '  %s\n' "${ARCHIVED_RETIRED_AGENT_SKILLS[@]}"
  fi
  printf '\n'
  printf 'source:\n'
  printf '  dir:    %s\n' "$SOURCE_DIR"
  printf '  branch: %s\n' "${branch:-unknown}"
  printf '  commit: %s\n' "${commit:-unknown}"
  printf '\n'
  printf 'next:\n'
  printf '  restart Codex/Agent sessions for skill discovery changes to take effect\n'
}

print_status_json() {
  local wrapper_state app_exists cmd_path in_path branch commit status
  wrapper_state="$(path_state "$WRAPPER" "$DISABLED_WRAPPER")"
  app_exists=false
  [[ -x "$APP_BIN" ]] && app_exists=true
  cmd_path="$(command_path)"
  in_path=false
  [[ "$cmd_path" == "$WRAPPER" ]] && in_path=true
  branch="$(source_branch)"
  commit="$(source_commit)"
  collect_skill_states
  collect_codex_duplicates
  collect_retired_agent_skills
  status="$(overall_status "$wrapper_state" "$app_exists" "${SKILL_STATES[@]}")"

  printf '{\n'
  printf '  "ok": true,\n'
  printf '  "status": "%s",\n' "$(json_escape "$status")"
  printf '  "binary": {\n'
  printf '    "app": "%s",\n' "$(json_escape "$APP_BIN")"
  printf '    "app_exists": %s,\n' "$app_exists"
  printf '    "wrapper": "%s",\n' "$(json_escape "$WRAPPER")"
  printf '    "disabled_wrapper": "%s",\n' "$(json_escape "$DISABLED_WRAPPER")"
  printf '    "wrapper_state": "%s",\n' "$(json_escape "$wrapper_state")"
  printf '    "path": "%s",\n' "$(json_escape "$cmd_path")"
  printf '    "in_path": %s\n' "$in_path"
  printf '  },\n'
  printf '  "duplicate_codex_skill_count": %d,\n' "${#CODEX_DUPLICATES[@]}"
  printf '  "archived_duplicate_codex_skill_count": %d,\n' "${#ARCHIVED_CODEX_DUPLICATES[@]}"
  printf '  "duplicate_archive_root": "%s",\n' "$(json_escape "$CODEX_DUPLICATE_ARCHIVE_ROOT")"
  printf '  "active_retired_agent_skill_count": %d,\n' "${#ACTIVE_RETIRED_AGENT_SKILLS[@]}"
  printf '  "archived_retired_agent_skill_count": %d,\n' "${#ARCHIVED_RETIRED_AGENT_SKILLS[@]}"
  printf '  "retired_agent_skill_archive_root": "%s",\n' "$(json_escape "$AGENT_RETIRED_ARCHIVE_ROOT")"
  printf '  "skills": {\n'
  local i j skill state_index=0
  for ((i = 0; i < ${#SKILL_ROOTS[@]}; i++)); do
    local comma=','
    [[ "$i" -eq $((${#SKILL_ROOTS[@]} - 1)) ]] && comma=''
    printf '    "%s": {\n' "$(json_escape "${SKILL_LABELS[$i]}")"
    for ((j = 0; j < ${#MANAGED_SKILLS[@]}; j++)); do
      skill="${MANAGED_SKILLS[$j]}"
      local skill_comma=','
      [[ "$j" -eq $((${#MANAGED_SKILLS[@]} - 1)) ]] && skill_comma=''
      printf '      "%s": {"path": "%s", "disabled_path": "%s", "state": "%s"}%s\n' \
        "$(json_escape "$skill")" \
        "$(json_escape "${SKILL_ROOTS[$i]}/$skill")" \
        "$(json_escape "${SKILL_ROOTS[$i]}/.disabled/$skill")" \
        "$(json_escape "${SKILL_STATES[$state_index]}")" \
        "$skill_comma"
      state_index=$((state_index + 1))
    done
    printf '    }%s\n' "$comma"
  done
  printf '  },\n'
  printf '  "source": {\n'
  printf '    "dir": "%s",\n' "$(json_escape "$SOURCE_DIR")"
  printf '    "branch": "%s",\n' "$(json_escape "$branch")"
  printf '    "commit": "%s"\n' "$(json_escape "$commit")"
  printf '  },\n'
  printf '  "restart_required": true\n'
  printf '}\n'
}

print_status() {
  if [[ "${JSON_OUTPUT:-false}" == true ]]; then
    print_status_json
  else
    print_status_text
  fi
}

cmd="${1:-status}"
[[ $# -gt 0 ]] && shift || true
JSON_OUTPUT=false
SKILLS_ONLY=false

while [[ $# -gt 0 ]]; do
  case "$1" in
    --json)
      JSON_OUTPUT=true
      ;;
    --skills-only)
      SKILLS_ONLY=true
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      fail "unknown argument: $1"
      ;;
  esac
  shift
done

case "$cmd" in
  status)
    print_status
    ;;
  enable)
    archive_retired_agent_skills
    archive_codex_duplicates
    enable_wrapper
    for root in "${SKILL_ROOTS[@]}"; do
      enable_skill_root "$root"
    done
    print_status
    ;;
  refresh)
    refresh_wrapper
    for root in "${SKILL_ROOTS[@]}"; do
      refresh_skill_root "$root"
    done
    archive_retired_agent_skills
    archive_codex_duplicates
    print_status
    ;;
  disable)
    archive_retired_agent_skills
    archive_codex_duplicates
    for root in "${SKILL_ROOTS[@]}"; do
      disable_skill_root "$root"
    done
    if [[ "$SKILLS_ONLY" != true ]]; then
      disable_wrapper
    fi
    print_status
    ;;
  uninstall)
    [[ "$SKILLS_ONLY" == false ]] || fail "--skills-only is supported by disable"
    # Only remove this installation's runtime. Leave source, credentials,
    # shared skills and archives from older installations available.
    if [[ -f "$APP_DIR/update-source" ]]; then
      if [[ "${LARK_CLI_WORK_MAP_LEGACY_INSTALL:-0}" != "1" ]]; then
        [[ "$(git config --file "$APP_DIR/update-source" --get install.edition)" == "work-map" ]] || fail "installation record belongs to a different CLI"
      fi
      owner="$(git config --file "$APP_DIR/update-source" --get install.sourceDir)"
      [[ "$(cd "$owner" && pwd -P)" == "$(cd "$SOURCE_DIR" && pwd -P)" ]] || fail "this binary belongs to a different checkout: $owner"
    fi
    rm -f -- "$WRAPPER" "$DISABLED_WRAPPER" "$APP_BIN" "$APP_DIR/update-source"
    for root in "${SKILL_ROOTS[@]}"; do
      for skill in "${MANAGED_SKILLS[@]}"; do
        rm -rf -- "$root/$skill" "$root/.disabled/$skill"
      done
    done
    rmdir "$APP_DIR" 2>/dev/null || true
    rm -f -- "$SOURCE_DIR/bin/$CONTROL_NAME"
    if [[ "$JSON_OUTPUT" == true ]]; then
      printf '%s\n' '{"ok":true,"status":"uninstalled"}'
    else
      printf 'Work map CLI uninstalled. Source checkout retained at %s\n' "$SOURCE_DIR"
    fi
    ;;
  -h|--help|help)
    usage
    ;;
  *)
    fail "unknown command: $cmd"
    ;;
esac
