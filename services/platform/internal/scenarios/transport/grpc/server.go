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
	"google.golang.org/protobuf/types/known/timestamppb"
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
	var reason app.Incompatibility
	switch {
	case errors.Is(err, app.ErrScenarioLimit):
		return status.Error(codes.ResourceExhausted, app.ErrScenarioLimit.Error())
	case errors.As(err, &reason):
		return status.Error(codes.FailedPrecondition, reason.Error())
	case errors.Is(err, identity.ErrUnauthorized):
		return status.Error(codes.Unauthenticated, "authentication required")
	case errors.Is(err, identity.ErrForbidden):
		return status.Error(codes.PermissionDenied, "insufficient permissions")
	case errors.Is(err, app.ErrState):
		return status.Error(codes.FailedPrecondition, app.ErrState.Error())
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
	status := "draft"
	if a.Version > 0 {
		status = "published"
	}
	if a.Archived {
		status = "archived"
	}
	return &pb.Scenario{Id: a.ID, AgentCount: a.AgentCount, Title: a.Title, TemplateId: a.TemplateID, Mode: a.Mode, Revision: a.Revision, Version: a.Version, Status: status}
}

func variableMessages(variables []dialogue.Variable) *pb.ScenarioVariables {
	out := &pb.ScenarioVariables{}
	for _, v := range variables {
		out.Items = append(out.Items, &pb.ScenarioVariable{Name: v.Name, Description: v.Description, Type: v.Type, Required: v.Required, Example: v.Example, DefaultValue: v.DefaultValue})
	}
	return out
}

