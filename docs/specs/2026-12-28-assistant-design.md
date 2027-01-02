# Argos: desenho

O nome é Argos. Os identificadores técnicos (repositório, clients e pastas) continuam como `assistant`.

## Objetivo

Um assistente pessoal que:

1. Recebe o que acontece em cada serviço da casa (servidor, Gatehouse, Life Hub e os próximos).
2. Aprende com isso e com as respostas do dono.
3. Conversa por voz ou texto, em português.
4. Executa ações nos serviços, com confirmação quando a ação é arriscada.

O cérebro é código próprio. Nenhum modelo de linguagem é usado, nem de fora nem instalado em casa. Há duas exceções, só para a voz: um programa que transforma fala em texto e outro que transforma texto em fala, ambos no servidor de casa.

## Limites assumidos

- Ele entende pedidos e perguntas sobre os serviços ligados a ele. Não conversa sobre assuntos gerais.
- As respostas são montadas a partir de frases escritas por nós, com variações.
- Ele só sabe o que os serviços contam ou o que o dono ensina.

## Partes

| Pasta | O que é |
|---|---|
| `core/` | Serviço em Go: recebe eventos, aprende, conversa e executa. PostgreSQL próprio |
| `voice/` | Fala para texto (Whisper) e texto para fala (Piper), sem porta aberta para fora |
| `app/` | Aplicativo Android em Expo, com a conversa em tela cheia |
| `widget/` | A mesma conversa para colocar dentro de outros sistemas: um componente web e um para React Native |
| `deploy/` | Mesmo esquema do Gatehouse e do Life Hub |

Dentro de `core/`, cada pacote tem uma função e é testado sozinho:

| Pacote | Função |
|---|---|
| `services` | Cadastro dos serviços: o que contam e o que sabem fazer |
| `events` | Recebe, valida e guarda eventos e medidas |
| `baseline` | Aprende o que é normal em cada medida |
| `routine` | Encontra horários e sequências que se repetem |
| `phrases` | Descobre qual ação uma frase pede |
| `conversation` | Conduz o diálogo e monta as respostas |
| `actions` | Aplica as regras de risco, executa, desfaz e registra |
| `identity` | Confere os tokens do Gatehouse e diz quem está falando |

## Como um serviço se liga

Cada serviço envia um cadastro e, depois, o que acontece. Ligar um serviço novo não muda o código do `core`.

**Cadastro** (`PUT /v1/services/{nome}`):

- eventos que pode enviar, com um nome legível;
- medidas que pode enviar, com unidade;
- habilidades: o que sabe fazer ou responder, com frases de exemplo, parâmetros (texto, dia ou hora) e risco;
- respostas para as situações dessas habilidades. O arquivo de fala do dono vale mais do que elas.

**Eventos** (`POST /v1/events`, em lotes): identificador, tipo, momento e dados. O mesmo identificador enviado duas vezes conta uma vez só.

**Medidas** (`POST /v1/measurements`, em lotes): nome, momento e valor.

**Habilidades** (`POST {endereço}/assistant/skills/{nome}`): o `core` manda o identificador do pedido, os valores, o dia de hoje e o fuso. O serviço devolve a situação e os valores da resposta e, se for o caso, itens, opções para escolher ou um pedido de confirmação. O mesmo identificador enviado duas vezes não faz a ação duas vezes. Para desfazer, `POST {endereço}/assistant/requests/{id}/undo`: quem guarda como voltar é o serviço.

O `core` chama o serviço no endereço configurado no servidor. O endereço nunca vem do cadastro, para que um serviço não consiga desviar chamadas.

Se o assistente estiver fora do ar, o serviço continua funcionando e reenvia depois. Nenhum login, tarefa ou comando espera por ele.

### Primeiros serviços

| Serviço | O que conta | O que faz |
|---|---|---|
| Servidor (pelo Life Hub) | Uma medição por minuto e o estado de cada aplicação | Na primeira versão, só consulta |
| Computador (pelo Life Hub) | Quando liga e desliga | Ligar, desligar e reiniciar |
| Life Hub | Tarefas, hábitos e metas | Criar, editar, adiar, concluir e apagar |
| Gatehouse | Os eventos de auditoria que já existem | Na primeira versão, só consulta |

