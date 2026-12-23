#!/usr/bin/env sh
# Install Folio on Linux/macOS (from prebuilt release binary or source) and configure Bash/Zsh cd-on-exit integration.
set -eu

SKIP_RC=0
RC_FILE=""
INSTALL_DIR="${FOLIO_BIN_DIR:-$HOME/.local/bin}"

while [ $# -gt 0 ]; do
  case "$1" in
    --skip-rc)
      SKIP_RC=1
      shift
      ;;
    --rc)
      if [ $# -lt 2 ]; then
        echo "install-sh.sh: --rc requires a file path" >&2
        exit 1
      fi
      RC_FILE="$2"
      shift 2
      ;;
    -h|--help)
      echo "Usage: sh ./scripts/install-sh.sh [--skip-rc] [--rc <file>]"
      exit 0
      ;;
    *)
      echo "install-sh.sh: unknown option: $1" >&2
      exit 1
      ;;
  esac
done

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
REPO_ROOT="$(dirname -- "$SCRIPT_DIR")"
BIN_PATH="$INSTALL_DIR/folio"

mkdir -p "$INSTALL_DIR"
if [ -f "$SCRIPT_DIR/folio" ]; then
  echo "[1/3] Installing prebuilt Folio binary..."
  cp "$SCRIPT_DIR/folio" "$BIN_PATH"
elif [ -f "$REPO_ROOT/cmd/folio/main.go" ]; then
  if ! command -v go >/dev/null 2>&1; then
    echo "install-sh.sh: go toolchain not found in PATH" >&2
    exit 1
  fi
  echo "[1/3] Building Folio from source..."
  (
    cd "$REPO_ROOT"
    go build -ldflags="-s -w" -o "$BIN_PATH" ./cmd/folio
  )
else
  echo "install-sh.sh: neither prebuilt folio binary nor source tree found" >&2
  exit 1
fi
chmod +x "$BIN_PATH"
echo "      Installed: $BIN_PATH"

echo "[2/3] Checking PATH..."
case ":$PATH:" in
  *":$INSTALL_DIR:"*)
    echo "      $INSTALL_DIR is already in PATH."
    ;;
  *)
    echo "      Add this to your shell profile if needed:"
    echo "        export PATH=\"$INSTALL_DIR:\$PATH\""
    ;;
esac

if [ "$SKIP_RC" -eq 0 ]; then
  echo "[3/3] Shell cd-on-exit integration..."
  if [ -z "$RC_FILE" ]; then
    case "${SHELL:-}" in
      */zsh) RC_FILE="$HOME/.zshrc" ;;
      *)     RC_FILE="$HOME/.bashrc" ;;
    esac
  fi

  # Single-quote escape BIN_PATH safely for POSIX shells.
  ESCAPED_BIN="'$(printf '%s' "$BIN_PATH" | sed "s/'/'\\\\''/g")'"

  MARKER_START="# >>> folio shell integration >>>"
  MARKER_END="# <<< folio shell integration <<<"
  TMP_FILE="$(mktemp)"
  trap 'rm -f "$TMP_FILE"' EXIT

  if [ -f "$RC_FILE" ]; then
    awk -v s="$MARKER_START" -v e="$MARKER_END" '
      $0 == s { skip = 1; next }
      $0 == e { skip = 0; next }
      !skip { print }
    ' "$RC_FILE" > "$TMP_FILE"
  else
    : > "$TMP_FILE"
  fi

  cat >> "$TMP_FILE" <<EOF

$MARKER_START
folio() {
  local tmp rc dest
  tmp="\$(mktemp "\${TMPDIR:-/tmp}/folio-cwd.XXXXXX")" || return
  $ESCAPED_BIN --cwd-file "\$tmp" "\$@"
  rc=\$?
  if [ -s "\$tmp" ]; then
    dest="\$(cat "\$tmp")"
    if [ -d "\$dest" ]; then
      cd -- "\$dest" || true
    fi
  fi
  rm -f -- "\$tmp"
  return "\$rc"
}
$MARKER_END
EOF

  mkdir -p "$(dirname -- "$RC_FILE")"
  cat "$TMP_FILE" > "$RC_FILE"
  rm -f "$TMP_FILE"
  trap - EXIT
  echo "      Updated integration block in $RC_FILE"
fi

echo ""
echo "Done! Reload your shell (e.g. 'source ${RC_FILE:-~/.bashrc}') and run 'folio'."
