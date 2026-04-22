package chat

import (
	"errors"
	"strings"
)

type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
}

type Request struct {
	SystemPrompt string
	Messages     []Message
}

type Response struct {
	Content string
}

func (r Request) Validate() error {
	if len(r.Messages) == 0 {
		return errors.New("messages cannot be empty")
	}
	for _, m := range r.Messages {
		if strings.TrimSpace(string(m.Role)) == "" {
			return errors.New("message role cannot be empty")
		}
		if strings.TrimSpace(m.Content) == "" {
			return errors.New("message content cannot be empty")
		}
	}
	return nil
}
