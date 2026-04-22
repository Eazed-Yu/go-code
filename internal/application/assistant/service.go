package assistant

import (
	"context"
	"fmt"

	"github.com/eazed/go-code/internal/config"
	"github.com/eazed/go-code/internal/domain/chat"
)

type Client interface {
	Chat(ctx context.Context, req chat.Request, temperature float64, maxTokens int) (chat.Response, error)
}

type Service struct {
	client Client
	cfg    config.AssistantConfig
}

func NewService(client Client, cfg config.AssistantConfig) *Service {
	return &Service{
		client: client,
		cfg:    cfg,
	}
}

func (s *Service) Chat(ctx context.Context, req chat.Request) (chat.Response, error) {
	if err := req.Validate(); err != nil {
		return chat.Response{}, err
	}

	if req.SystemPrompt == "" {
		req.SystemPrompt = s.cfg.SystemPrompt
	}

	if s.cfg.MaxHistory > 0 && len(req.Messages) > s.cfg.MaxHistory {
		req.Messages = req.Messages[len(req.Messages)-s.cfg.MaxHistory:]
	}

	resp, err := s.client.Chat(ctx, req, s.cfg.Temperature, s.cfg.MaxTokens)
	if err != nil {
		return chat.Response{}, fmt.Errorf("assistant chat failed: %w", err)
	}
	return resp, nil
}
