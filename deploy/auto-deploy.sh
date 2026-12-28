#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
IMAGES="${ASSISTANT_IMAGES:-ghcr.io/leviutima}"
IMAGES_TO_KEEP=5

docker pull --quiet "$IMAGES/assistant-core:production" > /dev/null
tag=$(docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$IMAGES/assistant-core:production")
[[ "$tag" =~ ^[0-9a-f]{40}$ ]] || { echo "Unexpected revision: $tag"; exit 1; }

if [ "$tag" = "$(cat .seen 2>/dev/null || true)" ]; then exit 0; fi
if [ "$tag" = "$(cat .tag 2>/dev/null || true)" ]; then
  echo "$tag" > .seen
  exit 0
fi

code=0
./deploy.sh "$tag" || code=$?
if [ "$code" = 75 ]; then exit 0; fi
echo "$tag" > .seen

if [ "$code" != 0 ]; then
  ./notify.sh "Deploy do Assistente falhou" "A versão ${tag:0:7} não entrou no ar. A anterior continua atendendo." 4 || true
  exit "$code"
fi
./notify.sh "Assistente atualizado" "A versão ${tag:0:7} está no ar." 3 || true

for image in core; do
  docker images --format '{{.Tag}}' "$IMAGES/assistant-$image" |
    { grep -E '^[0-9a-f]{40}$' || true; } |
    tail -n "+$((IMAGES_TO_KEEP + 1))" |
    { grep -vx "$tag" || true; } |
    while read -r old; do docker rmi "$IMAGES/assistant-$image:$old" > /dev/null || true; done
done
