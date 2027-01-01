package dialogue

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/AntonUpro/voice-ai-platform/internal/transcript"
)

// JSONProblem reports a position without quoting potentially sensitive values.
func JSONProblem(err error) *Problem {
	if e, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		message := "Ошибка синтаксиса JSON"
		if errors.Is(err, jsontext.ErrDuplicateName) {
			message = "Повторный ключ JSON"
		}
		return &Problem{Field: fmt.Sprintf("JSON %s (байт %d)", e.JSONPointer, e.ByteOffset+1), Message: message}
	}
	if e, ok := errors.AsType[*json.SemanticError](err); ok {
		message := "Неверный тип или формат поля JSON"
		if errors.Is(err, json.ErrUnknownName) {
			message = "Неизвестное поле JSON"
		}
		return &Problem{Field: "JSON" + string(e.JSONPointer), Message: message}
	}
	return &Problem{Field: "JSON", Message: "Ожидается объект JSON"}
}

// CompileDraft gates publication and preparation of new drafts. Legacy calls
// still use Compile because they may predate business results and declarations.
func CompileDraft(data []byte, defs []Variable) (*Template, []Problem, *Problem) {
	t, err := Compile(data)
	if err != nil {
		if p, ok := errors.AsType[*Problem](err); ok {
			return nil, nil, p
		}
		return nil, nil, JSONProblem(err)
	}
	if p := ValidateVariables(defs); p != nil {
		return nil, nil, p
	}
	declared := map[string]bool{agentName: true, organizationName: true}
	for _, v := range defs {
		declared[v.Name] = true
	}
	var warnings []Problem
	// Only literal fragments contribute to the minimum size. Bind checks
	// actual values and the separators between nonempty parts again at launch.
	literals := t.g
	literals.Nodes = maps.Clone(t.g.Nodes)
	for _, id := range slices.Sorted(maps.Keys(t.g.Nodes)) {
		n := t.g.Nodes[id]
		if n.Type == "finish" && n.Result == nil {
			return nil, nil, &Problem{id, "result", "Укажите код и название результата завершения"}
		}
		if n.Type == "question" && n.Transitions[silence] == "" {
			warnings = append(warnings, Problem{id, "transitions.silence", "Не задана обработка молчания"})
		}
		var text strings.Builder
		for _, part := range t.texts[id] {
			if part.variable != "" && !declared[part.variable] {
				return nil, nil, &Problem{id, part.variable, "Переменная не объявлена"}
			}
			text.WriteString(part.literal)
		}
		n.Text = text.String()
		if strings.TrimSpace(n.Text) == "" {
			n.Text = ""
		}
		literals.Nodes[id] = n
	}
	for _, id := range literals.replyStarts() {
		size := literals.replySize(id)
		if size > transcript.MaxTextBytes {
			return nil, nil, &Problem{id, replyTextField, replyTooLong()}
		}
		warnings = checkLength(warnings, id, size)
	}
	return t, warnings, nil
}

// Replies returns all prepared playbacks keyed by the first step of each
// chain. Different chains may converge on the same question or finish.
func (s *Scenario) Replies() (map[string]string, []Problem) {
	var warnings []Problem
	replies := map[string]string{}
	for _, id := range s.g.replyStarts() {
		var parts []string
		for n := s.g.Nodes[id]; ; n = s.g.Nodes[n.Next] {
			if n.Text != "" {
				parts = append(parts, n.Text)
			}
			if n.Type != "message" {
				break
			}
		}
		replies[id] = strings.Join(parts, " ")
		warnings = checkLength(warnings, id, len(replies[id]))
	}
	return replies, warnings
}

func checkLength(warnings []Problem, id string, size int) []Problem {
	if size >= transcript.MaxTextBytes/2 {
		return append(warnings, Problem{id, replyTextField, "Длинная реплика. Рассмотрите возможность сократить текст"})
	}
	return warnings
}
