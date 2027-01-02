package conversation

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"assistant/internal/actions"
	"assistant/internal/phrases"
	"assistant/internal/when"
)

const (
	requestApprove = "aprovar"
	requestRefuse  = "recusar"
	requestStop    = "parar"
	requestChoose  = "escolher_opcao"
	requestNormal  = "e_normal"

	accounts       = "gatehouse"
	manyFailures   = 3
	accountsWindow = 24 * time.Hour
	accountsMemory = 30 * 24 * time.Hour
)

var slotPattern = regexp.MustCompile(`\{[^{}]*\}`)

var builtin = map[string]bool{
	requestApprove: true, requestRefuse: true, requestStop: true, requestChoose: true,
	"saudacao": true, "elogio": true, "nao_gostei": true, "mais_opcoes": true, "desfazer": true, "nao_entendi": true,
	"por_que": true, "onde_paramos": true, "entradas_na_conta": true, "avisar_quando": true,
	"o_que_aprendeu": true, "esquecer": true, "ajuda": true, "quem_e_voce": true,
	"o_que_sabe_de_mim": true,
	"o_que_avisa":       true, "avisos_recentes": true, requestNormal: true,
	"temperatura_servidor": true, "bateria_servidor": true, "despedida": true, "ainda_nao_sei": true,
	"que_horas_sao": true, "que_dia_e_hoje": true,
}

var changes = map[string]bool{
	requestApprove: true, requestRefuse: true, requestStop: true, requestChoose: true, requestNormal: true,
	"desfazer": true, "esquecer": true, "avisar_quando": true,
}

var builtinTitles = map[string]string{
	"desfazer": "Desfazer a última ação", "entradas_na_conta": "Ver as entradas na conta",
	"o_que_aprendeu": "Ver o que aprendi", "esquecer": "Esquecer a última frase", "ajuda": "Ver o que sei fazer",
	"o_que_sabe_de_mim": "Contar o que sei de você",
	"o_que_avisa":       "Contar o que eu aviso", "avisos_recentes": "Ver os últimos avisos", requestNormal: "Tratar o último aviso como normal",
	"temperatura_servidor": "Ver a temperatura do servidor", "bateria_servidor": "Ver a bateria do servidor",
	"onde_paramos": "Lembrar o último pedido", "quem_e_voce": "Dizer quem eu sou",
	"que_horas_sao": "Dizer as horas", "que_dia_e_hoje": "Dizer que dia é hoje",
}

func (t *turn) converse(ctx context.Context, match phrases.Match) error {
	simple := map[string]string{
		requestApprove: "nada_pendente", requestRefuse: "recusa_aceita", requestStop: "recusa_aceita", requestChoose: "nada_pendente",
		"saudacao": "saudacao", "elogio": "elogio_recebido", "nao_gostei": "reclamacao", "nao_entendi": "explicar_situacao",
		"despedida": "despedida", "ainda_nao_sei": "ainda_nao_sei",
	}
	if situation, found := simple[match.Request]; found {
		return t.say(ctx, situation, nil, Card{})
	}
	if _, topic := t.know.voice.Topic(match.Request); topic {
		return t.say(ctx, match.Request, nil, Card{})
	}
	switch match.Request {
	case "que_horas_sao":
		return t.say(ctx, "hora_certa", map[string]string{"agora": when.Hour(t.now, t.now)}, Card{})
	case "que_dia_e_hoje":
		return t.say(ctx, "dia_certo", map[string]string{"data": when.DayOf(t.now).Full()}, Card{})
	case "desfazer":
		return t.undoLast(ctx)
	case "por_que", "onde_paramos":
		return t.remember(ctx, match.Request)
	case "entradas_na_conta":
		return t.accounts(ctx)
	case "o_que_aprendeu":
		return t.listLearned(ctx)
	case "esquecer":
		return t.forgetLast(ctx)
	case "avisar_quando":
		return t.say(ctx, "ainda_nao_aviso", nil, Card{Items: told(t.notices.Watches())})
	case "o_que_avisa":
		return t.say(ctx, "avisos_que_dou", nil, Card{Items: told(t.notices.Watches())})
	case "avisos_recentes":
		return t.recentNotices(ctx)
	case requestNormal:
		return t.acceptNotice(ctx)
	case "temperatura_servidor", "bateria_servidor":
		return t.serverMeasure(ctx, match.Request)
	case "o_que_sabe_de_mim":
		return t.aboutTheOwner(ctx)
	case "quem_e_voce":
		return t.say(ctx, "quem_eu_sou", map[string]string{"nome": name}, Card{})
	}
	return t.say(ctx, "o_que_sei_fazer", nil, Card{Items: t.know.abilities()})
}

