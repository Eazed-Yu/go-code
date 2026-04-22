package config

import "testing"

func TestValidate(t *testing.T) {
	cfg := &Config{
		Assistant: AssistantConfig{
			MaxHistory:     1,
			MaxToolRounds:  1,
			ToolTimeoutSec: 1,
			MaxOutputChars: 10,
		},
		DeepSeek: DeepSeekConfig{
			BaseURL:           "https://api.deepseek.com",
			APIKey:            "test-key",
			Model:             "deepseek-chat",
			RequestTimeoutSec: 10,
		},
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected valid config, got error: %v", err)
	}
}
