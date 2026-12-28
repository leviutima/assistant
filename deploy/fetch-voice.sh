#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
mkdir -p voice
SITE=https://huggingface.co

fetch() {
  local sum=$1 url=$2 file
  file="voice/$(basename "$url")"
  if [ -f "$file" ] && echo "$sum  $file" | sha256sum -c --quiet 2> /dev/null; then return; fi
  curl -fsSL --retry 3 -o "$file.part" "$SITE/$url"
  echo "$sum  $file.part" | sha256sum -c --quiet
  chmod 644 "$file.part"
  mv "$file.part" "$file"
  echo "$file"
}

fetch ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb ggerganov/whisper.cpp/resolve/main/ggml-small-q5_1.bin
fetch 75e913eb463db0b6ac7ddf68d3e4c9ac19ace36dc3b710a81039b448352b8ffc rhasspy/piper-voices/resolve/main/pt/pt_BR/faber/medium/pt_BR-faber-medium.onnx
fetch 6b6801319e5a70aa4d75c63343515f55d1cd671ecd1ac511586bc16216812261 rhasspy/piper-voices/resolve/main/pt/pt_BR/faber/medium/pt_BR-faber-medium.onnx.json
echo "The voice files are ready"