O Gatehouse envia os eventos em segundo plano, a partir da tabela de auditoria, sem nomes, endereços de rede nem navegador. Assim, apagar ou anonimizar uma pessoa lá não deixa o nome dela aqui. Cada mudança no Gatehouse e no Life Hub é feita no repositório deles.

Os impulsos do Life Hub não são enviados até o dono ligar essa opção. Quando ligada, eles nunca aparecem em notificação e só são falados quando o dono pergunta.

## Como aprende

Tudo o que foi aprendido aparece em uma lista, com o motivo, e pode ser corrigido ou apagado. Apagar vale na hora.

### O que é normal

Para cada medida, guarda a mediana e a variação típica por hora e por tipo de dia (útil ou fim de semana). As medições recentes pesam mais.

- Só avisa depois de 14 dias de dados.
- O valor precisa ficar fora do normal por 10 minutos seguidos.
- O mesmo aviso não se repete em menos de 6 horas.
- "Isso é normal" ensina que aquele valor é aceitável.

Limites fixos valem desde o primeiro dia:

| Aviso | Quando | De noite |
|---|---|---|
| Fora da tomada | 5 minutos sem carregar | Chega |
| Bateria | Abaixo de 30% sem carregar | Chega |
| Temperatura | Acima de 85 °C por 10 minutos | Chega |
| Aplicação | 5 minutos fora do ar | Chega |
| Senha errada | 5 em uma hora | Chega |
| Memória e disco | Acima de 90% por 10 minutos | Espera |
| Backup | Mais de 48 horas | Espera |

- De noite é das 23h às 7h. O que espera chega às 7h, se ainda estiver acontecendo.
- Quando a situação passa, ele avisa uma vez.
- "Isso é normal" não vale para tomada, bateria, temperatura e senha errada.
- O aviso entra na conversa e vai para o ntfy. Com o servidor desligado ou sem internet, nada chega.

### Rotina

Procura duas coisas: um evento que se repete perto da mesma hora e um evento que costuma vir depois de outro. Uma sugestão exige pelo menos 6 repetições em 4 semanas e acerto em 70% das vezes.

### Frases

1. As frases de exemplo dos serviços formam o conhecimento inicial.
2. A frase é simplificada (acentos, maiúsculas, pontuação) e comparada com as conhecidas por pedaços de palavras. Assim, erros pequenos de escrita ou de transcrição não atrapalham.
3. Datas, horas, números e nomes de itens são lidos por regras.
4. Se a melhor opção for fraca, ou se duas empatarem, ele pergunta e mostra as opções.
5. A escolha vira um exemplo novo.
6. Para ação, a certeza precisa ser alta. Para só responder, basta a opção estar bem à frente das outras.
7. Se a palavra principal foi trocada por uma desconhecida, não é a mesma pergunta: "o que é bitcoin" não recebe a resposta de outro assunto.
8. Em uma frase longa, o assunto aparece pelas palavras que só ele tem. Com duas ou mais, ele responde. Com uma, pergunta se é aquilo, e a escolha vira um exemplo novo.

### Arquivo de fala

Um arquivo em Markdown dá ao assistente o ponto de partida da conversa: regras de tom, abreviações, exemplos do que o dono costuma dizer e várias respostas para cada situação. Ele foi montado a partir das conversas do dono sobre os projetos.

- É pessoal, fica só no servidor e no computador do dono e nunca entra no repositório. O repositório tem um modelo neutro.
- O comando `assistant speech <arquivo>` aponta frases repetidas em pedidos diferentes, respostas com lacunas diferentes e nomes inválidos.
- Um nome que começa com `saber_` é um assunto: perguntas em "Entender" e a resposta, com o mesmo nome, em "Responder". É assim que ele explica os projetos e o que o dono quiser, sem inventar.
- O que o assistente aprende depois fica no banco e vale mais do que o arquivo.
- As frases de exemplo dos serviços e as do arquivo formam o conhecimento inicial.

