package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	roles "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/domain"
)

// store keeps drafts per organization, so another organization sees none of them.
type store struct {
	limitErr    error
	tokens      int
	snapshot    application.LaunchSnapshot
	simulations map[string]application.Simulation
	pairs       []application.Link
	action      string
	drafts      map[string]map[string]application.Draft
	// versions are keyed by scenario, which is unique across organizations here.
	versions    map[string][]application.Version
	publishFail error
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
	if strings.HasPrefix(org, "operator") {
		role = roles.Operator
	}
	return fn(role, view{s, org})
}

func (v view) ListPublished(context.Context) ([]application.Summary, error) { return nil, nil }
func (v view) List(context.Context, bool) ([]application.Summary, error)    { return nil, nil }
func (v view) AgentName(context.Context, string) (string, error)            { return "", nil }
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

// PublishWithAudit stores nothing when it fails, like a rolled back transaction.
func (v view) PublishWithAudit(_ context.Context, d application.Draft, c application.Configuration, comment string) (application.Draft, error) {
	if v.store.publishFail != nil {
		return d, v.store.publishFail
	}
	n := int32(len(v.store.versions[d.ID])) + 1
	version := application.Version{Configuration: c, Number: n, GraphID: fmt.Sprintf("scenario-%s-v%d", d.ID, n), Comment: comment}
	v.store.versions[d.ID] = append(v.store.versions[d.ID], version)
	d.Published, d.Version = &version, n
	return v.save(d), nil
}

func (s *store) Service() application.Service { return application.Service{Repository: s} }

func newStore() *store {
	return &store{drafts: map[string]map[string]application.Draft{}, versions: map[string][]application.Version{}}
}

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

	dup, err := s.Duplicate(ctx, "", "org", orig.ID, "Копия", nil)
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

	if _, err := s.Duplicate(ctx, "", "other", orig.ID, "Чужая", nil); err != application.ErrNotFound {
		t.Fatal("copy from another organization:", err)
	}
	if _, err := s.Duplicate(ctx, "", "viewer", orig.ID, "x", nil); err == nil {
		t.Fatal("viewer duplicated a scenario")
	}
	if _, err := s.Duplicate(ctx, "", "org", orig.ID, " ", nil); err != application.ErrInvalid {
		t.Fatal("empty title accepted:", err)
	}
}

func TestDraftValidationAndPreview(t *testing.T) {
	ctx, s := t.Context(), newStore().Service()
	for _, tc := range []struct{ source, field, message string }{
		{`{"nodes":{"x":{"text":"секрет\u0000"}}}`, "/nodes/x/text", "нулевой"},
		{`{"nodes":{`, "байт", "синтаксиса"},
		{`{"nodes":{"x":1,"x":2}}`, "/nodes/x", "Повторный"},
		{`{"start_node":"x","nodes":{"x":{"type":"finish","text":"секрет"}}}`, "result", "результата"},
		{`{"start_node":"x","nodes":{"x":{"type":"finish","text":42}}}`, "/nodes/x/text", "тип"},
		{"", "", ""},
	} {
		d, err := s.Create(ctx, "", "org", application.CustomTemplate, "Тест", tc.source)
		if err != nil {
			t.Fatal(err)
		}
		template, warnings, p := d.Validate()
		preview, err := s.Preview(ctx, "", "org", application.PreviewInput{ScenarioID: d.ID, ExpectedRevision: 1})
		if err != nil {
			t.Fatal(err)
		}
		if tc.source == "" {
			if p != nil || template == nil || len(warnings) != 2 || preview.Problem != nil || preview.Replies["greeting"] != "Здравствуйте! Вам удобно говорить?" {
				t.Fatal(warnings, p, preview)
			}
		} else if template != nil || p == nil || !strings.Contains(p.Field, tc.field) || !strings.Contains(p.Message, tc.message) || strings.Contains(p.Error(), "секрет") || preview.Problem == nil || *preview.Problem != *p || preview.Replies != nil {
			t.Fatal(p, preview)
		}
	}
}

