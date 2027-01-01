package grpc

import (
	"context"
	"errors"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedScenarioServiceServer
	Service app.Service
}

func token(ctx context.Context) string {
	values := metadata.ValueFromIncomingContext(ctx, "session-token")
	if len(values) != 1 {
		return ""
	}
	return values[0]
}

func rpcError(err error) error {
	switch {
	case errors.Is(err, identity.ErrUnauthorized):
		return status.Error(codes.Unauthenticated, "authentication required")
	case errors.Is(err, identity.ErrForbidden):
		return status.Error(codes.PermissionDenied, "insufficient permissions")
	case errors.Is(err, app.ErrConflict):
		return status.Error(codes.Aborted, app.ErrConflict.Error())
	case errors.Is(err, identity.ErrOrganizationNotFound), errors.Is(err, app.ErrNotFound):
		return status.Error(codes.NotFound, "scenario or organization not found")
	case errors.Is(err, app.ErrInvalid):
		return status.Error(codes.InvalidArgument, app.ErrInvalid.Error())
	default:
		return status.Error(codes.Internal, "scenario operation failed")
	}
}

func summary(a app.Summary) *pb.Scenario {
	return &pb.Scenario{Id: a.ID, Title: a.Title, TemplateId: a.TemplateID, Mode: a.Mode, Revision: a.Revision, Status: "draft"}
}

func diagnostic(p dialogue.Problem) *pb.ScenarioDiagnostic {
	return &pb.ScenarioDiagnostic{Step: p.Step, Field: p.Field, Message: p.Message}
}

func diagnostics(problems []dialogue.Problem) []*pb.ScenarioDiagnostic {
	out := make([]*pb.ScenarioDiagnostic, len(problems))
	for i, p := range problems {
		out[i] = diagnostic(p)
	}
	return out
}

func scenario(a app.Draft) (*pb.Scenario, error) {
	out := summary(a.Summary)
	_, warnings, problem := a.Validate()
	out.Validation = &pb.ScenarioValidation{CanPublish: problem == nil, Warnings: diagnostics(warnings)}
	if problem != nil {
		out.Validation.Error = diagnostic(*problem)
	}
	out.Variables = &pb.ScenarioVariables{}
	for _, v := range a.Variables {
		out.Variables.Items = append(out.Variables.Items, &pb.ScenarioVariable{Name: v.Name, Description: v.Description, Type: v.Type, Required: v.Required, Example: v.Example, DefaultValue: v.DefaultValue})
	}
	out.Results = make(map[string]*pb.ScenarioResult)
	text, err := a.Text()
	if err != nil {
		return nil, err
	}
	out.Source, out.SourceInvalid = text, a.Source != nil
	if form, ok := a.Form(); ok {
		out.FormAvailable = true
		for id, node := range form.Nodes {
			if node.Type == "finish" && node.Result != nil {
				out.Results[id] = &pb.ScenarioResult{Code: node.Result.Code, Name: node.Result.Name}
			}
		}
		t := form.Texts()
		out.Texts = &pb.ScenarioTexts{Greeting: t.Greeting, Question: t.Question, Clarification: t.Clarification, Agreement: t.Agreement, Refusal: t.Refusal, Undecided: t.Undecided}
	}
	return out, nil
}

// one answers with a single scenario, whichever operation produced it.
func one(a app.Draft, err error) (*pb.Scenario, error) {
	if err != nil {
		return nil, rpcError(err)
	}
	out, err := scenario(a)
	if err != nil {
		return nil, rpcError(err)
	}
	return out, nil
}

func (s *Server) CreateScenario(ctx context.Context, r *pb.CreateScenarioRequest) (*pb.CreateScenarioResponse, error) {
	a, err := one(s.Service.Create(ctx, token(ctx), r.OrganizationId, r.TemplateId, r.Title, r.Source))
	return &pb.CreateScenarioResponse{Scenario: a}, err
}

