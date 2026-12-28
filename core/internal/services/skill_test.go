package services

import "testing"

func TestChecksTheSkillsOfAService(t *testing.T) {
	good := func() Registration {
		return Registration{Title: "Casa", Skills: []Skill{{
			Name: "task.create", Title: "Criar tarefa", Request: "criar_tarefa", Risk: RiskUndo, Phrases: []string{"anota {titulo}"},
			Parameters: []Parameter{{Name: "titulo", Title: "o nome", Kind: KindText, Required: true}},
		}}, Answers: map[string][]string{"tarefa_criada": {"Anotei."}}}
	}
	if err := good().Check(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Registration){
		"request":   func(r *Registration) { r.Skills[0].Request = "Criar Tarefa" },
		"risk":      func(r *Registration) { r.Skills[0].Risk = "none" },
		"question":  func(r *Registration) { r.Skills[0].Asks = "Posso?" },
		"kind":      func(r *Registration) { r.Skills[0].Parameters[0].Kind = "number" },
		"phrase":    func(r *Registration) { r.Skills[0].Phrases = []string{""} },
		"repeated":  func(r *Registration) { r.Skills = append(r.Skills, r.Skills[0]) },
		"situation": func(r *Registration) { r.Answers["Tarefa criada"] = []string{"Anotei."} },
	} {
		registration := good()
		change(&registration)
		if registration.Check() == nil {
			t.Errorf("accepted a wrong %s", name)
		}
	}
}

func TestAnActionWithoutRiskNeedsConfirmation(t *testing.T) {
	for risk, needs := range map[string]bool{"": true, RiskConfirm: true, RiskUndo: false, RiskRead: false} {
		if (Skill{Risk: risk}).NeedsConfirmation() != needs {
			t.Errorf("risk %q", risk)
		}
	}
}