func TestFormModeAndIncompleteDraft(t *testing.T) {
	ctx, s := t.Context(), newStore().Service()
	d, err := s.Create(ctx, "", "org", domain.OrderTemplate, "Тест", "")
	if err != nil {
		t.Fatal(err)
	}
	texts := domain.Order().Texts()
	for _, mode := range []string{"hybrid", "scripted"} {
		texts.Question = "{{missing}}"
		d, err = s.Update(ctx, "", "org", application.Edit{ID: d.ID, Title: d.Title, ExpectedRevision: d.Revision, Mode: mode, Texts: &texts})
		if err != nil {
			t.Fatal(err)
		}
		form, ok := d.Form()
		template, _, p := d.Validate()
		if !ok || form.Mode != mode || template != nil || p == nil || p.Step != "question" || p.Field != "missing" {
			t.Fatal(form.Mode, p)
		}
	}
}

func TestInvalidDeclarationCanBeRepaired(t *testing.T) {
	ctx, s := t.Context(), newStore().Service()
	d, err := s.Create(ctx, "", "org", application.CustomTemplate, "Тест", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "agent_name", "order_id"} {
		d, err = s.Update(ctx, "", "org", application.Edit{ID: d.ID, Title: d.Title, ExpectedRevision: d.Revision, Variables: []dialogue.Variable{{Name: name, Type: "text"}}})
		if err != nil {
			t.Fatal(err)
		}
		template, _, p := d.Validate()
		if (template != nil) != (name == "order_id") || (p == nil) != (name == "order_id") {
			t.Fatal(p)
		}
	}
}

