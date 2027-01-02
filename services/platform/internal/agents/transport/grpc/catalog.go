package grpc

import (
	"context"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
)

func parameter(r *domain.Range) *pb.ParameterRange {
	if r == nil {
		return nil
	}
	return &pb.ParameterRange{Min: r.Min, Max: r.Max}
}

func (s *Server) GetModelCatalog(ctx context.Context, r *pb.GetModelCatalogRequest) (*pb.GetModelCatalogResponse, error) {
	models, err := s.Service.Catalog(ctx, token(ctx), r.OrganizationId)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.GetModelCatalogResponse{}
	for _, m := range models {
		model := &pb.AgentModel{Id: m.ID, Kind: string(m.Kind),
			Language: m.Language, Unit: m.Unit, Streaming: m.Streaming, UnavailableReason: m.UnavailableReason,
			SpeedPercent: parameter(m.SpeedPercent), PitchSemitones: parameter(m.PitchSemitones)}
		for _, v := range m.Voices {
			model.Voices = append(model.Voices, &pb.ModelVoice{Id: v.ID, Name: v.Name, HasSample: len(v.WAV) > 0})
		}
		out.Models = append(out.Models, model)
	}
	return out, nil
}

func speech(s *pb.AgentSpeech) *domain.Speech {
	if s == nil {
		return nil
	}
	return &domain.Speech{Language: s.Language, ASR: s.Asr, TTS: s.Tts, LLM: s.Llm, Voice: s.Voice, SpeedPercent: s.SpeedPercent, PitchSemitones: s.PitchSemitones}
}

func speechMessage(s *domain.Speech) *pb.AgentSpeech {
	if s == nil {
		return nil
	}
	return &pb.AgentSpeech{Language: s.Language, Asr: s.ASR, Tts: s.TTS, Llm: s.LLM, Voice: s.Voice, SpeedPercent: s.SpeedPercent, PitchSemitones: s.PitchSemitones}
}

func (s *Server) GetVoiceSample(ctx context.Context, r *pb.GetVoiceSampleRequest) (*pb.GetVoiceSampleResponse, error) {
	wav, err := s.Service.VoiceSample(ctx, token(ctx), r.OrganizationId, r.Tts, r.Voice)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.GetVoiceSampleResponse{Wav: wav}, nil
}

func (s *Server) PreviewVoice(ctx context.Context, r *pb.PreviewVoiceRequest) (*pb.PreviewVoiceResponse, error) {
	wav, err := s.Service.PreviewVoice(ctx, token(ctx), r.OrganizationId, speech(r.Speech), r.Text, r.RequestId)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.PreviewVoiceResponse{Wav: wav}, nil
}
