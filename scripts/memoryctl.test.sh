#!/usr/bin/env bash
# Copyright (c) 2026 Lark Technologies Pte. Ltd.
# SPDX-License-Identifier: MIT
set -euo pipefail

fail() {
  echo "memoryctl.test: $*" >&2
  exit 1
}

assert_contains() {
  local haystack="$1"
  local needle="$2"
  case "$haystack" in
    *"$needle"*) ;;
    *) fail "expected output to contain $needle, got: $haystack" ;;
  esac
}

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/memoryctl-test.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT

source_dir="$tmp/source"
prefix="$tmp/prefix"
home="$tmp/home"
app_dir="$prefix/libexec/lark-memory-cli"

managed_skills=("memory-get")
retired_skills=("lark-memory" "graph-search" "memory-list" "memory-graph-query" "memory-graph-range" "memory-graph-one-hop" "memory-graph-search" "memory-writing-style")
mkdir -p "$source_dir/skills/lark-shared" "$app_dir" "$home"
for skill in "${managed_skills[@]}"; do
  mkdir -p "$source_dir/skills/$skill"
  printf '%s\n' "$skill skill v1" > "$source_dir/skills/$skill/SKILL.md"
done
printf '%s\n' '#!/usr/bin/env bash' 'echo "fake lark-memory-cli"' > "$app_dir/lark-cli"
chmod +x "$app_dir/lark-cli"
printf '%s\n' 'shared skill v1' > "$source_dir/skills/lark-shared/SKILL.md"
printf '%s\n' "${managed_skills[@]}" > "$source_dir/skills/memory-managed-skills.txt"

run_memoryctl() {
  HOME="$home" \
  LARK_CLI_MEMORY_DIR="$source_dir" \
  LARK_CLI_PREFIX="$prefix" \
  PATH="$prefix/bin:$PATH" \
  bash "$repo_root/scripts/memoryctl.sh" "$@"
}

status="$(run_memoryctl status --json)"
assert_contains "$status" '"status": "disabled"'

status="$(run_memoryctl enable --json)"
assert_contains "$status" '"status": "enabled"'
test -x "$prefix/bin/lark-memory-cli" || fail "active wrapper was not created"
if grep -Fq 'open.feishu-pre.cn' "$prefix/bin/lark-memory-cli"; then
  fail "wrapper should not force pre OpenAPI domain"
fi
test -f "$home/.agents/skills/memory-get/SKILL.md" || fail "work map skill was not enabled"
test -f "$home/.agents/skills/lark-shared/SKILL.md" || fail "shared skill was not installed"
test ! -e "$home/.codex/skills/memory-get" || fail "work map skill was installed twice"

for skill in "${retired_skills[@]}"; do
  mkdir -p "$home/.agents/skills/$skill"
  printf '%s\n' "$skill retired copy" > "$home/.agents/skills/$skill/SKILL.md"
done
for skill in "${managed_skills[@]}" "${retired_skills[@]}"; do
  mkdir -p "$home/.codex/skills/$skill"
  printf '%s\n' "$skill legacy duplicate" > "$home/.codex/skills/$skill/SKILL.md"
done
status="$(run_memoryctl status --json)"
assert_contains "$status" '"status": "partial"'
assert_contains "$status" '"duplicate_codex_skill_count": 9'
assert_contains "$status" '"active_retired_agent_skill_count": 8'
status="$(run_memoryctl refresh --json)"
assert_contains "$status" '"status": "enabled"'
assert_contains "$status" '"duplicate_codex_skill_count": 0'
assert_contains "$status" '"archived_duplicate_codex_skill_count": 9'
assert_contains "$status" '"active_retired_agent_skill_count": 0'
assert_contains "$status" '"archived_retired_agent_skill_count": 8'
for skill in "${retired_skills[@]}"; do
  test ! -e "$home/.agents/skills/$skill" || fail "refresh left retired skill active: $skill"
  test -f "$home/.agents/skills/.disabled/lark-memory-cli-retired/$skill/SKILL.md" || fail "refresh did not archive retired skill: $skill"
done
for skill in "${managed_skills[@]}" "${retired_skills[@]}"; do
  test ! -e "$home/.codex/skills/$skill" || fail "refresh left duplicate Codex skill active: $skill"
  test -f "$home/.codex/skills/.disabled/lark-memory-cli-duplicates/$skill/SKILL.md" || fail "refresh did not archive Codex duplicate: $skill"
done

mv "$home/.agents/skills/memory-get" "$tmp/missing-active-skill"
status="$(run_memoryctl refresh --json)"
assert_contains "$status" '"status": "enabled"'
test -f "$home/.agents/skills/memory-get/SKILL.md" || fail "refresh did not restore the missing active skill"

