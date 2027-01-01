package dialogue

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Variable struct {
	Name, Description, Type string
	Required                bool
	Example, DefaultValue   string
}

type SystemValues struct{ Agent, Organization string }
type Problem struct{ Step, Field, Message string }

func (p *Problem) Error() string {
	return fmt.Sprintf("node %q: %s %q", p.Step, p.Message, p.Field)
}

const (
	agentName        = "agent_name"
	organizationName = "organization_name"
)

var (
	number = regexp.MustCompile(`^[+-]?[0-9]+([.,][0-9]+)?$`)
	money  = regexp.MustCompile(`^[+-]?[0-9]+([.,][0-9]{1,2})?$`)
)

const MaxVariables = 100

func (v Variable) ContainsNull() bool {
	for _, value := range []string{v.Name, v.Description, v.Type, v.Example, v.DefaultValue} {
		if strings.ContainsRune(value, 0) {
			return true
		}
	}
	return false
}

func ValidateVariables(defs []Variable) *Problem {
	if len(defs) > MaxVariables {
		return &Problem{Field: "variables", Message: "Допускается до 100 переменных"}
	}
	seen := map[string]bool{agentName: true, organizationName: true}
	for i, v := range defs {
		if !variableName.MatchString(v.Name) || seen[v.Name] {
			return &Problem{Field: fmt.Sprintf("variables[%d].name", i), Message: "Недопустимое или занятое имя переменной"}
		}
		seen[v.Name] = true
		if prepareValue[v.Type] == nil {
			return &Problem{Field: v.Name, Message: "Неизвестный тип переменной"}
		}
		if v.ContainsNull() {
			return &Problem{Field: v.Name, Message: "Недопустимый символ"}
		}
	}
	return nil
}

var prepareValue = map[string]func(string) (string, bool){
	"text":   func(raw string) (string, bool) { return raw, !strings.ContainsRune(raw, 0) },
	"number": func(raw string) (string, bool) { return raw, number.MatchString(raw) },
	"rubles": func(raw string) (string, bool) {
		if !money.MatchString(raw) {
			return "", false
		}
		return rubles(raw), true
	},
	"date": temporal(time.DateOnly),
	"time": temporal("15:04"),
}

func temporal(layout string) func(string) (string, bool) {
	return func(raw string) (string, bool) {
		parsed, err := time.Parse(layout, raw)
		return raw, err == nil && parsed.Format(layout) == raw
	}
}

// Prepare validates every declared input before the first step. Examples are
// supplied explicitly by the caller and never substitute for missing input.
func (t *Template) Prepare(defs []Variable, input map[string]string, system SystemValues) (*Scenario, *Problem) {
	if p := ValidateVariables(defs); p != nil {
		return nil, p
	}
	steps := map[string]string{}
	for id, parts := range t.texts {
		for _, part := range parts {
			if name := part.variable; name != "" && (steps[name] == "" || id < steps[name]) {
				steps[name] = id
			}
		}
	}
	values := map[string]string{agentName: system.Agent, organizationName: system.Organization}
	for _, name := range []string{agentName, organizationName} {
		if steps[name] != "" && strings.TrimSpace(values[name]) == "" {
			return nil, &Problem{steps[name], name, "Заполните системное значение в настройках"}
		}
	}
	for _, v := range defs {
		raw := input[v.Name]
		if strings.TrimSpace(raw) == "" {
			if v.Required {
				return nil, &Problem{steps[v.Name], v.Name, "Заполните обязательное поле"}
			}
			raw = v.DefaultValue
		}
		if raw != "" {
			var ok bool
			raw, ok = prepareValue[v.Type](raw)
			if !ok {
				return nil, &Problem{steps[v.Name], v.Name, "Значение не соответствует типу"}
			}
		}
		values[v.Name] = raw
	}
	return t.bind(values, true)
}

func rubles(raw string) string {
	whole, frac, _ := strings.Cut(strings.Replace(raw, ",", ".", 1), ".")
	coins, _ := strconv.Atoi((frac + "00")[:2])
	result := whole + " " + unit(whole, "рубль", "рубля", "рублей")
	if coins != 0 {
		result += " " + strconv.Itoa(coins) + " " + unit(strconv.Itoa(coins), "копейка", "копейки", "копеек")
	}
	return result
}

func unit(digits, one, few, many string) string {
	if len(digits) > 1 && digits[len(digits)-2] == '1' {
		return many
	}
	switch digits[len(digits)-1] {
	case '1':
		return one
	case '2', '3', '4':
		return few
	default:
		return many
	}
}