### Pedidos compostos

Um pedido pode juntar várias ações. Uma frase ensinada pode apontar para uma lista de ações.

### Sim e não

- Duas recusas seguidas silenciam uma sugestão por 30 dias.
- Três aceites seguidos fazem o assistente oferecer a automação.
- Uma automação só nasce com o sim do dono e pode ser pausada na lista.

## Risco das ações

| Risco | Exemplo | Regra |
|---|---|---|
| Leitura | Ver o dia | Executa direto |
| Com desfazer | Adiar uma tarefa | Executa e mostra "Desfazer" |
| Com confirmação | Desligar o computador, apagar | Espera o toque em "Confirmar" |

- O serviço declara o risco. Ação sem risco declarado pede confirmação.
- Mudar mais de 5 itens de uma vez pede confirmação.
- O pedido de confirmação vence em 2 minutos, vale uma vez e só para aqueles parâmetros.
- A confirmação é um toque. Falar "sim" não basta para ação arriscada, porque a transcrição pode errar e outra pessoa pode estar por perto.
- Uma automação pode incluir ação com confirmação somente se o dono autorizar aquela ação na regra. Ela avisa 1 minuto antes e pode ser cancelada. Apagar nunca é automatizado.
- Não existe execução de comando livre no servidor.
- Toda ação fica registrada: quem ou o que pediu, quando, parâmetros e resultado.

## Identidade

- O login é do Gatehouse. O app usa o login nativo, como o Life Hub.
- O assistente é de uma pessoa só. As contas aceitas ficam na configuração, por emissor e identificador, porque o dono tem contas em mais de um realm.
- Nos outros sistemas, o componente usa a sessão que já está aberta neles.
- Cada serviço tem seu próprio client confidencial e só envia dados em seu nome.
- O `core` tem um client próprio para chamar as ações. Cada serviço confere esse client e libera só as ações que cadastrou.
- Nenhum token ou conteúdo de conversa vai para os logs.

## Conversa

Uma conversa só, guardada no servidor e vista em todos os lugares. Cada mensagem recebe a resposta na mesma chamada. A conexão aberta (SSE) entra com os avisos, quando o assistente passa a falar primeiro.

Estados: pronto, ouvindo, pensando, falando e esperando uma resposta. A esfera de pontos representa o estado pelo movimento e o serviço pela cor.

| Lugar | Formato |
|---|---|
| App próprio | Tela cheia |
| Gatehouse | Bolinha no canto que abre um painel |
| Life Hub no celular | Bolinha que abre uma folha |
| Life Hub na web | Painel ao lado |

Sempre dá para escrever em vez de falar, e tudo o que é falado também aparece escrito. Com a opção de reduzir movimento ligada, a esfera fica parada.

## Voz

**Ouvir.** O dono toca no microfone e fala. O áudio vai ao servidor, vira texto e é apagado em seguida. Não há escuta contínua nem palavra de ativação na primeira versão.

**O que a tela mostra ao ouvir.** Cada momento tem um nome na tela: abrindo o microfone, estou ouvindo, enviando, áudio enviado e pensando na resposta. O ponto vermelho, o tempo e as ondas só aparecem com o microfone já aberto. O pedido falado aparece como "Você disse", para o dono conferir o que foi entendido. Dá para cancelar em qualquer momento até o pedido ser entendido.

**Fim da fala.** O envio acontece sozinho após 1,3 segundo de silêncio, ou no botão Enviar. O limite é de 20 segundos. Aos 0,6 segundo a tela avisa que vai enviar, e falar de novo continua a gravação. O Android informa o pico de cada medição, então só conta como voz o som que dura três medições seguidas: teclas, cliques e batidas não adiam o envio. O ruído do ambiente é o nível que 10% das medições recentes não passam.

**Falar.** O assistente tem voz própria, gerada no servidor pelo Piper com a voz brasileira Faber. O volume do áudio move a esfera. Ele responde em voz alta quando o pedido foi falado, e só por escrito quando foi digitado. A fala pode ser desligada e para quando o dono toca no microfone.

