#!/usr/bin/env bash
set -euo pipefail

# Build artifacts into ./output
#
# Usage:
#   MUREKA_API_KEY=op_xxx ./scripts/build-output.sh
#
# Optional:
#   MUREKA_API_URL=https://api.mureka.ai
#   MUREKA_SONG_VOCAL_FIELD=vocal_id
#   OUT_DIR=output
#   APP_NAME=yoyosound
#
# Notes:
# - macOS arm64 build uses plain `go build`.
# - Windows amd64 build is best done with `fyne-cross` (recommended).
#   If `fyne-cross` is not installed, we will attempt a plain Go cross-compile,
#   which may fail due to CGO requirements in Fyne.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="${OUT_DIR:-"${ROOT_DIR}/output"}"
APP_NAME="${APP_NAME:-yoyosound}"

if [[ -z "${MUREKA_API_KEY:-}" ]]; then
  echo "ERROR: MUREKA_API_KEY is required (export it before running)." >&2
  echo "Example: MUREKA_API_KEY=op_xxx $0" >&2
  exit 1
fi

mkdir -p "${OUT_DIR}"
rm -f "${OUT_DIR}/${APP_NAME}" "${OUT_DIR}/${APP_NAME}.exe"

echo "==> Building macOS (darwin/arm64) -> ${OUT_DIR}/${APP_NAME}"
(
  cd "${ROOT_DIR}"
  GOOS=darwin GOARCH=arm64 \
    go build -o "${OUT_DIR}/${APP_NAME}" \
    -ldflags "-X main.builtinAPIKey=${MUREKA_API_KEY}" \
    ./cmd/yoyosound
)

echo "==> Building Windows (windows/amd64) -> ${OUT_DIR}/${APP_NAME}.exe"
if [[ "${SKIP_WINDOWS:-}" == "1" ]]; then
  echo "    SKIP_WINDOWS=1 set; skipping Windows build."
  echo
  echo "==> Done. Artifacts:"
  ls -la "${OUT_DIR}/${APP_NAME}"
  exit 0
fi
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
    fyne-cross windows -arch amd64 -app-id "yoyosound.demo" -name "${APP_NAME}" -output "${APP_NAME}" ./cmd/yoyosound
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
      go build -o "${OUT_DIR}/${APP_NAME}.exe" \
      -ldflags "-X main.builtinAPIKey=${MUREKA_API_KEY}" \
      ./cmd/yoyosound
  )
fi

echo
echo "==> Done. Artifacts:"
ls -la "${OUT_DIR}/${APP_NAME}" "${OUT_DIR}/${APP_NAME}.exe"

