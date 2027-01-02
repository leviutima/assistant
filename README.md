# Argos

**Um assistente que conhece a sua casa.** Ele acompanha os serviços, avisa quando algo sai do lugar e faz o que você pede, por voz ou texto, em português. Sem modelo de linguagem e sem mandar sua conversa para fora.

<table>
<tr>
<td width="33%" valign="top">

<img src="docs/images/start.png" alt="Tela inicial com a esfera de pontos e sugestões de pedidos">

**Pronto** para um pedido

</td>
<td width="33%" valign="top">

<img src="docs/images/listening.png" alt="Esfera reagindo à voz durante a gravação">

**Ouvindo**: a esfera acompanha a voz

</td>
<td width="33%" valign="top">

<img src="docs/images/answer.png" alt="Resposta falada com o pedido que foi entendido">

**Respondendo**, com o que ele entendeu

</td>
</tr>
</table>

[Arquitetura](#arquitetura) · [Como se conecta](#como-se-conecta) · [Rodar](#rodar) · [Ligar um serviço](#ligar-um-serviço-novo)

## O que ele faz

- **Conversa** por texto ou voz: "como está meu dia?", "adia o mercado para amanhã", "desliga o computador".
- **Executa** nos serviços, com "Desfazer" no que tem volta e confirmação no que é arriscado.
- **Avisa** sobre tomada, bateria, temperatura, memória, disco, backup, aplicação fora do ar e senhas erradas.
- **Aprende** o que é normal para cada horário, depois de 14 dias, e frases novas quando você escolhe o que quis dizer.
- **Mostra o que aprendeu**, e você pode apagar.

## Arquitetura

```mermaid
flowchart LR
  app[App] -->|texto ou áudio| core
  servicos[Serviços] -->|eventos e medidas| core
  core -->|pedidos| servicos
  subgraph servidor[Servidor de casa]
    core[Core em Go] <--> banco[(PostgreSQL)]
    core -->|áudio| ouvir[whisper.cpp]
    core -->|texto| falar[Piper]
  end
  core -->|avisos| ntfy[ntfy]
```

Um pedido passa por quatro passos: a frase é comparada com os exemplos conhecidos, as regras leem datas, horas e nomes, o risco decide se precisa de confirmação, e o serviço dono da ação a executa.

| Decisão | Por quê |
|---|---|
| **Sem modelo de linguagem** | Ele só faz o que está cadastrado e nunca inventa uma ação. Cada decisão pode ser explicada e testada |
| **Na dúvida, pergunta** | Se duas ações empatam, ele mostra as opções, e a escolha vira um exemplo novo |
| **Os serviços se apresentam** | Cada um declara o que conta e o que sabe fazer. Ligar um serviço novo não muda o código do `core` |
| **O risco é do serviço, a regra é daqui** | Sem risco declarado, a ação pede confirmação. Confirmar é um toque: um "sim" falado não basta, porque a transcrição pode errar |
| **Ninguém espera por ele** | Os serviços enviam em segundo plano. Com o Argos fora do ar, tudo segue, e o histórico chega depois |
| **Pedidos com identificador** | O mesmo pedido enviado duas vezes não faz a ação duas vezes |
| **Go** | Um programa só, sem nada além do PostgreSQL para funcionar. Em produção, o `core` tem limite de 128 MB de memória |
| **Voz em programas separados** | Se ela falhar, a conversa segue por texto. O áudio vira texto em casa e não é guardado |

Com 49 pedidos gravados, o Whisper `small` levou a 47 ações certas, 2 perguntas e nenhum erro. As medidas e o restante do desenho estão em [docs/specs](docs/specs/2026-12-28-assistant-design.md).

## Como se conecta

```mermaid
flowchart LR
  subgraph celular[Celular]
    hubapp[App Life Hub]
    argosapp[App Argos]
  end
  subgraph servidor[Servidor de casa]
    gate[Gatehouse<br/>contas e tokens]
    hub[Life Hub<br/>o dia, os livros e a casa]
    argos[Argos<br/>histórico e conversa]
  end
  pc[Computador]
  leitor[Leitor de livros]

  celular -->|login| gate
  celular -->|conversa| argos
  hubapp -->|dados e comandos| hub
  gate -->|auditoria, sem nomes| argos
  hub -->|o que aconteceu| argos
  argos -->|pedidos| hub
  pc -->|busca comandos| hub
  leitor -->|livros e progresso| hub

  classDef aqui stroke-width:4px
  class argos aqui
```

| Projeto | Papel no conjunto |
|---|---|
| [Gatehouse](https://github.com/leviutima/gatehouse) | Guarda as contas e emite os tokens que os outros conferem |
| [Life Hub](https://github.com/leviutima/life-hub) | Guarda tarefas, hábitos, metas e livros, e comanda o computador |
| **Argos** (este) | Recebe o que acontece nos outros, avisa e executa pedidos |
| [Design System](https://github.com/leviutima/Design-System) | Dá a aparência: componentes prontos para a web e o modelo dos apps |

- **Com o Gatehouse:** o app entra com a conta de lá, e cada serviço envia dados com seu próprio client. A auditoria chega sem nomes.
- **Com o Life Hub:** é ele quem conta sobre tarefas, hábitos, metas, livros, servidor e computador, e quem executa os pedidos sobre eles.
- **Dentro do Life Hub:** uma bolinha abre a mesma conversa, com a sessão que já está aberta lá.

## Rodar

Requer Go 1.26 e Docker.

```sh
docker compose up -d --wait
cd core
cp .env.example .env
set -a; . ./.env; set +a
go run ./cmd/assistant
```

O `core` sobe em http://localhost:9200. Partes opcionais, explicadas no `.env.example`:

| Parte | Variáveis | Sem ela |
|---|---|---|
| Ações nos serviços | `ASSISTANT_SERVICE_ADDRESSES` e o client `assistant-core` | Ele só fala de si e das entradas na conta |
| Voz | `ASSISTANT_LISTENER_URL` e `ASSISTANT_SPEAKER_URL` | A conversa fica só por texto |
| Avisos no celular | `NTFY_TOPIC` | Os avisos ficam só na conversa |
| Jeito de falar | `ASSISTANT_SPEECH_FILE`, no formato de [speech.example.md](core/speech.example.md) | Ele usa as frases dos serviços |

Para testar, rode `go vet ./...` e `go test ./...` em `core`. `assistant speech <arquivo>` confere o arquivo de fala.

### App

```sh
cd app
cp .env.example .env.local
npm install
npm run android
```

O login usa o client público `assistant-app` do Gatehouse, com o endereço de retorno `argos://callback`. O código novo chega sozinho, dentro da imagem do `core`. Só uma mudança na parte nativa pede um APK: o passo a passo está em [deploy](deploy/README.md#app-updates).

## Ligar um serviço novo

1. Crie um client confidencial para ele no Gatehouse e inclua em `ASSISTANT_SERVICES`.
2. O serviço se cadastra em `PUT /v1/services/{nome}`, com eventos, medidas e habilidades.
3. Ele envia o que acontece para `POST /v1/events` e `POST /v1/measurements`.
4. Para receber pedidos, ele responde em `POST /assistant/skills/{nome}`, e o endereço dele entra em `ASSISTANT_SERVICE_ADDRESSES`.

O endereço fica na configuração, e não no cadastro, para que um serviço não consiga desviar pedidos.

## Repositório

| Pasta | Conteúdo |
|---|---|
| `core` | O assistente (Go, PostgreSQL) |
| `app` | O aplicativo Android (Expo), com a esfera em código nativo |
| [`speaker`](speaker) | O programa que fala, com o Piper. Esta pasta é GPL-3.0-or-later |
| [`deploy`](deploy/README.md) | A instalação, a troca de versão sem parada e o backup |
| [`docs/specs`](docs/specs) | O desenho, com as decisões |

O nome é Argos. Os identificadores técnicos, como o repositório e os clients, continuam como `assistant`.

As mudanças seguem o caminho `feature → develop → staging → main`, sempre por pull request.

## Licença

O Argos usa a [licença MIT](LICENSE). A exceção é a pasta `speaker`, que usa a [GPL-3.0-or-later](speaker/LICENSE) porque importa o Piper.
