package cmd

import (
	_ "embed"
	"fmt"
	"os"
)

//go:embed templates/config.yaml
var defaultConfigTemplate string

func WriteDefaultConfig(out string) error {
	if out == "" {
		out = ".go-code.yaml"
	}
	if _, err := os.Stat(out); err == nil {
		return fmt.Errorf("config file already exists: %s", out)
	}
	return os.WriteFile(out, []byte(defaultConfigTemplate), 0o600)
}
