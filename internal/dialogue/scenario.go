// Package dialogue implements the order confirmation script without I/O.
package dialogue

import "strings"

type Intent string

const (
	Yes     Intent = "yes"
	No      Intent = "no"
	Unknown Intent = "unknown"
)

type Step struct {
	Text      string
	Intent    Intent
	clarified bool
}

func Start() Step         { return Step{Text: "Подтверждаете заказ?"} }
func (s Step) Done() bool { return s.Intent != "" }

func Parse(text string) Intent {
	switch strings.ToLower(strings.Trim(strings.TrimSpace(text), ".!?")) {
	case "да":
		return Yes
	case "нет":
		return No
	default:
		return Unknown
	}
}

func (s Step) Next(text string) Step { return s.Advance(Parse(text)) }

func (s Step) Advance(intent Intent) Step {
	if s.Done() {
		return s
	}
	switch intent {
	case Yes, No:
		return Step{Text: "Ответ принят", Intent: intent}
	default:
		if s.clarified {
			return Step{Text: "Не удалось уточнить ответ.", Intent: Unknown}
		}
		return Step{Text: "Уточните, пожалуйста, да или нет?", clarified: true}
	}
}