func TestPreparedDraftWarningsAndSafeErrors(t *testing.T) {
	ctx, s := t.Context(), newStore().Service()
	d, err := s.Create(ctx, "", "org", domain.OrderTemplate, "Тест", "")
	if err != nil {
		t.Fatal(err)
	}
	texts := domain.Order().Texts()
	texts.Greeting, texts.Question = "{{x}}", "Я!"
	d, err = s.Update(ctx, "", "org", application.Edit{ID: d.ID, ExpectedRevision: 1, Title: d.Title, Texts: &texts, Variables: []dialogue.Variable{{Name: "x", Type: "text"}}})
	if err != nil {
		t.Fatal(err)
	}
	preview := func(value string) application.Preview {
		t.Helper()
		out, err := s.Preview(ctx, "", "org", application.PreviewInput{ScenarioID: d.ID, ExpectedRevision: 2, Values: map[string]string{"x": value}})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	x := "секрет" + strings.Repeat("Я", 4088)
	if out := preview(x); out.Problem != nil || len(out.Replies["question"]) != 8192 || len(out.Warnings) != 1 || out.Warnings[0].Step != "greeting" {
		t.Fatal(out.Problem, out.Warnings)
	}
	for _, value := range []string{x + "!", "секрет\x00"} {
		out := preview(value)
		if out.Problem == nil || out.Replies != nil || strings.Contains(out.Problem.Error(), "секрет") {
			t.Fatal("unsafe preview")
		}
	}
}

func TestRejectModeWithNullBeforeSaving(t *testing.T) {
	ctx, s := t.Context(), newStore().Service()
	d, err := s.Create(ctx, "", "org", domain.OrderTemplate, "Тест", "")
	if err != nil {
		t.Fatal(err)
	}
	texts := domain.Order().Texts()
	_, err = s.Update(ctx, "", "org", application.Edit{ID: d.ID, Title: d.Title, ExpectedRevision: d.Revision, Mode: "hybrid\x00", Texts: &texts})
	if err != application.ErrInvalid {
		t.Fatal(err)
	}
}

func TestPublishFixesTheConfigurationAndKeepsOlderVersions(t *testing.T) {
	ctx, st := t.Context(), newStore()
	s := st.Service()
	d, err := s.Create(ctx, "", "org", domain.OrderTemplate, "Заказы", "")
	if err != nil {
		t.Fatal(err)
	}
	if !d.HasUnpublishedChanges() || d.Published != nil {
		t.Fatal("a new draft has nothing published")
	}
	first, err := s.Publish(ctx, "", "org", d.ID, 1, "  Первый выпуск ")
	if err != nil || first.Published == nil || first.Published.Number != 1 || first.Published.Comment != "Первый выпуск" || first.HasUnpublishedChanges() {
		t.Fatal(first.Published, err)
	}
	v1 := st.versions[d.ID][0]
	if v1.Mode != "scripted" || v1.Language != "ru" || !strings.Contains(v1.GraphID, d.ID) || string(v1.Graph) != string(d.Graph) ||
		v1.Results["refusal"].Code == "" || len(v1.Results) != 3 || v1.Variables == nil {
		t.Fatalf("configuration is incomplete: %+v", v1)
	}

	// A repeated confirmation finds nothing new.
	again, err := s.Publish(ctx, "", "org", d.ID, 1, "Ещё раз")
	if err != nil || again.Published.Number != 1 || len(st.versions[d.ID]) != 1 {
		t.Fatal("repeat created a version:", err)
	}
	// Renaming needs no release.
	texts := domain.Order().Texts()
	renamed, err := s.Update(ctx, "", "org", application.Edit{ID: d.ID, Title: "Другое имя", ExpectedRevision: 1, Texts: &texts})
	if err != nil || renamed.HasUnpublishedChanges() {
		t.Fatal("title must not count as a change:", err)
	}
}

func TestPublishNeedsTheReviewedRevisionAndKeepsV1(t *testing.T) {
	ctx, st := t.Context(), newStore()
	s := st.Service()
	d, _ := s.Create(ctx, "", "org", domain.OrderTemplate, "Заказы", "")
	if _, err := s.Publish(ctx, "", "org", d.ID, 1, ""); err != nil {
		t.Fatal(err)
	}
	before := st.versions[d.ID][0]
	texts := domain.Order().Texts()
	texts.Greeting = "Новое приветствие"
	edited, err := s.Update(ctx, "", "org", application.Edit{ID: d.ID, Title: d.Title, ExpectedRevision: 1, Mode: "hybrid", Texts: &texts, Variables: []dialogue.Variable{{Name: "order_id", Type: "text"}}})
	if err != nil || !edited.HasUnpublishedChanges() {
		t.Fatal(edited.HasUnpublishedChanges(), err)
	}
	if _, err := s.Publish(ctx, "", "org", d.ID, 1, ""); err != application.ErrConflict {
		t.Fatal("publication of an unreviewed revision:", err)
	}
	if len(st.versions[d.ID]) != 1 {
		t.Fatal("conflict created a version")
	}
	second, err := s.Publish(ctx, "", "org", d.ID, 2, "")
	if err != nil || second.Published.Number != 2 || second.Published.Mode != "hybrid" || len(second.Published.Variables) != 1 {
		t.Fatal(second.Published, err)
	}
	after := st.versions[d.ID]
	if len(after) != 2 || after[0].GraphID == after[1].GraphID || after[0].Mode != before.Mode ||
		string(after[0].Graph) != string(before.Graph) || len(after[0].Variables) != len(before.Variables) {
		t.Fatal("v1 changed or shares a graph with v2")
	}
}

func TestPublishIsBlockedByErrorsButNotWarnings(t *testing.T) {
	ctx, st := t.Context(), newStore()
	s := st.Service()
	for name, source := range map[string]string{
		"unfinished text":        `{"start_node": "a", "nodes": {`,
		"unknown step":           `{"start_node":"x","nodes":{"x":{"type":"message","text":"a","next":"none"}}}`,
		"finish without result":  `{"start_node":"x","nodes":{"x":{"type":"finish","text":"a"}}}`,
		"undeclared placeholder": `{"start_node":"x","nodes":{"x":{"type":"finish","text":"{{id}}","result":{"code":"c","name":"n"}}}}`,
	} {
		d, err := s.Create(ctx, "", "org", application.CustomTemplate, name, source)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Publish(ctx, "", "org", d.ID, 1, ""); err != application.ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
		if len(st.versions[d.ID]) != 0 || st.drafts["org"][d.ID].Published != nil {
			t.Errorf("%s: a blocked draft was published", name)
		}
	}
	// The minimal example has no silence branch: a warning, not an error.
	d, _ := s.Create(ctx, "", "org", application.CustomTemplate, "Предупреждения", "")
	if _, warnings, p := d.Validate(); p != nil || len(warnings) == 0 {
		t.Fatal(warnings, p)
	}
	if out, err := s.Publish(ctx, "", "org", d.ID, 1, ""); err != nil || out.Published == nil {
		t.Fatal("warnings blocked publication:", err)
	}
	for _, comment := range []string{"a\x00b", strings.Repeat("я", domain.MaxPublicationComment+1)} {
		d, _ := s.Create(ctx, "", "org", application.CustomTemplate, "Комментарий", "")
		if _, err := s.Publish(ctx, "", "org", d.ID, 1, comment); err != application.ErrInvalid {
			t.Errorf("comment accepted: %v", err)
		}
	}
	long := strings.Repeat("я", domain.MaxPublicationComment)
	d, _ = s.Create(ctx, "", "org", application.CustomTemplate, "Граница", "")
	if _, err := s.Publish(ctx, "", "org", d.ID, 1, long); err != nil {
		t.Fatal("comment at the limit rejected:", err)
	}
}

func TestPublishPermissionsAndIsolation(t *testing.T) {
	ctx, st := t.Context(), newStore()
	s := st.Service()
	d, _ := s.Create(ctx, "", "org", domain.OrderTemplate, "Заказы", "")
	for _, org := range []string{"viewer", "operator"} {
		st.drafts[org] = map[string]application.Draft{d.ID: d}
		if _, err := s.Publish(ctx, "", org, d.ID, 1, ""); !errors.Is(err, identity.ErrForbidden) {
			t.Errorf("%s published: %v", org, err)
		}
	}
	if _, err := s.Publish(ctx, "", "other", d.ID, 1, ""); err != application.ErrNotFound {
		t.Fatal("another organization published:", err)
	}
	if _, err := s.Publish(ctx, "", "org", "not-an-id", 1, ""); err != application.ErrNotFound {
		t.Fatal(err)
	}
	if len(st.versions[d.ID]) != 0 {
		t.Fatal("a denied request created a version")
	}
}

func TestFailedPublicationLeavesNoVersion(t *testing.T) {
	ctx, st := t.Context(), newStore()
	s := st.Service()
	d, _ := s.Create(ctx, "", "org", domain.OrderTemplate, "Заказы", "")
	st.publishFail = errors.New("storage failed")
	if _, err := s.Publish(ctx, "", "org", d.ID, 1, ""); err != st.publishFail {
		t.Fatal(err)
	}
	if got := st.drafts["org"][d.ID]; got.Published != nil || got.Version != 0 || len(st.versions[d.ID]) != 0 {
		t.Fatal("failed publication left state behind")
	}
}

func TestUnpublishedChangesIgnoreKeyOrderAndSpacing(t *testing.T) {
	ctx, st := t.Context(), newStore()
	s := st.Service()
	d, _ := s.Create(ctx, "", "org", domain.OrderTemplate, "Заказы", "")
	published, err := s.Publish(ctx, "", "org", d.ID, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	// PostgreSQL returns a stored graph with its own key order and spacing.
	var graph map[string]any
	if err := json.Unmarshal(published.Published.Graph, &graph); err != nil {
		t.Fatal(err)
	}
	spaced, _ := json.MarshalIndent(graph, "", "   ")
	published.Published.Graph = spaced
	if published.HasUnpublishedChanges() {
		t.Fatal("formatting of the stored graph counts as a change")
	}
	graph["mode"] = "hybrid"
	published.Graph, _ = json.Marshal(graph)
	if !published.HasUnpublishedChanges() {
		t.Fatal("a changed mode was not noticed")
	}
}

func (v view) Version(ctx context.Context, id string, n int32) (application.Version, error) {
	versions := v.store.versions[id]
	if _, err := v.Get(ctx, id); err != nil || n < 1 || int(n) > len(versions) {
		return application.Version{}, application.ErrNotFound
	}
	return versions[n-1], nil
}

func (v view) RestoreWithAudit(ctx context.Context, d application.Draft, _ int32) (application.Draft, error) {
	return v.Update(ctx, d)
}

func TestRestoreReplacesUnfinishedSource(t *testing.T) {
	ctx, s := t.Context(), newStore().Service()
	d, err := s.Create(ctx, "", "org", domain.OrderTemplate, "Заказы", "")
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.Publish(ctx, "", "org", d.ID, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	broken, _, err := s.SaveSource(ctx, "", "org", application.SourceEdit{ID: d.ID, ExpectedRevision: 1, Source: "{"})
	if err != nil || broken.Source == nil {
		t.Fatal(broken, err)
	}
	restored, err := s.Restore(ctx, "", "org", d.ID, 1, broken.Revision)
	if err != nil || restored.Source != nil || restored.HasUnpublishedChanges() || string(restored.Graph) != string(first.Graph) {
		t.Fatal(restored, err)
	}
}

func (v view) SetArchivedWithAudit(_ context.Context, id string, archived bool) error {
	d := v.store.drafts[v.org][id]
	d.Archived = archived
	v.save(d)
	return nil
}
func (v view) DeleteWithAudit(_ context.Context, id string) error {
	delete(v.store.drafts[v.org], id)
	return nil
}

func TestArchivePreservesUnpublishedSourceAndBlocksPreview(t *testing.T) {
	ctx, s := t.Context(), newStore().Service()
	draft, err := s.Create(ctx, "", "org", domain.OrderTemplate, "Заказы", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetArchived(ctx, "", "org", draft.ID, true); err != application.ErrState {
		t.Fatal("archived unpublished draft", err)
	}
	if _, err := s.Publish(ctx, "", "org", draft.ID, 1, ""); err != nil {
		t.Fatal(err)
	}
	edited, _, err := s.SaveSource(ctx, "", "org", application.SourceEdit{ID: draft.ID, ExpectedRevision: 1, Source: "{"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetArchived(ctx, "", "org", draft.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Preview(ctx, "", "org", application.PreviewInput{ScenarioID: draft.ID, ExpectedRevision: edited.Revision}); err != application.ErrState {
		t.Fatal("preview of archived scenario", err)
	}
	if _, err := s.Restore(ctx, "", "org", draft.ID, 1, edited.Revision); err != application.ErrState {
		t.Fatal("replaced archived draft", err)
	}
	if err := s.SetArchived(ctx, "", "org", draft.ID, false); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, "", "org", draft.ID)
	if err != nil || got.Archived || got.Version != 1 || got.Revision != edited.Revision || got.Source == nil || *got.Source != "{" || !got.HasUnpublishedChanges() {
		t.Fatal("lost unpublished source", err)
	}
}

func (v view) Pairs(context.Context, string, string) ([]application.Link, error) {
	return v.store.pairs, nil
}
func (v view) ChangeLinkWithAudit(_ context.Context, _ application.Link, action string) error {
	v.store.action = action
	return nil
}

func TestLinkCompatibilityBeforeAndDuringConnect(t *testing.T) {
	const agent = "11111111-1111-4111-8111-111111111111"
	const scenario = "22222222-2222-4222-8222-222222222222"
	speech := &agents.Speech{Language: "ru", ASR: "asr", TTS: "tts", Voice: "voice", LLM: "private"}
	db := &store{pairs: []application.Link{{AgentID: agent, ScenarioID: scenario, Speech: speech, Mode: "hybrid"}}}
	svc := db.Service()
	svc.Models = agents.Catalog{
		{ID: "asr", Kind: agents.ASR, Language: "ru"},
		{ID: "tts", Kind: agents.TTS, Language: "ru", Voices: []agents.Voice{{ID: "voice"}}},
		{ID: "private", Kind: agents.LLM, Language: "ru", Organizations: []string{"other"}},
	}
	check := func(want string) {
		t.Helper()
		db.action = ""
		links, err := svc.ListLinks(t.Context(), "", "org", agent, "")
		if err != nil || len(links) != 1 || !strings.Contains(links[0].Incompatibility, want) {
			t.Fatal(links, err)
		}
		err = svc.ChangeLink(t.Context(), "", "org", agent, scenario, "connect")
		if want == "" {
			if err != nil || db.action != "connect" || links[0].Incompatibility != "" {
				t.Fatal(links, err)
			}
		} else if err != application.Incompatibility(links[0].Incompatibility) || db.action != "" {
			t.Fatal("unexpected write or mismatch", err)
		}
	}
	check("Hybrid")
	db.pairs[0].Mode = "scripted"
	check("")
	speech.Language = "en"
	check("Язык")
	speech.Language = "ru"
	speech.ASR = "missing"
	check("распознавания")
	speech.Voice = "missing"
	check("синтеза")
	db.pairs[0].Connected = true
	if err := svc.ChangeLink(t.Context(), "", "org", agent, scenario, "disconnect"); err != nil || db.action != "disconnect" {
		t.Fatal("cannot disconnect incompatible pair", err)
	}
}

func (v view) LaunchOptions(context.Context, string, string, bool) ([]application.LaunchOption, error) {
	return nil, nil
}
func (v view) LoadLaunch(context.Context, application.Selection, bool) (application.LaunchSnapshot, error) {
	return v.store.snapshot, nil
}

func TestPrepareLaunch(t *testing.T) {
	db := newStore()
	svc := db.Service()
	svc.Models = agents.Catalog{
		{ID: "asr", Kind: agents.ASR, Language: "ru"},
		{ID: "tts", Kind: agents.TTS, Language: "ru", Voices: []agents.Voice{{ID: "voice"}}},
		{ID: "llm", Kind: agents.LLM, Language: "ru", UnavailableReason: "Плановые работы"},
		{ID: "other", Kind: agents.LLM, Language: "ru"},
	}
	q := application.Selection{AgentID: "11111111-1111-4111-8111-111111111111", ScenarioID: "22222222-2222-4222-8222-222222222222", AgentVersion: 1, ScenarioVersion: 2}
	db.snapshot.Scenario.Language = "ru"
	db.snapshot.Scenario.Mode = "scripted"
	db.snapshot.Agent.Speech = &agents.Speech{Language: "ru", ASR: "asr", TTS: "tts", Voice: "voice", LLM: "llm"}
	check := func(org, want string) {
		t.Helper()
		out, err := svc.PrepareLaunch(t.Context(), "", org, q)
		if want == "" {
			if err != nil || out.Agent.Speech.LLM != "llm" {
				t.Fatal(out, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), want) || out.Agent.Speech != nil {
			t.Fatal(out, err)
		}
	}
	check("viewer", "")
	db.snapshot.Scenario.Mode = "hybrid"
	check("operator", "Плановые работы")
	db.snapshot.Scenario.Language = "en"
	check("operator", "Язык")
	q.AgentVersion = 0
	check("operator", application.ErrInvalid.Error())
	q.TestOnly = true
	check("viewer", identity.ErrForbidden.Error())
}
