#!/usr/bin/env bash
# Cross-compile a CLI bundle: binary + examples/agent.yaml + README + run helper.
# Usage: ./scripts/bundle.sh <linux|darwin|windows> [amd64|arm64]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OS="${1:-}"
ARCH="${2:-amd64}"
EXAMPLE="$ROOT/examples/agent.yaml"
CMD_PKG="$ROOT/cmd/aizen"
BIN_NAME="aizen"

usage() {
  echo "usage: $0 <linux|darwin|windows> [amd64|arm64]" >&2
  exit 2
}

case "$OS" in
  linux|darwin|windows) ;;
  *) usage ;;
esac
case "$ARCH" in
  amd64|arm64) ;;
  *)
    echo "unsupported arch: $ARCH (use amd64 or arm64)" >&2
    exit 2
    ;;
esac

if [[ ! -f "$EXAMPLE" ]]; then
  echo "missing example config: $EXAMPLE" >&2
  exit 1
fi
if grep -qE '^[[:space:]]*apiKey:' "$EXAMPLE"; then
  echo "refusing to bundle: $EXAMPLE still contains apiKey (use apiKeyEnv only)" >&2
  exit 1
fi
if [[ ! -d "$CMD_PKG" ]]; then
  echo "missing command package: $CMD_PKG" >&2
  exit 1
fi

OUT="$ROOT/dist/${OS}-${ARCH}"
ZIP="$ROOT/dist/aizen-${OS}-${ARCH}.zip"
mkdir -p "$OUT"
cp "$EXAMPLE" "$OUT/agent.yaml"

EXT=""
RUN_HELPER="run.sh"
if [[ "$OS" == "windows" ]]; then
  EXT=".exe"
  RUN_HELPER="run.bat"
fi
BIN="$OUT/${BIN_NAME}${EXT}"

cat > "$OUT/README.txt" <<EOF
aizen CLI (${OS}/${ARCH})

Requirements
  - A modern terminal for the TUI (or use: ${BIN_NAME}${EXT} -plain)

Run
  1. From any project directory (workdir = your current directory):
       /path/to/this/bundle/${RUN_HELPER}
     or on Windows: run.bat
     Or invoke the binary with an absolute config path and -workdir of your choice:
       /path/to/this/bundle/${BIN_NAME}${EXT} -config /path/to/this/bundle/agent.yaml -workdir .
  2. If OPENROUTER_API_KEY is not set, the app prompts for the key at startup
     (hidden input). You can also set the env var or pass -api-key.
  3. A bin wrapper can exec ${RUN_HELPER}; workdir stays the caller's PWD.

Optional
  Linux/macOS: export AIZEN_CONFIG_DIR=\$HOME/.config/aizen
  Windows:     set AIZEN_CONFIG_DIR=%LOCALAPPDATA%\\aizen

Keys (TUI)
  Tab          cycle mode ask / plan / agent
  Enter        send
  Ctrl+A       stop
  Ctrl+C       quit
  Up/Down      scroll conversation
  Alt+Up/Down  prompt history
EOF

if [[ "$OS" == "windows" ]]; then
  cat > "$OUT/run.bat" <<'EOF'
@echo off
set "DIR=%~dp0"
"%DIR%aizen.exe" -config "%DIR%agent.yaml" -workdir "%CD%" %*
EOF
else
  cat > "$OUT/run.sh" <<EOF
#!/usr/bin/env bash
DIR="\$(cd "\$(dirname "\$0")" && pwd)"
exec "\$DIR/${BIN_NAME}" -config "\$DIR/agent.yaml" -workdir "\$PWD" "\$@"
EOF
  chmod +x "$OUT/run.sh"
fi

echo "building ${BIN_NAME}${EXT} (${OS}/${ARCH})..."
(
  cd "$ROOT"
  CGO_ENABLED=0 GOOS="$OS" GOARCH="$ARCH" go build -o "$BIN" ./cmd/aizen
)

rm -f "$ZIP"
FOLDER="$(basename "$OUT")"
if command -v zip >/dev/null 2>&1; then
  (
    cd "$ROOT/dist"
    zip -r -q "$(basename "$ZIP")" "$FOLDER"
  )
else
  python3 - <<PY
import zipfile
from pathlib import Path
root = Path("$OUT")
zip_path = Path("$ZIP")
folder = "$FOLDER"
with zipfile.ZipFile(zip_path, "w", zipfile.ZIP_DEFLATED) as zf:
    for p in sorted(root.rglob("*")):
        if p.is_file():
            zf.write(p, Path(folder) / p.relative_to(root))
print("wrote", zip_path)
PY
fi

echo "bundle: $OUT"
echo "zip:    $ZIP"
ls -la "$OUT" "$ZIP"
