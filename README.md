# Argos

Assistente pessoal que acompanha os serviços da casa, aprende com eles e conversa em português, sem modelo de linguagem. O desenho está em [docs/specs](docs/specs/2026-12-28-assistant-design.md).

Pronto até agora: o `core`, que recebe e guarda o histórico de cada serviço, conversa por texto, pede ações aos serviços e avisa quando algo sai do lugar; a voz, para falar com ele e ouvir a resposta; e o app, que se atualiza sozinho.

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

## Avisos

A cada minuto o `core` confere as medidas e avisa sobre tomada, bateria, temperatura, memória, disco, aplicações, backup e senhas erradas. Depois de 14 dias, também avisa quando uma medida foge do normal do horário. O aviso entra na conversa e vai para o tópico do ntfy em `NTFY_TOPIC`.

## Voz

Dois programas ficam ao lado do `core`: o whisper.cpp transforma a fala em texto e o Piper, em [speaker](speaker), transforma a resposta em fala. O `core` os encontra em `ASSISTANT_LISTENER_URL` e `ASSISTANT_SPEAKER_URL`. Sem eles, a conversa segue por texto. O áudio não é guardado.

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

Quem publica só código não precisa de APK: a imagem do `core` leva o app novo e o celular o baixa. Quando a parte nativa muda, suba `version` e `versionCode` no `app.json`, rode `npm run native:record`, monte com `scripts/build-apk.sh` e publique com `scripts/publish-apk.sh`. Os detalhes estão em [deploy](deploy/README.md#app-updates).

O login usa o client público `assistant-app` do Gatehouse, com o endereço de retorno `argos://callback`.
