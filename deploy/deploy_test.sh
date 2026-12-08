#!/usr/bin/env bash
# Scenario tests for deploy.sh. A fake docker on PATH logs each call and fails readiness or migrate
# when the API digest carries a marker. No Docker or VPS needed.
set -uo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -f "$work/deploy.sh" "$work/compose.yaml" "$work/last-good.env" "$work/stub.log" "$work/out.log" "$work/bin/docker"; rmdir "$work/bin" "$work" 2>/dev/null' EXIT
mkdir "$work/bin"
cp "$here/deploy.sh" "$work/deploy.sh"
: > "$work/compose.yaml"

cat > "$work/bin/docker" <<'EOF'
#!/usr/bin/env bash
echo "docker $* | API=${KAIZEN_API_IMAGE:-} WEB=${KAIZEN_WEB_IMAGE:-}" >> "$STUB_LOG"
case " $* " in
  *" exec "*) [[ ${KAIZEN_API_IMAGE:-} == *FAILREADY* ]] && exit 1 ;;
  *" run "*) [[ ${KAIZEN_API_IMAGE:-} == *FAILMIGRATE* ]] && exit 1 ;;
esac
exit 0
EOF
chmod +x "$work/bin/docker"

export STUB_LOG="$work/stub.log" PATH="$work/bin:$PATH" DEPLOY_READY_TIMEOUT=2
A=ghcr.io/o/kaizen-gaucho-api@sha256:
B=ghcr.io/o/kaizen-gaucho-web@sha256:
fails=0

check() { # label, expected, actual
  if [[ "$2" == "$3" ]]; then echo "PASS $1"; else echo "FAIL $1 (expected: $2, got: $3)"; fails=$((fails + 1)); fi
}
deploy() { # api digest, web digest
  rm -f "$STUB_LOG"
  bash "$work/deploy.sh" "$1" "$2" > "$work/out.log" 2>&1
  rc=$?
}
state() { sed -n 's/^KAIZEN_API_IMAGE=//p' "$work/last-good.env" 2>/dev/null; }
last_up_api() { grep ' up -d' "$STUB_LOG" | tail -1 | sed 's/.*| API=//;s/ WEB=.*//'; }

# Success: first deploy, then a redeploy that runs migrations before the cut-over.
rm -f "$work/last-good.env"
deploy "${A}n1" "${B}w1"
check "first deploy exit" 0 "$rc"
check "first deploy state" "${A}n1" "$(state)"

deploy "${A}n2" "${B}w2"
check "redeploy exit" 0 "$rc"
check "redeploy state" "${A}n2" "$(state)"
m=$(grep -n 'run --rm migrate' "$STUB_LOG" | head -1 | cut -d: -f1)
u=$(grep -n ' up -d' "$STUB_LOG" | head -1 | cut -d: -f1)
check "migrate runs before up" yes "$([[ -n "$m" && -n "$u" && "$m" -lt "$u" ]] && echo yes || echo no)"

# Readiness failure: rolls back to the last good digests.
deploy "${A}FAILREADY3" "${B}w3"
check "readiness failure exit" 1 "$rc"
check "readiness failure rolls back to n2" "${A}n2" "$(last_up_api)"
check "readiness failure keeps state" "${A}n2" "$(state)"

# Migrate failure: no cut-over, nothing started.
deploy "${A}FAILMIGRATE4" "${B}w4"
check "migrate failure exit" 1 "$rc"
check "migrate failure does not run up" 0 "$(grep -c ' up -d' "$STUB_LOG")"
check "migrate failure keeps state" "${A}n2" "$(state)"

# Rollback also fails: the script says so and still exits 1.
printf 'KAIZEN_API_IMAGE=%s\nKAIZEN_WEB_IMAGE=%s\n' "${A}FAILREADYprev" "${B}w0" > "$work/last-good.env"
deploy "${A}FAILREADY5" "${B}w5"
check "rollback failure exit" 1 "$rc"
check "rollback failure message" 1 "$(grep -c 'rollback failed' "$work/out.log")"

# First deploy fails readiness: nothing to roll back to.
rm -f "$work/last-good.env"
deploy "${A}FAILREADY6" "${B}w6"
check "first deploy readiness failure exit" 1 "$rc"
check "first deploy failure message" 1 "$(grep -c 'no previous deploy' "$work/out.log")"

echo "failures: $fails"
exit "$fails"