func version(v *app.Version) *pb.ScenarioVersion {
	out := &pb.ScenarioVersion{Number: v.Number, Mode: v.Mode, Language: v.Language, GraphId: v.GraphID, Source: string(v.Graph),
		Variables: variableMessages(v.Variables), Results: map[string]*pb.ScenarioResult{}, Author: v.Author, PublishedAt: timestamppb.New(v.PublishedAt), Comment: v.Comment}
	for id, r := range v.Results {
		out.Results[id] = &pb.ScenarioResult{Code: r.Code, Name: r.Name}
	}
	return out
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
	out.UpdatedAt, out.UpdatedBy = timestamppb.New(a.UpdatedAt), a.UpdatedBy
	_, warnings, problem := a.Validate()
	out.Validation = &pb.ScenarioValidation{CanPublish: problem == nil, Warnings: diagnostics(warnings)}
	if problem != nil {
		out.Validation.Error = diagnostic(*problem)
	}
	out.Variables = variableMessages(a.Variables)
	if a.Published != nil {
		out.Published = version(a.Published)
		changed := a.HasUnpublishedChanges()
		out.HasUnpublishedChanges = &changed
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
	var snapshot *app.Snapshot
	if v := r.Snapshot; v != nil {
		snapshot = &app.Snapshot{Source: v.Source, Edit: draftEdit(v.Mode, v.Texts, v.Results, v.Variables)}
	}
	a, err := one(s.Service.Duplicate(ctx, token(ctx), r.OrganizationId, r.ScenarioId, r.Title, snapshot))
	return &pb.DuplicateScenarioResponse{Scenario: a}, err
}

func (s *Server) SaveScenarioSource(ctx context.Context, r *pb.SaveScenarioSourceRequest) (*pb.SaveScenarioSourceResponse, error) {
	draft, confirm, err := s.Service.SaveSource(ctx, token(ctx), r.OrganizationId, app.SourceEdit{
		ID: r.ScenarioId, ExpectedRevision: r.ExpectedRevision, Source: r.Source, Confirm: r.ConfirmCustom, Title: r.Title, Variables: variableDefinitions(r.Variables),
	})
	if confirm {
		return &pb.SaveScenarioSourceResponse{RequiresConfirmation: true}, nil
	}
	a, err := one(draft, err)
	return &pb.SaveScenarioSourceResponse{Scenario: a}, err
}

func (s *Server) PublishScenario(ctx context.Context, r *pb.PublishScenarioRequest) (*pb.PublishScenarioResponse, error) {
	a, err := one(s.Service.Publish(ctx, token(ctx), r.OrganizationId, r.ScenarioId, r.ExpectedRevision, r.Comment))
	return &pb.PublishScenarioResponse{Scenario: a}, err
}

func (s *Server) ListScenarios(ctx context.Context, r *pb.ListScenariosRequest) (*pb.ListScenariosResponse, error) {
	list, err := s.Service.List(ctx, token(ctx), r.OrganizationId, r.Archived)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListScenariosResponse{}
	if list.CanCreate && !r.Archived {
		out.Templates = []*pb.ScenarioTemplate{{Id: domain.OrderTemplate, Title: "Подтверждение заказа"}}
	}
	for _, item := range list.Scenarios {
		row := summary(item)
		if item.Version > 0 && item.Revision > 0 {
			row.HasUnpublishedChanges = &item.Changed
		}
		out.Scenarios = append(out.Scenarios, row)
	}
	return out, nil
}

func (s *Server) GetScenario(ctx context.Context, r *pb.GetScenarioRequest) (*pb.GetScenarioResponse, error) {
	a, err := one(s.Service.Get(ctx, token(ctx), r.OrganizationId, r.ScenarioId))
	return &pb.GetScenarioResponse{Scenario: a}, err
}

func draftEdit(mode string, texts *pb.ScenarioTexts, results map[string]*pb.ScenarioResult, variables *pb.ScenarioVariables) app.Edit {
	edit := app.Edit{Mode: mode}
	if t := texts; t != nil {
		edit.Texts = &domain.Texts{Greeting: t.Greeting, Question: t.Question, Clarification: t.Clarification, Agreement: t.Agreement, Refusal: t.Refusal, Undecided: t.Undecided}
	}
	edit.Results = make(map[string]dialogue.Result, len(results))
	for id, r := range results {
		edit.Results[id] = dialogue.Result{Code: r.GetCode(), Name: r.GetName()}
	}
	edit.Variables = variableDefinitions(variables)
	return edit
}

func variableDefinitions(variables *pb.ScenarioVariables) []dialogue.Variable {
	var items []dialogue.Variable
	if variables != nil {
		items = make([]dialogue.Variable, len(variables.Items))
		for i, v := range variables.Items {
			items[i] = dialogue.Variable{Name: v.GetName(), Description: v.GetDescription(), Type: v.GetType(), Required: v.GetRequired(), Example: v.GetExample(), DefaultValue: v.GetDefaultValue()}
		}
	}
	return items
}

func (s *Server) UpdateScenario(ctx context.Context, r *pb.UpdateScenarioRequest) (*pb.UpdateScenarioResponse, error) {
	edit := draftEdit(r.Mode, r.Texts, r.Results, r.Variables)
	edit.ID, edit.Title, edit.ExpectedRevision = r.ScenarioId, r.Title, r.ExpectedRevision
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

func (s *Server) GetScenarioVersion(ctx context.Context, r *pb.GetScenarioVersionRequest) (*pb.GetScenarioVersionResponse, error) {
	v, err := s.Service.Version(ctx, token(ctx), r.OrganizationId, r.ScenarioId, r.Number)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.GetScenarioVersionResponse{Version: version(&v)}, nil
}

func (s *Server) RestoreScenarioVersion(ctx context.Context, r *pb.RestoreScenarioVersionRequest) (*pb.RestoreScenarioVersionResponse, error) {
	draft, err := s.Service.Restore(ctx, token(ctx), r.OrganizationId, r.ScenarioId, r.Number, r.ExpectedRevision)
	out, err := one(draft, err)
	return &pb.RestoreScenarioVersionResponse{Scenario: out}, err
}

func (s *Server) SetScenarioArchived(ctx context.Context, r *pb.SetScenarioArchivedRequest) (*pb.SetScenarioArchivedResponse, error) {
	if r.Archived == nil {
		return nil, rpcError(app.ErrInvalid)
	}
	if err := s.Service.SetArchived(ctx, token(ctx), r.OrganizationId, r.ScenarioId, *r.Archived); err != nil {
		return nil, rpcError(err)
	}
	return &pb.SetScenarioArchivedResponse{}, nil
}

func (s *Server) DeleteScenario(ctx context.Context, r *pb.DeleteScenarioRequest) (*pb.DeleteScenarioResponse, error) {
	if err := s.Service.Delete(ctx, token(ctx), r.OrganizationId, r.ScenarioId, r.ExpectedRevision); err != nil {
		return nil, rpcError(err)
	}
	return &pb.DeleteScenarioResponse{}, nil
}

func (s *Server) ListScenarioLinks(ctx context.Context, r *pb.ListScenarioLinksRequest) (*pb.ListScenarioLinksResponse, error) {
	links, err := s.Service.ListLinks(ctx, token(ctx), r.OrganizationId, r.AgentId, r.ScenarioId)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListScenarioLinksResponse{}
	for _, l := range links {
		out.Links = append(out.Links, &pb.ScenarioLink{AgentId: l.AgentID, ScenarioId: l.ScenarioID, AgentTitle: l.AgentTitle, ScenarioTitle: l.ScenarioTitle, Connected: l.Connected, IsDefault: l.Default, Incompatibility: l.Incompatibility})
	}
	return out, nil
}

func (s *Server) ChangeScenarioLink(ctx context.Context, r *pb.ChangeScenarioLinkRequest) (*pb.ChangeScenarioLinkResponse, error) {
	if err := s.Service.ChangeLink(ctx, token(ctx), r.OrganizationId, r.AgentId, r.ScenarioId, r.Action); err != nil {
		return nil, rpcError(err)
	}
	return &pb.ChangeScenarioLinkResponse{}, nil
}

func (s Server) ListLaunchOptions(ctx context.Context, r *pb.ListLaunchOptionsRequest) (*pb.ListLaunchOptionsResponse, error) {
	list, err := s.Service.ListLaunchOptions(ctx, token(ctx), r.OrganizationId, r.AgentId, r.ScenarioId)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListLaunchOptionsResponse{CanTestDrafts: list.CanTestDrafts}
	for _, p := range list.Options {
		out.Options = append(out.Options, &pb.LaunchOption{AgentId: p.AgentID, ScenarioId: p.ScenarioID, AgentTitle: p.AgentTitle, ScenarioTitle: p.ScenarioTitle, AgentVersion: p.AgentVersion, ScenarioVersion: p.ScenarioVersion, IsDefault: p.Default})
	}
	return out, nil
}

func (s Server) CheckLaunch(ctx context.Context, r *pb.CheckLaunchRequest) (*pb.CheckLaunchResponse, error) {
	snapshot, err := s.Service.PrepareLaunch(ctx, token(ctx), r.OrganizationId, app.Selection{AgentID: r.AgentId, ScenarioID: r.ScenarioId, AgentVersion: r.AgentVersion, ScenarioVersion: r.ScenarioVersion, TestOnly: r.TestOnly})
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.CheckLaunchResponse{Mode: snapshot.Scenario.Mode, Language: snapshot.Scenario.Language, AgentRevision: snapshot.AgentRevision, ScenarioRevision: snapshot.ScenarioRevision,
		Variables: variableMessages(snapshot.Scenario.Variables)}, nil
}

func simulation(s app.SimulationState) *pb.Simulation {
	out := &pb.Simulation{Id: s.ID, Text: s.Text, Outcome: s.Outcome, Intent: s.Intent, Position: s.Position, ModelFailed: s.ModelFailed}
	if r := s.Result; r != nil {
		out.Result = &pb.ScenarioResult{Code: r.Code, Name: r.Name}
	}
	if d := s.Debug; d != nil {
		out.Debug = &pb.SimulationDebug{
			CurrentStep: d.CurrentStep, Intent: d.Intent, DecisionSource: d.Source, DurationMs: d.DurationMs,
		}
		for _, step := range d.Path {
			out.Debug.Path = append(out.Debug.Path, &pb.SimulationDebugStep{
				Position: step.Position, FromStep: step.From, Step: step.Step, Outcome: step.Outcome,
				Intent: step.Intent, DecisionSource: step.Source, Errors: step.Errors, DurationMs: step.DurationMs,
			})
		}
		for _, next := range d.NextSteps {
			out.Debug.NextSteps = append(out.Debug.NextSteps, &pb.SimulationDebugNext{Intent: next.Intent, Step: next.Step})
		}
		for _, variable := range d.Variables {
			out.Debug.Variables = append(out.Debug.Variables, &pb.SimulationDebugVariable{Name: variable.Name, Value: variable.Value})
		}
		for _, issue := range d.Errors {
			out.Debug.Errors = append(out.Debug.Errors, &pb.SimulationDebugIssue{
				Position: issue.Position, Code: issue.Code, Message: issue.Message,
			})
		}
	}
	return out
}

func (s Server) StartSimulation(ctx context.Context, r *pb.StartSimulationRequest) (*pb.StartSimulationResponse, error) {
	state, problem, err := s.Service.StartSimulation(ctx, token(ctx), r.OrganizationId, app.Selection{AgentID: r.AgentId, ScenarioID: r.ScenarioId, AgentVersion: r.AgentVersion, ScenarioVersion: r.ScenarioVersion, TestOnly: r.TestOnly}, r.Values)
	if err != nil {
		return nil, rpcError(err)
	}
	if problem != nil {
		return &pb.StartSimulationResponse{Problem: diagnostic(*problem)}, nil
	}
	return &pb.StartSimulationResponse{Simulation: simulation(state)}, nil
}

func (s Server) SendSimulationEvent(ctx context.Context, r *pb.SendSimulationEventRequest) (*pb.SendSimulationEventResponse, error) {
	state, err := s.Service.SendSimulationEvent(ctx, token(ctx), r.OrganizationId, r.SimulationId, app.SimulationEvent{Kind: r.Kind, Text: r.Text, ID: r.EventId, Position: r.ExpectedPosition})
	if errors.Is(err, app.ErrEventConflict) {
		conflict, detailErr := status.New(codes.Aborted, app.ErrEventConflict.Error()).WithDetails(simulation(state))
		if detailErr != nil {
			return nil, rpcError(detailErr)
		}
		return nil, conflict.Err()
	}
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.SendSimulationEventResponse{Simulation: simulation(state)}, nil
}

func (s Server) StopSimulation(ctx context.Context, r *pb.StopSimulationRequest) (*pb.StopSimulationResponse, error) {
	if err := s.Service.StopSimulation(ctx, token(ctx), r.OrganizationId, r.SimulationId); err != nil {
		return nil, rpcError(err)
	}
	return &pb.StopSimulationResponse{}, nil
}
