package application_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	roles "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/domain"
)

// store keeps drafts per organization, so another organization sees none of them.
type store struct {
	drafts map[string]map[string]application.Draft
}

type view struct {
	store *store
	org   string
}

func (s *store) WithOrganization(_ context.Context, _, org string, _ bool, fn func(roles.Role, application.Drafts) error) error {
	role := roles.Admin
	if strings.HasPrefix(org, "viewer") {
		role = roles.Viewer
	}
	return fn(role, view{s, org})
}

func (v view) List(context.Context) ([]application.Summary, error) { return nil, nil }
func (v view) AgentName(context.Context, string) (string, error)   { return "", nil }
func (v view) Get(_ context.Context, id string) (application.Draft, error) {
	if d, ok := v.store.drafts[v.org][id]; ok {
		return d, nil
	}
	return application.Draft{}, application.ErrNotFound
}

func (v view) CreateWithAudit(_ context.Context, d application.Draft) (application.Draft, error) {
	d.ID, d.Revision = fmt.Sprintf("11111111-1111-4111-8111-%012d", len(v.store.drafts[v.org])+1), 1
	return v.save(d), nil
}

func (v view) Update(_ context.Context, d application.Draft) (application.Draft, error) {
	d.Revision++
	return v.save(d), nil
}

func (v view) save(d application.Draft) application.Draft {
	// Mirror the NOT NULL columns of scenario_drafts.
	if d.Editor == nil || d.Variables == nil || d.Graph == nil {
		panic("draft violates a NOT NULL column")
	}
	if v.store.drafts[v.org] == nil {
		v.store.drafts[v.org] = map[string]application.Draft{}
	}
	v.store.drafts[v.org][d.ID] = d
	return d
}

func (s *store) Service() application.Service { return application.Service{Repository: s} }

func newStore() *store { return &store{map[string]map[string]application.Draft{}} }

