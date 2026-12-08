#!/usr/bin/env bash
# test-release-core-assets.sh -- runs release-core-assets.sh against a stub core
# release, with stub gh and go commands. The release lists a binary the script
# does not download (capsulectl-presentation, as capsule-cli v0.1.6 does): the
# script must still pass, and must still refuse a changed core binary.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
sha256() { if command -v sha256sum > /dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }

v=v9.9.9
mkdir -p "$work/release" "$work/bin"
for target in linux-amd64 linux-arm64 darwin-arm64; do
  # shellcheck disable=SC2016 # the stub's own $1, written literally
  printf '#!/bin/sh\n[ "$1" = --version ] && echo "capsulectl %s (commit abc123)"\nexit 0\n' "$v" > "$work/release/capsulectl-$v-$target"
  echo presentation > "$work/release/capsulectl-presentation-$v-$target"
done
echo '{}' > "$work/release/capsulectl-$v.sigstore.json"
(cd "$work/release" && sha256 capsulectl-* > SHA256SUMS)

cat > "$work/bin/go" <<STUB
#!/bin/sh
case "\$*" in
  "list -m"*) echo $v ;;
  "mod download"*) echo '{"Origin":{"Hash":"abc123"}}' ;;
  "env GOHOSTOS") echo linux ;;
  "env GOHOSTARCH") echo amd64 ;;
esac
STUB
cat > "$work/bin/gh" <<STUB
#!/usr/bin/env bash
case "\$1 \$2" in
  "release view") echo false ;;
  "attestation verify") exit 0 ;;
  "release download")
    dir= patterns=()
    while [ \$# -gt 0 ]; do
      case "\$1" in --dir) dir=\$2; shift ;; --pattern) patterns+=("\$2"); shift ;; esac
      shift
    done
    for p in "\${patterns[@]}"; do cp "$work/release/"\$p "\$dir/"; done ;;
esac
STUB
chmod +x "$work/bin/go" "$work/bin/gh"

fails=0
check() {  # check NAME WANT-EXIT WANT-OUTPUT-SUBSTRING
  local name=$1 want=$2 text=$3 got=0
  mkdir -p "$work/dist-$name"
  : > "$work/dist-$name/SHA256SUMS"
  PATH="$work/bin:$PATH" "$here/release-core-assets.sh" v0.0.0-test "$work/dist-$name" > "$work/$name.log" 2>&1 || got=$?
  if [ "$got" != "$want" ] || ! grep -q -- "$text" "$work/$name.log"; then
    echo "FAIL $name: exit $got (want $want), output:"; sed 's/^/  /' "$work/$name.log"
    fails=$((fails + 1))
  else
    echo "ok   $name"
  fi
}
check unlisted-extra-binary 0 "added capsulectl $v"
cp "$work/release/SHA256SUMS" "$work/sums"
# One line twice and another missing: the count alone would still be right.
{ grep -v "capsulectl-$v-linux-amd64\$" "$work/sums"; grep "capsulectl-$v-darwin-arm64\$" "$work/sums" | grep -v presentation; } > "$work/release/SHA256SUMS"
check duplicate-line-refused 1 'does not list each binary'
cp "$work/sums" "$work/release/SHA256SUMS"
echo changed >> "$work/release/capsulectl-$v-linux-arm64"
check changed-core-refused  1 'do not match its SHA256SUMS'
[ "$fails" = 0 ]
