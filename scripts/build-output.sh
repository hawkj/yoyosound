#!/usr/bin/env bash
set -euo pipefail

# Build artifacts into ./output
#
# Usage:
#   ./scripts/build-output.sh
#
# Optional:
#   MUREKA_API_URL=https://api.mureka.ai
#   MUREKA_SONG_VOCAL_FIELD=vocal_id
#   OUT_DIR=output
#   APP_NAME=yoyosound
#   BUNDLE_ID=dev.yoyosound.demo   (macOS .app Info.plist)
#   BUNDLE_NAME=YoyoSound          (menu bar / Finder display name)
#   SKIP_WINDOWS=1                 (mac only)
#
# Notes:
# - macOS: `go build` for this machine (arm64 or amd64), then wrap in a double-clickable `.app` bundle.
# - Windows amd64 build is best done with `fyne-cross` (recommended).
#   If `fyne-cross` is not installed, we will attempt a plain Go cross-compile,
#   which may fail due to CGO requirements in Fyne.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="${OUT_DIR:-"${ROOT_DIR}/output"}"
APP_NAME="${APP_NAME:-yoyosound}"

case "$(uname -s)/$(uname -m)" in
Darwin/arm64) DARWIN_GOARCH=arm64 ;;
Darwin/x86_64) DARWIN_GOARCH=amd64 ;;
*)
  echo "ERROR: This script only assembles a macOS .app on Darwin (arm64 or amd64)." >&2
  exit 1
  ;;
esac

mkdir -p "${OUT_DIR}"
rm -f "${OUT_DIR}/${APP_NAME}" "${OUT_DIR}/${APP_NAME}.exe"
rm -rf "${OUT_DIR}/${APP_NAME}.app"

MACOS_BIN="$(mktemp "${TMPDIR:-/tmp}/${APP_NAME}.XXXXXX")"
trap 'rm -f "${MACOS_BIN}"' EXIT

echo "==> Building macOS (darwin/${DARWIN_GOARCH}) -> ${OUT_DIR}/${APP_NAME}.app"
(
  cd "${ROOT_DIR}"
  GOOS=darwin GOARCH="${DARWIN_GOARCH}" \
    go build -o "${MACOS_BIN}" ./cmd/yoyosound
)
APP_BUNDLE="${OUT_DIR}/${APP_NAME}.app"
MACOS_DIR="${APP_BUNDLE}/Contents/MacOS"
mkdir -p "${MACOS_DIR}"
cp -f "${MACOS_BIN}" "${MACOS_DIR}/${APP_NAME}"
chmod 755 "${MACOS_DIR}/${APP_NAME}"
rm -f "${MACOS_BIN}"
trap - EXIT

BUNDLE_ID="${BUNDLE_ID:-dev.yoyosound.demo}"
BUNDLE_NAME="${BUNDLE_NAME:-YoyoSound}"
cat >"${APP_BUNDLE}/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleExecutable</key>
  <string>${APP_NAME}</string>
  <key>CFBundleIdentifier</key>
  <string>${BUNDLE_ID}</string>
  <key>CFBundleName</key>
  <string>${BUNDLE_NAME}</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>1.0</string>
  <key>CFBundleVersion</key>
  <string>1</string>
  <key>LSMinimumSystemVersion</key>
  <string>11.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
EOF

if [[ "${SKIP_WINDOWS:-}" == "1" ]]; then
  echo "    SKIP_WINDOWS=1 set; skipping Windows build."
  echo
  echo "==> Done. Artifacts:"
  ls -lad "${OUT_DIR}/${APP_NAME}.app"
  exit 0
fi

echo "==> Building Windows (windows/amd64) -> ${OUT_DIR}/${APP_NAME}.exe"
if command -v fyne-cross >/dev/null 2>&1; then
  echo "    Using fyne-cross (recommended)."
  if ! command -v docker >/dev/null 2>&1; then
    echo "ERROR: docker not found. Please install Docker Desktop and ensure Docker daemon is running." >&2
    exit 1
  fi
  if ! docker info >/dev/null 2>&1; then
    echo "ERROR: Docker daemon not running or not accessible." >&2
    echo "Fix: start Docker Desktop, wait until it shows 'Running', then re-run this script." >&2
    exit 1
  fi
  (
    cd "${ROOT_DIR}"
    rm -rf .fyne-cross-dist
    fyne-cross windows -arch amd64 -app-id "yoyosound.demo" -name "${APP_NAME}" -output "${APP_NAME}" \
      ./cmd/yoyosound
    # fyne-cross writes a zip to ./fyne-cross/dist by default; extract exe into OUT_DIR
    ZIP="fyne-cross/dist/windows-amd64/${APP_NAME}.zip"
    if [[ ! -f "${ZIP}" ]]; then
      echo "ERROR: Could not find ${ZIP}. Please check fyne-cross output." >&2
      exit 1
    fi
    TMP_DIR="$(mktemp -d)"
    trap 'rm -rf "${TMP_DIR}"' EXIT
    unzip -o "${ZIP}" -d "${TMP_DIR}" >/dev/null
    if [[ -f "${TMP_DIR}/${APP_NAME}.exe" ]]; then
      cp -f "${TMP_DIR}/${APP_NAME}.exe" "${OUT_DIR}/${APP_NAME}.exe"
    else
      echo "ERROR: Could not find ${APP_NAME}.exe inside ${ZIP}." >&2
      exit 1
    fi
    rm -rf "${TMP_DIR}"
    trap - EXIT
  )
else
  echo "    fyne-cross not found; attempting plain cross-compile (may fail)."
  echo "    Install fyne-cross if this fails: https://github.com/fyne-io/fyne-cross" >&2
  (
    cd "${ROOT_DIR}"
    GOOS=windows GOARCH=amd64 \
      go build -o "${OUT_DIR}/${APP_NAME}.exe" ./cmd/yoyosound
  )
fi

echo
echo "==> Done. Artifacts:"
ls -lad "${OUT_DIR}/${APP_NAME}.app" "${OUT_DIR}/${APP_NAME}.exe"
