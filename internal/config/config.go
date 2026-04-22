package config

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	App       AppConfig       `mapstructure:"app"`
	Log       LogConfig       `mapstructure:"log"`
	Assistant AssistantConfig `mapstructure:"assistant"`
	DeepSeek  DeepSeekConfig  `mapstructure:"deepseek"`
}

type AppConfig struct {
	Name string `mapstructure:"name"`
	Env  string `mapstructure:"env"`
}

type LogConfig struct {
	Level string `mapstructure:"level"`
}

type AssistantConfig struct {
	SystemPrompt   string  `mapstructure:"system_prompt"`
	MaxHistory     int     `mapstructure:"max_history"`
	Temperature    float64 `mapstructure:"temperature"`
	MaxTokens      int     `mapstructure:"max_tokens"`
	MaxToolRounds  int     `mapstructure:"max_tool_rounds"`
	ToolTimeoutSec int     `mapstructure:"tool_timeout_sec"`
	MaxOutputChars int     `mapstructure:"max_output_chars"`
}

type DeepSeekConfig struct {
	BaseURL           string `mapstructure:"base_url"`
	APIKey            string `mapstructure:"api_key"`
	Model             string `mapstructure:"model"`
	RequestTimeoutSec int    `mapstructure:"request_timeout_sec"`
}

func Load(configPath string) (*Config, error) {
	v := viper.New()
	v.SetConfigType("yaml")
	v.SetEnvPrefix("GOCODE")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	setDefaults(v)

	if configPath != "" {
		v.SetConfigFile(configPath)
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("read config %q: %w", configPath, err)
		}
	} else {
		v.SetConfigName(".go-code")
		v.AddConfigPath(".")
		v.AddConfigPath("$HOME")
		if err := v.ReadInConfig(); err != nil {
			var notFound viper.ConfigFileNotFoundError
			if !errors.As(err, &notFound) {
				return nil, fmt.Errorf("read default config: %w", err)
			}
		}
	}

	cfg := &Config{}
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (c *Config) Validate() error {
	if c.DeepSeek.APIKey == "" || strings.Contains(c.DeepSeek.APIKey, "replace-with") {
		return errors.New("deepseek.api_key is required")
	}
	if c.DeepSeek.Model == "" {
		return errors.New("deepseek.model is required")
	}
	if c.DeepSeek.BaseURL == "" {
		return errors.New("deepseek.base_url is required")
	}
	if c.DeepSeek.RequestTimeoutSec <= 0 {
		return errors.New("deepseek.request_timeout_sec must be > 0")
	}
	if c.Assistant.MaxHistory <= 0 {
		return errors.New("assistant.max_history must be > 0")
	}
	if c.Assistant.MaxToolRounds <= 0 {
		return errors.New("assistant.max_tool_rounds must be > 0")
	}
	if c.Assistant.ToolTimeoutSec <= 0 {
		return errors.New("assistant.tool_timeout_sec must be > 0")
	}
	if c.Assistant.MaxOutputChars <= 0 {
		return errors.New("assistant.max_output_chars must be > 0")
	}
	return nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("app.name", "go-code")
	v.SetDefault("app.env", "dev")
	v.SetDefault("log.level", "info")
	v.SetDefault("assistant.system_prompt", "You are a pragmatic senior software engineer.")
	v.SetDefault("assistant.max_history", 20)
	v.SetDefault("assistant.temperature", 0.2)
	v.SetDefault("assistant.max_tokens", 2048)
	v.SetDefault("assistant.max_tool_rounds", 50)
	v.SetDefault("assistant.tool_timeout_sec", 120)
	v.SetDefault("assistant.max_output_chars", 12000)
	v.SetDefault("deepseek.base_url", "https://api.deepseek.com")
	v.SetDefault("deepseek.model", "deepseek-chat")
	v.SetDefault("deepseek.request_timeout_sec", 120)
}