func TestCreateFromScratchImportAndBrokenText(t *testing.T) {
	ctx, s := context.Background(), newStore().Service()
	scratch, err := s.Create(ctx, "", "org", application.CustomTemplate, "С нуля", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dialogue.Compile(scratch.Graph); err != nil {
		t.Fatal("minimal example does not run:", err)
	}
	if _, ok := scratch.Form(); ok {
		t.Fatal("custom graph must not open the order form")
	}

	imported, err := s.Create(ctx, "", "org", application.CustomTemplate, "Импорт", `{"editor":{"x":1},"start_node":"a","nodes":{}}`)
	if err != nil || imported.Source != nil || !strings.Contains(string(imported.Editor), `"x"`) || strings.Contains(string(imported.Graph), "editor") {
		t.Fatal(imported, err)
	}

	const broken = `{"start_node": "a", "nodes": {`
	half, err := s.Create(ctx, "", "org", application.CustomTemplate, "Черновик", broken)
	if err != nil || half.Source == nil || *half.Source != broken {
		t.Fatal(half, err)
	}
	if text, _ := half.Text(); text != broken {
		t.Fatal("broken text changed:", text)
	}
	if p, err := s.Preview(ctx, "", "org", application.PreviewInput{ScenarioID: half.ID, ExpectedRevision: 1}); err != nil || p.Problem == nil || p.Replies != nil {
		t.Fatal("broken draft must not run", p, err)
	}

	for _, bad := range []struct{ template, source string }{
		{domain.OrderTemplate, "{}"}, {"other", ""}, {application.CustomTemplate, "a\x00b"},
		{application.CustomTemplate, strings.Repeat(" ", domain.MaxSource+1)},
	} {
		if _, err := s.Create(ctx, "", "org", bad.template, "x", bad.source); err != application.ErrInvalid {
			t.Errorf("%q accepted: %v", bad.template, err)
		}
	}
}

func TestFormAndJSONRoundTrip(t *testing.T) {
	ctx, s := context.Background(), newStore().Service()
	d, err := s.Create(ctx, "", "org", domain.OrderTemplate, "Заказы", "")
	if err != nil {
		t.Fatal(err)
	}
	text, err := d.Text()
	if err != nil {
		t.Fatal(err)
	}
	saved, confirm, err := s.SaveSource(ctx, "", "org", application.SourceEdit{ID: d.ID, ExpectedRevision: 1, Source: text})
	if err != nil || confirm {
		t.Fatal(confirm, err)
	}
	form, ok := saved.Form()
	if !ok || form.Texts() != domain.Order().Texts() {
		t.Fatal("form data changed by the JSON round trip")
	}
	back, _ := saved.Text()
	if back != text {
		t.Fatalf("text changed:\n%s\n%s", text, back)
	}
	// The dialogue validator never sees editor metadata.
	withMeta, _, err := s.SaveSource(ctx, "", "org", application.SourceEdit{ID: d.ID, ExpectedRevision: 2, Source: strings.Replace(text, "{", `{"editor":{"pan":[1,2]},`, 1)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dialogue.Compile(withMeta.Graph); err != nil {
		t.Fatal(err)
	}
	if _, ok := withMeta.Form(); !ok || !strings.Contains(string(withMeta.Editor), "pan") {
		t.Fatal("metadata broke the form or was lost")
	}
}

func TestIncompatibleChangeNeedsConfirmation(t *testing.T) {
	ctx, st := context.Background(), newStore()
	s := st.Service()
	d, _ := s.Create(ctx, "", "org", domain.OrderTemplate, "Заказы", "")
	text, _ := d.Text()
	custom := strings.Replace(text, `"undecided": {`, `"extra": {"type": "finish", "text": "x"}, "undecided": {`, 1)

	_, confirm, err := s.SaveSource(ctx, "", "org", application.SourceEdit{ID: d.ID, ExpectedRevision: 1, Source: custom})
	if err != nil || !confirm {
		t.Fatal("warning expected", confirm, err)
	}
	if kept := st.drafts["org"][d.ID]; kept.Revision != 1 || string(kept.Graph) != string(d.Graph) {
		t.Fatal("cancel must keep the previous graph")
	}

	saved, confirm, err := s.SaveSource(ctx, "", "org", application.SourceEdit{ID: d.ID, ExpectedRevision: 1, Source: custom, Confirm: true})
	if err != nil || confirm || !strings.Contains(string(saved.Graph), `"extra"`) {
		t.Fatal(confirm, err)
	}
	if _, ok := saved.Form(); ok {
		t.Fatal("form must be closed for the custom graph")
	}

	// The form cannot edit a custom graph, but title and variables still save.
	texts := domain.Order().Texts()
	if _, err := s.Update(ctx, "", "org", application.Edit{ID: d.ID, Title: "Новое", ExpectedRevision: 2, Texts: &texts}); err != application.ErrInvalid {
		t.Fatal("texts accepted for a custom graph:", err)
	}
	if u, err := s.Update(ctx, "", "org", application.Edit{ID: d.ID, Title: "Новое", ExpectedRevision: 2, Variables: []dialogue.Variable{}}); err != nil || u.Title != "Новое" || !strings.Contains(string(u.Graph), `"extra"`) {
		t.Fatal(u, err)
	}
}

func TestUnfinishedJSONKeepsLastGraphAndReturnsToTheForm(t *testing.T) {
	ctx, st := context.Background(), newStore()
	s := st.Service()
	d, _ := s.Create(ctx, "", "org", domain.OrderTemplate, "Заказы", "")
	text, _ := d.Text()

	half, confirm, err := s.SaveSource(ctx, "", "org", application.SourceEdit{ID: d.ID, ExpectedRevision: 1, Source: text[:len(text)/2]})
	if err != nil || confirm || half.Source == nil {
		t.Fatal(half.Source, confirm, err)
	}
	if _, ok := half.Form(); ok {
		t.Fatal("form must wait for a repaired text")
	}
	if reread, _ := s.Get(ctx, "", "org", d.ID); reread.Source == nil || *reread.Source != text[:len(text)/2] {
		t.Fatal("syntax error text was not kept")
	}
	fixed, _, err := s.SaveSource(ctx, "", "org", application.SourceEdit{ID: d.ID, ExpectedRevision: 2, Source: text})
	if err != nil || fixed.Source != nil {
		t.Fatal(err)
	}
	if form, ok := fixed.Form(); !ok || form.Texts() != domain.Order().Texts() {
		t.Fatal("repaired text lost the form data")
	}
	if _, _, err := s.SaveSource(ctx, "", "org", application.SourceEdit{ID: d.ID, ExpectedRevision: 2, Source: text}); err != application.ErrConflict {
		t.Fatal("stale revision accepted:", err)
	}
}

func TestDuplicateIsIndependentAndStaysInTheOrganization(t *testing.T) {
	ctx, st := context.Background(), newStore()
	s := st.Service()
	orig, _ := s.Create(ctx, "", "org", domain.OrderTemplate, "Заказы", "")
	if _, err := s.Update(ctx, "", "org", application.Edit{ID: orig.ID, Title: "Заказы", ExpectedRevision: 1, Texts: &domain.Texts{Greeting: "Привет", Question: "Да?"}, Variables: []dialogue.Variable{{Name: "order_id", Type: "text"}}}); err != nil {
		t.Fatal(err)
	}
	orig = st.drafts["org"][orig.ID]

	dup, err := s.Duplicate(ctx, "", "org", orig.ID, "Копия")
	if err != nil {
		t.Fatal(err)
	}
	if dup.ID == orig.ID || dup.Revision != 1 || dup.Title != "Копия" || string(dup.Graph) != string(orig.Graph) || len(dup.Variables) != 1 || dup.TemplateID != orig.TemplateID {
		t.Fatal("copy differs from the original", dup)
	}

	texts := domain.Order().Texts()
	texts.Greeting = "Другая формулировка"
	if _, err := s.Update(ctx, "", "org", application.Edit{ID: dup.ID, Title: "Копия", ExpectedRevision: 1, Texts: &texts}); err != nil {
		t.Fatal(err)
	}
	if got := st.drafts["org"][orig.ID]; string(got.Graph) != string(orig.Graph) || got.Revision != orig.Revision {
		t.Fatal("editing the copy changed the original")
	}

	if _, err := s.Duplicate(ctx, "", "other", orig.ID, "Чужая"); err != application.ErrNotFound {
		t.Fatal("copy from another organization:", err)
	}
	if _, err := s.Duplicate(ctx, "", "viewer", orig.ID, "x"); err == nil {
		t.Fatal("viewer duplicated a scenario")
	}
	if _, err := s.Duplicate(ctx, "", "org", orig.ID, " "); err != application.ErrInvalid {
		t.Fatal("empty title accepted:", err)
	}
}
