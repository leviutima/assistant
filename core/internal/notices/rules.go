package notices

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	unusual       = "unusual."
	signIns       = "sign_in_failed"
	signInLimit   = 5
	signInWindow  = time.Hour
	charging      = "battery.charging"
	batteryLevel  = "battery.level"
	application   = "application.running"
	generalCalm   = "aviso_normal"
	generalNotice = "aviso_limite"
)

type Rule struct {
	Name      string
	Measure   string
	Title     string
	Watches   string
	Why       string
	Above     bool
	Limit     float64
	Step      float64
	Lasting   time.Duration
	Urgent    bool
	CanAccept bool
	Unplugged bool
	Raised    string
	Cleared   string
}

type habit struct {
	title  string
	least  float64
	margin float64
}

var rules = []Rule{
	{
		Name: "power", Measure: charging, Title: "Energia", Watches: "Servidor fora da tomada por 5 minutos", Why: "o servidor parou de carregar",
		Limit: 1, Lasting: 5 * time.Minute, Urgent: true, Raised: "aviso_tomada", Cleared: "aviso_tomada_voltou",
	},
	{
		Name: "battery", Measure: batteryLevel, Title: "Bateria", Watches: "Bateria abaixo de 30% fora da tomada", Why: "a bateria passou de 30% para baixo sem carregar",
		Limit: 30, Lasting: 2 * time.Minute, Urgent: true, Unplugged: true, Raised: "aviso_bateria", Cleared: generalCalm,
	},
	{
		Name: "heat", Measure: "temperature", Title: "Temperatura", Watches: "Temperatura acima de 85 °C por 10 minutos", Why: "a temperatura passou de 85 °C por mais de 10 minutos",
		Above: true, Limit: 85, Step: 3, Lasting: 10 * time.Minute, Urgent: true, Raised: generalNotice, Cleared: generalCalm,
	},
	{
		Name: "memory", Measure: "memory.used", Title: "Memória", Watches: "Memória acima de 90% por 10 minutos", Why: "a memória passou de 90% por mais de 10 minutos",
		Above: true, Limit: 90, Step: 3, Lasting: 10 * time.Minute, CanAccept: true, Raised: generalNotice, Cleared: generalCalm,
	},
	{
		Name: "disk", Measure: "disk.used", Title: "Disco", Watches: "Disco acima de 90% por 10 minutos", Why: "o disco passou de 90%",
		Above: true, Limit: 90, Step: 2, Lasting: 10 * time.Minute, CanAccept: true, Raised: generalNotice, Cleared: generalCalm,
	},
	{
		Name: "application", Measure: application, Title: "Aplicação", Watches: "Aplicação fora do ar por 5 minutos", Why: "a aplicação ficou fora do ar por mais de 5 minutos",
		Limit: 1, Lasting: 5 * time.Minute, Urgent: true, CanAccept: true, Raised: "aviso_aplicacao", Cleared: "aviso_aplicacao_voltou",
	},
	{
		Name: "backup", Measure: "backup.age", Title: "Backup", Watches: "Último backup com mais de 48 horas", Why: "o último backup tem mais de 48 horas",
		Above: true, Limit: 48, Step: 24, Lasting: 10 * time.Minute, CanAccept: true, Raised: "aviso_backup", Cleared: "aviso_backup_voltou",
	},
}

var habits = map[string]habit{
	"cpu.used":    {title: "Processador", least: 30, margin: 10},
	"memory.used": {title: "Memória", least: 15, margin: 5},
	"disk.used":   {title: "Disco", least: 5, margin: 2},
	"temperature": {title: "Temperatura", least: 12, margin: 3},
}

func habitRule(measure string, normal Normal) Rule {
	found := habits[measure]
	return Rule{
		Name: unusual + measure, Measure: measure, Title: found.title,
		Why:   fmt.Sprintf("isso ficou bem acima do que costuma ser nesse horário, que é %s", written(measure, normal.Value)),
		Above: true, Limit: normal.Value + math.Max(found.least, normal.Tolerance), Step: found.margin, Lasting: 10 * time.Minute,
		CanAccept: true, Raised: "aviso_diferente", Cleared: generalCalm,
	}
}

func signInRule() Rule {
	return Rule{
		Name: signIns, Title: "Entradas na conta", Watches: "5 senhas erradas em uma hora",
		Why: "foram 5 ou mais senhas erradas em uma hora", Urgent: true, Raised: "aviso_senha",
	}
}

func ruleNamed(name string) Rule {
	for _, rule := range rules {
		if rule.Name == name {
			return rule
		}
	}
	if measure, found := strings.CutPrefix(name, unusual); found {
		return habitRule(measure, Normal{})
	}
	return signInRule()
}

func (r Rule) broken(value float64) bool {
	if r.Above {
		return value > r.Limit
	}
	return value < r.Limit
}

func (r Rule) worse(value, than float64) bool {
	if r.Above {
		return value > than
	}
	return value < than
}

func (r Rule) accepting(level float64) (Rule, bool) {
	if !r.CanAccept || r.Measure == application {
		return r, !r.CanAccept
	}
	r.Limit = math.Max(r.Limit, level+r.Step)
	return r, true
}

func written(measure string, value float64) string {
	switch measure {
	case "temperature":
		return fmt.Sprintf("%.0f °C", value)
	case "backup.age":
		return fmt.Sprintf("%.0f horas", value)
	}
	return fmt.Sprintf("%.0f%%", value)
}

func nameOf(label string) string {
	application, part, found := strings.Cut(label, "/")
	if !found || part == "" {
		return application
	}
	return application + " (" + part + ")"
}

func lasted(duration time.Duration) string {
	minutes := int(math.Round(duration.Minutes()))
	hours, days := minutes/60, minutes/(24*60)
	switch {
	case minutes < 2:
		return "um minuto"
	case minutes < 60:
		return fmt.Sprintf("%d minutos", minutes)
	case hours == 1:
		return "uma hora"
	case hours < 48:
		return fmt.Sprintf("%d horas", hours)
	}
	return fmt.Sprintf("%d dias", days)
}
