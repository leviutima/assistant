# Assistente

Assistente pessoal que acompanha os serviços da casa, aprende com eles e conversa em português, sem modelo de linguagem. O desenho está em [docs/specs](docs/specs/2026-12-28-assistant-design.md).

Pronto até agora: o `core`, que recebe e guarda o histórico de cada serviço, conversa por texto e pede ações aos serviços.

## Rodar

```sh
docker compose up -d --wait
cd core
cp .env.example .env
set -a; . ./.env; set +a
go run ./cmd/assistant
```

## Conversar

Sem os endereços dos serviços, o assistente só responde sobre ele mesmo e sobre as entradas na conta. Para ele agir, preencha `ASSISTANT_SERVICE_ADDRESSES` e o client `assistant-core` no `.env`.

## Testar

```sh
cd core
go vet ./...
go test ./...
```

## Fala

`assistant speech <arquivo>` confere o arquivo que ensina o assistente a entender e a responder. O formato está em [speech.example.md](core/speech.example.md).

## App

O `app` é o aplicativo Android, em Expo. A esfera de pontos é código nativo e fica em `app/modules/sphere`.

```sh
cd app
cp .env.example .env.local
npm install
npm run android
```

O login usa o client público `assistant-app` do Gatehouse, com o endereço de retorno `assistente://callback`.