printf '%s\n' 'work map skill v2' > "$source_dir/skills/memory-get/SKILL.md"
status="$(run_memoryctl enable --json)"
assert_contains "$status" '"status": "enabled"'
grep -Fq 'work map skill v2' "$home/.agents/skills/memory-get/SKILL.md" || fail "enable did not refresh the work map skill"

mkdir -p "$source_dir/skills/future-memory-skill"
printf '%s\n' 'future memory skill v1' > "$source_dir/skills/future-memory-skill/SKILL.md"
printf '%s\n' "${managed_skills[@]}" 'future-memory-skill' > "$source_dir/skills/memory-managed-skills.txt"
status="$(run_memoryctl refresh --json)"
assert_contains "$status" '"status": "enabled"'
test -f "$home/.agents/skills/future-memory-skill/SKILL.md" || fail "refresh did not discover future agents skill from manifest"
test ! -e "$home/.codex/skills/future-memory-skill" || fail "refresh duplicated future skill into codex root"

status="$(run_memoryctl disable --json)"
assert_contains "$status" '"status": "disabled"'
test ! -e "$prefix/bin/lark-memory-cli" || fail "active wrapper still exists after disable"
test -x "$prefix/bin/.disabled/lark-memory-cli" || fail "disabled wrapper was not retained"
test ! -e "$home/.agents/skills/memory-get" || fail "work map skill still active after disable"
test -f "$home/.agents/skills/.disabled/memory-get/SKILL.md" || fail "work map skill was not disabled"

mv "$home/.agents/skills/.disabled/future-memory-skill" "$tmp/missing-disabled-skill"
status="$(run_memoryctl refresh --json)"
assert_contains "$status" '"status": "disabled"'
test -f "$home/.agents/skills/.disabled/future-memory-skill/SKILL.md" || fail "refresh did not restore a disabled managed skill"
test ! -e "$home/.agents/skills/future-memory-skill" || fail "refresh re-enabled a disabled managed skill"

status="$(run_memoryctl enable --json)"
assert_contains "$status" '"status": "enabled"'

status="$(run_memoryctl disable --skills-only --json)"
assert_contains "$status" '"status": "skills_disabled"'
test -x "$prefix/bin/lark-memory-cli" || fail "wrapper should stay active with --skills-only"
test ! -e "$home/.agents/skills/memory-get" || fail "work map skill still active after --skills-only"
test -f "$home/.agents/skills/.disabled/memory-get/SKILL.md" || fail "work map skill was not disabled by --skills-only"

legacy_home="$tmp/legacy-home"
mkdir -p "$legacy_home/.codex/skills/.disabled/lark-memory"
printf '%s\n' 'legacy disabled memory' > "$legacy_home/.codex/skills/.disabled/lark-memory/SKILL.md"
legacy_status="$(
  HOME="$legacy_home" \
  LARK_CLI_MEMORY_DIR="$source_dir" \
  LARK_CLI_PREFIX="$tmp/legacy-prefix" \
  PATH="$tmp/legacy-prefix/bin:$PATH" \
  bash "$repo_root/scripts/memoryctl.sh" refresh --json
)"
assert_contains "$legacy_status" '"status": "disabled"'
test -f "$legacy_home/.agents/skills/.disabled/memory-get/SKILL.md" || fail "legacy codex disabled state did not carry to canonical agents root"
test ! -e "$legacy_home/.agents/skills/memory-get" || fail "legacy codex disabled state was re-enabled"

# A disabled installation is fully removable without touching shared skills,
# other CLI binaries, source changes, or migration archives.
mkdir -p "$source_dir/bin"
cp "$repo_root/scripts/memoryctl.sh" "$source_dir/bin/memoryctl"
touch "$source_dir/local-notes" "$prefix/bin/lark-cli"
run_memoryctl disable >/dev/null
status="$(run_memoryctl uninstall --json)"
assert_contains "$status" '"status":"uninstalled"'
for path in "$prefix/bin/lark-memory-cli" "$prefix/bin/.disabled/lark-memory-cli" "$app_dir/lark-cli" "$home/.agents/skills/.disabled/memory-get" "$source_dir/bin/memoryctl"; do
  test ! -e "$path" || fail "uninstall left $path"
done
for path in "$prefix/bin/lark-cli" "$home/.agents/skills/lark-shared/SKILL.md" "$source_dir/local-notes" "$home/.agents/skills/.disabled/lark-memory-cli-retired/memory-list/SKILL.md"; do
  test -f "$path" || fail "uninstall removed $path"
done