**Confirmar.** Uma ação com risco continua pedindo um toque na tela. Um "sim" falado não confirma.

**Voz exclusiva.** Em uma etapa posterior, uma voz só dele pode ser treinada com gravações de alguém que autorize esse uso.

Metas, medidas no servidor antes de construir:

- tempo para transcrever uma frase de 5 segundos (meta: até 2 segundos);
- tempo para gerar uma resposta de 15 palavras (meta: até 1 segundo);
- memória usada pelos dois programas, sem prejudicar o que já roda;
- acerto em 50 frases reais de pedidos, com os modelos `base` e `small`.

Resultado, com 49 frases gravadas:

| Programa | Tempo | Memória | Pedidos certos |
|---|---|---|---|
| Whisper `small` | 1,8 a 2,2 s | 350 MB | 47, e pergunta em 2 |
| Whisper `base` | 0,6 a 0,7 s | 174 MB | 36, pergunta em 12 e erra 1 |
| Piper, voz Faber | 0,8 s para 16 palavras | 240 MB | |

Escolhido o `small`: a espera a mais é pequena e ele não trocou nenhum pedido.

A licença do programa e a de cada voz são conferidas antes da escolha. Se o servidor não atingir as metas, o app usa a voz e o reconhecimento do próprio aparelho somente se funcionarem sem internet. Se nem isso servir, a conversa começa por texto.

## Dados

| Dado | Tempo guardado |
|---|---|
| Medidas por minuto | 90 dias |
| Resumo por hora | Sem prazo |
| Eventos | 2 anos |
| Conversas | Até o dono apagar |
| Áudio | Não é guardado |

O banco entra em um backup criptografado como o do Life Hub. O acesso é só pelo Tailscale.

## Quando algo falha

- Serviço fora do ar: diz qual não respondeu e não finge que executou.
- Resultado incerto (sem resposta a tempo): consulta o serviço antes de responder e nunca repete a ação sozinho.
- Voz fora do ar: a conversa segue por texto.
- Frase não entendida duas vezes: mostra o que sabe fazer.

## Etapas

Cada etapa vai para produção e serve sozinha.

1. **Coleta.** `core` com cadastro, eventos, medidas, login e envio pelo Life Hub e pelo Gatehouse. Pronta quando os três primeiros serviços aparecem com histórico crescente e nenhum evento se perde após uma hora com o assistente desligado.
2. **Conversa por texto.** `phrases`, `conversation`, `actions` e o app próprio com a esfera. Pronta quando os pedidos da prévia funcionam de verdade no celular.
3. **Avisos.** `baseline`, limites fixos e notificações.
4. **Voz.** Medição no servidor, ouvir e falar.
5. **Outros lugares.** Componente no Gatehouse e no Life Hub do celular.
6. **Rotina.** Sugestões e automações, quando já houver semanas de histórico.
7. **Life Hub na web**, com o painel ao lado. Tem um desenho próprio.

O microfone dentro do Life Hub do celular exige instalar um APK novo uma vez.

## Atualização do app

O código do app vai dentro da imagem do `core`, que o entrega assinado. O celular só aceita o que foi assinado pela chave do dono, guardada fora do repositório. Quando a parte nativa muda, o próprio app oferece o APK novo e o Android pede a confirmação. O `native.json` registra a parte nativa de cada versão, e a verificação do repositório falha se ela mudar sem subir a versão.

## Testes

- Cada pacote do `core` com testes próprios e relógio controlado.
- Aprendizado testado com históricos gerados, que contêm padrões conhecidos e ruído. Mede os avisos certos e os falsos.
- Frases testadas com um conjunto separado, que não entra no treino. Uma mudança que piore o acerto não passa.
- Risco: nenhuma ação com confirmação executa sem o toque, com pedido vencido ou com parâmetros trocados.
- Ligação com os serviços testada por contrato, igual para todos.

## Fora desta versão

iPhone, mais de uma pessoa, palavra de ativação, acesso pela internet aberta, comandos livres no servidor e conversa sobre assuntos gerais.
