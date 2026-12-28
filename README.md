# Assistente

Assistente pessoal que acompanha os serviços da casa, aprende com eles e conversa em português, sem modelo de linguagem. O desenho está em [docs/specs](docs/specs/2026-12-28-assistant-design.md).

Pronto até agora: o `core`, que recebe e guarda o histórico de cada serviço.

## Rodar

```sh
docker compose up -d --wait
cd core
cp .env.example .env
set -a; . ./.env; set +a
go run ./cmd/assistant
```

## Testar

```sh
cd core
go vet ./...
go test ./...
```

## Fala

`assistant speech <arquivo>` confere o arquivo que ensina o assistente a entender e a responder. O formato está em [speech.example.md](core/speech.example.md).
