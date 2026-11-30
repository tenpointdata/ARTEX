#!/usr/bin/env bash
# Install the external tools of bbot's modules from a pin file (docker/bbot-tools.lock),
# in place of `bbot --install-all-deps`, which downloads them unverified.
#
#   bbot-tools.sh install <lockfile> <tools-dir> <amd64|arm64>
#       Download every row for this architecture (or "any"), check it against the
#       pinned sha256 (or, for git+ rows, the pinned commit), build where needed, and
#       place it under <tools-dir>. Any mismatch stops with a non-zero exit.
#   bbot-tools.sh check-versions <lockfile> <python> [tool=version ...]
#       Fail when a row's version (or an extra tool=version pair, for a tool the image
#       provides some other way) differs from the default version the matching bbot
#       module asks for (modules.<tool>.version), so a bbot upgrade cannot silently
#       leave the image with tools the new modules do not expect.
#   bbot-tools.sh smoke <lockfile> <tools-dir> <amd64|arm64>
#       Run every installed executable once with --help: exit 126/127 (not executable,
#       wrong architecture, missing shared library) fails.
#   bbot-tools.sh mark-core-deps <python> <bbot-cache-dir>
#       Check bbot's core dependencies (binaries it would apt-install) are present and
#       record that in bbot's cache, so bbot does not run its core installer, which also
#       pulls an Ansible Galaxy collection from the network.
#
# The lock format is documented at the top of the lock file. Generic on purpose: the
# rows decide what is fetched; only the source builds below are tool-specific.
set -euo pipefail

die() { echo "bbot-tools: $*" >&2; exit 1; }

# rows <lockfile>: the non-comment, non-blank lines.
rows() { grep -Ev '^[[:space:]]*(#|$)' "$1"; }

# Source builds, run inside the verified checkout. bbot's own recipes, unchanged.
build_massdns() { make; }
build_masscan() { make -j"$(nproc)"; }
build_medusa() {
  autoreconf -f -i
  ./configure --prefix="$PWD/build"
  make
  make install
}

place() { # place <src> <dest-under-tools>
  local src="$1" dest="$TOOLS/$2"
  mkdir -p "$(dirname "$dest")"
  rm -rf "$dest"
  if [ -d "$src" ]; then
    cp -a "$src" "$dest"
  else
    case "$dest" in
      *.py) install -m 0644 "$src" "$dest" ;;
      *) install -m 0755 "$src" "$dest" ;;
    esac
  fi
}

fetch() { # fetch <url> <sha256> <out>
  curl -fsSL --retry 3 --connect-timeout 30 -o "$3" "$1"
  local got
  got="$(sha256sum "$3" | cut -d' ' -f1)"
  [ "$got" = "$2" ] || die "checksum mismatch for $1: want $2 got $got"
}

install_row() { # install_row <version> <digest> <url> <member> <dest>
  local version="$1" digest="$2" url="$3" member="$4" dest="$5" work
  work="$(mktemp -d)"
  case "$url" in
    git+*)
      local repo="${url#git+}" builder="build_$dest"
      declare -F "$builder" >/dev/null || die "no source build defined for $dest"
      git -C "$work" init -q src
      git -C "$work/src" fetch -q --depth 1 "$repo" "$digest"
      git -C "$work/src" checkout -q FETCH_HEAD
      [ "$(git -C "$work/src" rev-parse HEAD)" = "$digest" ] \
        || die "$repo: checkout is not at the pinned commit $digest"
      (cd "$work/src" && "$builder")
      place "$work/src/$member" "$dest"
      ;;
    *)
      local file="$work/download"
      fetch "$url" "$digest" "$file"
      case "$url" in
        *.tar.gz | *.tgz)
          mkdir "$work/x"
          if [ "$member" = "." ]; then
            tar -xzf "$file" -C "$work/x" --no-same-owner
          else
            tar -xzf "$file" -C "$work/x" --no-same-owner "$member"
          fi
          place "$work/x/$member" "$dest"
          ;;
        *.zip)
          mkdir "$work/x"
          if [ "$member" = "." ]; then
            unzip -q "$file" -d "$work/x"
          else
            unzip -q "$file" "$member" -d "$work/x"
          fi
          place "$work/x/$member" "$dest"
          ;;
        *)
          [ "$member" = "-" ] || die "$url is not an archive; member must be '-'"
          place "$file" "$dest"
          ;;
      esac
      ;;
  esac
  rm -rf "$work"
  echo "bbot-tools: $dest $version"
}

