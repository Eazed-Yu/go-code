package agent

import "time"

type ToolOutputHandler func(ToolOutputEvent)
type AssistantOutputHandler func(AssistantDeltaEvent)

type Hook interface {
	OnAssistantStart(AssistantStartEvent)
	OnAssistantDelta(AssistantDeltaEvent)
	OnAssistantFinish(AssistantFinishEvent)
	OnToolStart(ToolStartEvent)
	OnToolOutput(ToolOutputEvent)
	OnToolFinish(ToolFinishEvent)
}

type HookFuncs struct {
	AssistantStart  func(AssistantStartEvent)
	AssistantDelta  func(AssistantDeltaEvent)
	AssistantFinish func(AssistantFinishEvent)
	ToolStart       func(ToolStartEvent)
	ToolOutput      func(ToolOutputEvent)
	ToolFinish      func(ToolFinishEvent)
}

func (h HookFuncs) OnAssistantStart(event AssistantStartEvent) {
	if h.AssistantStart != nil {
		h.AssistantStart(event)
	}
}

func (h HookFuncs) OnAssistantDelta(event AssistantDeltaEvent) {
	if h.AssistantDelta != nil {
		h.AssistantDelta(event)
	}
}

func (h HookFuncs) OnAssistantFinish(event AssistantFinishEvent) {
	if h.AssistantFinish != nil {
		h.AssistantFinish(event)
	}
}

func (h HookFuncs) OnToolStart(event ToolStartEvent) {
	if h.ToolStart != nil {
		h.ToolStart(event)
	}
}

func (h HookFuncs) OnToolOutput(event ToolOutputEvent) {
	if h.ToolOutput != nil {
		h.ToolOutput(event)
	}
}

func (h HookFuncs) OnToolFinish(event ToolFinishEvent) {
	if h.ToolFinish != nil {
		h.ToolFinish(event)
	}
}

type AssistantStartEvent struct {
	StartedAt time.Time
}

type AssistantDeltaEvent struct {
	Content   string
	Timestamp time.Time
}

type AssistantFinishEvent struct {
	StartedAt  time.Time
	FinishedAt time.Time
	Duration   time.Duration
	Message    DomainMessage
}

type ToolStartEvent struct {
	CallID    string
	Name      string
	Title     string
	Summary   string
	Cwd       string
	StartedAt time.Time
}

type ToolOutputEvent struct {
	CallID     string
	Name       string
	StreamName string
	Content    string
	Timestamp  time.Time
}

type ToolFinishEvent struct {
	CallID     string
	Name       string
	Title      string
	Summary    string
	Cwd        string
	StartedAt  time.Time
	FinishedAt time.Time
	Duration   time.Duration
	Result     ToolExecutionResult
}
