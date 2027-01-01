package dialogue

import (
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

const (
	agentName        = "agent_name"
	organizationName = "organization_name"
)

var (
	number = regexp.MustCompile(`^[+-]?[0-9]+([.,][0-9]+)?$`)
	money  = regexp.MustCompile(`^[+-]?[0-9]+([.,][0-9]{1,2})?$`)
)

func ValidateVariables(defs []Variable) *Problem {
	if len(defs) > 100 {
		return &Problem{Message: "Допускается до 100 переменных"}
	}
	seen := map[string]bool{agentName: true, organizationName: true}
	for _, v := range defs {
		if !variableName.MatchString(v.Name) || seen[v.Name] {
			return &Problem{Field: v.Name, Message: "Недопустимое или занятое имя переменной"}
		}
		seen[v.Name] = true
		switch v.Type {
		case "text", "number", "rubles", "date", "time":
		default:
			return &Problem{Field: v.Name, Message: "Неизвестный тип переменной"}
		}
		if strings.ContainsRune(v.Description, 0) || strings.ContainsRune(v.Example, 0) || strings.ContainsRune(v.DefaultValue, 0) {
			return &Problem{Field: v.Name, Message: "Недопустимый символ"}
		}
	}
	return nil
}

func (v Variable) valid(raw string) bool {
	switch v.Type {
	case "number":
		return number.MatchString(raw)
	case "rubles":
		return money.MatchString(raw)
	case "date", "time":
		layout := time.DateOnly
		if v.Type == "time" {
			layout = "15:04"
		}
		parsed, err := time.Parse(layout, raw)
		return err == nil && parsed.Format(layout) == raw
	default:
		return !strings.ContainsRune(raw, 0)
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
	for _, v := range defs {
		raw := input[v.Name]
		if strings.TrimSpace(raw) == "" {
			if v.Required {
				return nil, &Problem{steps[v.Name], v.Name, "Заполните обязательное поле"}
			}
			raw = v.DefaultValue
		}
		if raw != "" {
			if !v.valid(raw) {
				return nil, &Problem{steps[v.Name], v.Name, "Значение не соответствует типу"}
			}
			if v.Type == "rubles" {
				raw = rubles(raw)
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