cmd_install() {
  local lock="$1" arch="$3" n=0
  TOOLS="$2"
  mkdir -p "$TOOLS"
  while read -r tool version row_arch digest url member dest extra; do
    [ -n "$dest" ] && [ -z "${extra:-}" ] || die "malformed row for $tool $version"
    [[ "$digest" =~ ^[0-9a-f]{40}([0-9a-f]{24})?$ ]] || die "$dest: digest is not a sha256 or commit"
    case "$row_arch" in "$arch" | any) ;; amd64 | arm64) continue ;; *) die "bad arch $row_arch" ;; esac
    install_row "$version" "$digest" "$url" "$member" "$dest"
    n=$((n + 1))
  done < <(rows "$lock")
  [ "$n" -gt 0 ] || die "no rows for $arch in $lock"
}

cmd_check_versions() {
  local lock="$1" python="$2" pair
  shift 2
  {
    rows "$lock" | awk '$1 != "-" { print $1, $2 }' | sort -u
    for pair in "$@"; do echo "${pair%%=*} ${pair#*=}"; done
  } | "$python" -c '
import sys
from bbot.scanner import Preset
preloaded = Preset().module_loader.preloaded()
bad = 0
for line in sys.stdin:
    tool, pinned = line.split()
    want = preloaded[tool]["config"].get("version")
    if str(want).lstrip("v") != pinned.lstrip("v"):
        print(f"bbot-tools: {tool}: pinned {pinned}, bbot module asks for {want}", file=sys.stderr)
        bad = 1
sys.exit(bad)
'
}

cmd_smoke() {
  local lock="$1" tools="$2" arch="$3" bin rc
  while read -r _ _ row_arch _ _ _ dest _; do
    case "$row_arch" in "$arch" | any) ;; *) continue ;; esac
    bin="$tools/$dest"
    [ -f "$bin" ] && [ -x "$bin" ] || continue
    rc=0
    "$bin" --help >/dev/null 2>&1 </dev/null || rc=$?
    [ "$rc" -lt 126 ] || die "$bin does not execute (exit $rc)"
    echo "bbot-tools: $dest runs"
  done < <(rows "$lock")
}

cmd_mark_core_deps() {
  "$1" - "$2" <<'PY'
import shutil, sys
from pathlib import Path
import mmh3, orjson
from bbot.core.helpers.depsinstaller.installer import DepsInstaller

deps = DepsInstaller.CORE_DEPS
missing = []
for command in deps:
    if command == "openssl_dev_headers":
        ok = Path("/usr/include/openssl/ssl.h").exists()
    else:
        ok = shutil.which(command) is not None
    if not ok:
        missing.append(command)
if missing:
    sys.exit(f"bbot-tools: bbot core dependencies missing: {', '.join(missing)}")
# Same key bbot's install_core_deps() checks before doing anything.
key = str(mmh3.hash(orjson.dumps(deps, option=orjson.OPT_SORT_KEYS)))
cache = Path(sys.argv[1])
cache.mkdir(parents=True, exist_ok=True)
(cache / key).touch()
print(f"bbot-tools: core deps present, marked {cache / key}")
PY
}

case "${1:-}" in
  install) [ $# -eq 4 ] || die "usage: $0 install <lockfile> <tools-dir> <arch>"; cmd_install "$2" "$3" "$4" ;;
  check-versions) [ $# -ge 3 ] || die "usage: $0 check-versions <lockfile> <python> [tool=version ...]"; shift; cmd_check_versions "$@" ;;
  smoke) [ $# -eq 4 ] || die "usage: $0 smoke <lockfile> <tools-dir> <arch>"; cmd_smoke "$2" "$3" "$4" ;;
  mark-core-deps) [ $# -eq 3 ] || die "usage: $0 mark-core-deps <python> <bbot-cache-dir>"; cmd_mark_core_deps "$2" "$3" ;;
  *) die "usage: $0 install|check-versions|smoke|mark-core-deps ..." ;;
esac