func (t *turn) undoLast(ctx context.Context) error {
	found, err := t.store.Undoable(ctx, t.now.Add(-undoLife))
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return t.say(ctx, "nada_para_desfazer", nil, Card{})
	}
	return t.undo(ctx, found[0])
}

func (t *turn) remember(ctx context.Context, request string) error {
	for _, message := range t.previous {
		if message.Reason == "" {
			continue
		}
		if request == "por_que" {
			return t.say(ctx, "explicar_motivo", map[string]string{"motivo": message.Reason}, Card{})
		}
		if message.ReplyTo == nil {
			continue
		}
		replies, err := t.store.Replies(ctx, *message.ReplyTo)
		if err != nil {
			return err
		}
		if len(replies) > 0 {
			return t.say(ctx, "ultimo_pedido", map[string]string{"pedido": replies[0].Text}, Card{})
		}
	}
	return t.say(ctx, "sem_motivo", nil, Card{})
}

func (t *turn) accounts(ctx context.Context) error {
	t.service = accounts
	failures, err := t.store.CountEvents(ctx, accounts, "sign_in_failed", t.now.Add(-accountsWindow))
	if err != nil {
		return err
	}
	entries, err := t.store.CountEvents(ctx, accounts, "sign_in", t.now.Add(-accountsMemory))
	if err != nil {
		return err
	}
	switch {
	case failures.Total >= manyFailures:
		return t.say(ctx, "conta_suspeita", map[string]string{
			"quantidade": strconv.Itoa(failures.Total) + " tentativas", "quando": failures.Last.Format(time.RFC3339),
		}, Card{})
	case entries.Last != nil:
		return t.say(ctx, "conta_tranquila", map[string]string{"quando": entries.Last.Format(time.RFC3339)}, Card{})
	}
	return t.say(ctx, "sem_dados_ainda", map[string]string{"tempo": "um dia"}, Card{})
}

func (t *turn) listLearned(ctx context.Context) error {
	learned, err := t.Learned(ctx)
	if err != nil {
		return err
	}
	if len(learned) == 0 {
		return t.say(ctx, "nada_aprendido", nil, Card{})
	}
	var items []actions.Item
	for _, phrase := range learned {
		items = append(items, actions.Item{Title: phrase.Phrase, Detail: t.know.titleOf(phrase.Request)})
	}
	return t.say(ctx, "lista_aprendida", nil, Card{Items: items})
}

func (t *turn) forgetLast(ctx context.Context) error {
	learned, err := t.Learned(ctx)
	if err != nil {
		return err
	}
	if len(learned) == 0 {
		return t.say(ctx, "nada_aprendido", nil, Card{})
	}
	if _, err := t.Forget(ctx, learned[0].ID); err != nil {
		return err
	}
	return t.say(ctx, "esqueci", nil, Card{Items: []actions.Item{{Title: learned[0].Phrase, Detail: t.know.titleOf(learned[0].Request)}}})
}

func (k *knowledge) titleOf(request string) string {
	if found, isSkill := k.skills[request]; isSkill {
		return found.skill.Title
	}
	if question, topic := k.voice.Topic(request); topic {
		return capital(question)
	}
	return builtinTitles[request]
}

func (k *knowledge) abilities() []actions.Item {
	var items []actions.Item
	for _, request := range k.order {
		skill := k.skills[request].skill
		example := ""
		if len(skill.Phrases) > 0 {
			example = slotPattern.ReplaceAllString(skill.Phrases[0], "…")
		}
		items = append(items, actions.Item{Title: skill.Title, Detail: example})
	}
	return append(items, actions.Item{Title: builtinTitles["entradas_na_conta"], Detail: "quem entrou hoje"})
}

func (t *turn) readable(values map[string]string) map[string]string {
	ready := make(map[string]string, len(values))
	for name, value := range values {
		ready[name] = value
		if day, valid := when.ParseISO(value); valid {
			ready[name] = day.Describe(when.DayOf(t.now))
		} else if moment, err := time.Parse(time.RFC3339, value); err == nil {
			if name == "hora" {
				ready[name] = when.Hour(moment, t.now)
			} else {
				ready[name] = when.Moment(moment, t.now)
			}
		}
		ready[name] = strings.TrimSpace(ready[name])
	}
	return ready
}