func (s *Server) DuplicateScenario(ctx context.Context, r *pb.DuplicateScenarioRequest) (*pb.DuplicateScenarioResponse, error) {
	a, err := one(s.Service.Duplicate(ctx, token(ctx), r.OrganizationId, r.ScenarioId, r.Title))
	return &pb.DuplicateScenarioResponse{Scenario: a}, err
}

func (s *Server) SaveScenarioSource(ctx context.Context, r *pb.SaveScenarioSourceRequest) (*pb.SaveScenarioSourceResponse, error) {
	draft, confirm, err := s.Service.SaveSource(ctx, token(ctx), r.OrganizationId, app.SourceEdit{
		ID: r.ScenarioId, ExpectedRevision: r.ExpectedRevision, Source: r.Source, Confirm: r.ConfirmCustom,
	})
	if confirm {
		return &pb.SaveScenarioSourceResponse{RequiresConfirmation: true}, nil
	}
	a, err := one(draft, err)
	return &pb.SaveScenarioSourceResponse{Scenario: a}, err
}

func (s *Server) ListScenarios(ctx context.Context, r *pb.ListScenariosRequest) (*pb.ListScenariosResponse, error) {
	list, err := s.Service.List(ctx, token(ctx), r.OrganizationId)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListScenariosResponse{}
	if list.CanCreate {
		out.Templates = []*pb.ScenarioTemplate{{Id: domain.OrderTemplate, Title: "Подтверждение заказа"}}
	}
	for _, item := range list.Scenarios {
		out.Scenarios = append(out.Scenarios, summary(item))
	}
	return out, nil
}

func (s *Server) GetScenario(ctx context.Context, r *pb.GetScenarioRequest) (*pb.GetScenarioResponse, error) {
	a, err := one(s.Service.Get(ctx, token(ctx), r.OrganizationId, r.ScenarioId))
	return &pb.GetScenarioResponse{Scenario: a}, err
}

func (s *Server) UpdateScenario(ctx context.Context, r *pb.UpdateScenarioRequest) (*pb.UpdateScenarioResponse, error) {
	edit := app.Edit{Mode: r.Mode, ID: r.ScenarioId, Title: r.Title, ExpectedRevision: r.ExpectedRevision}
	if t := r.Texts; t != nil {
		edit.Texts = &domain.Texts{Greeting: t.Greeting, Question: t.Question, Clarification: t.Clarification, Agreement: t.Agreement, Refusal: t.Refusal, Undecided: t.Undecided}
	}
	edit.Results = make(map[string]dialogue.Result, len(r.Results))
	for id, r := range r.Results {
		edit.Results[id] = dialogue.Result{Code: r.GetCode(), Name: r.GetName()}
	}
	if r.Variables != nil {
		edit.Variables = make([]dialogue.Variable, len(r.Variables.Items))
		for i, v := range r.Variables.Items {
			edit.Variables[i] = dialogue.Variable{Name: v.GetName(), Description: v.GetDescription(), Type: v.GetType(), Required: v.GetRequired(), Example: v.GetExample(), DefaultValue: v.GetDefaultValue()}
		}
	}
	a, err := one(s.Service.Update(ctx, token(ctx), r.OrganizationId, edit))
	return &pb.UpdateScenarioResponse{Scenario: a}, err
}

func (s *Server) PreviewScenario(ctx context.Context, r *pb.PreviewScenarioRequest) (*pb.PreviewScenarioResponse, error) {
	preview, err := s.Service.Preview(ctx, token(ctx), r.OrganizationId, app.PreviewInput{
		ScenarioID: r.ScenarioId, AgentID: r.AgentId, ExpectedRevision: r.ExpectedRevision, Values: r.Values,
	})
	if err != nil {
		return nil, rpcError(err)
	}
	if p := preview.Problem; p != nil {
		return &pb.PreviewScenarioResponse{Step: p.Step, Field: p.Field, Problem: p.Message}, nil
	}
	return &pb.PreviewScenarioResponse{Replies: preview.Replies, Warnings: diagnostics(preview.Warnings)}, nil
}
