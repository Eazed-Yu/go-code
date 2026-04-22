package agent

import "time"

type ToolOutputHandler func(ToolOutputEvent)

type CompletionStreamHandler interface {
	OnAssistantDelta(AssistantDeltaEvent)
	OnToolCallDelta(ToolCallDeltaEvent)
}

type CompletionStreamHandlers struct {
	AssistantDelta func(AssistantDeltaEvent)
	ToolCallDelta  func(ToolCallDeltaEvent)
}

func (h CompletionStreamHandlers) OnAssistantDelta(event AssistantDeltaEvent) {
	if h.AssistantDelta != nil {
		h.AssistantDelta(event)
	}
}

func (h CompletionStreamHandlers) OnToolCallDelta(event ToolCallDeltaEvent) {
	if h.ToolCallDelta != nil {
		h.ToolCallDelta(event)
	}
}

type Hook interface {
	OnAssistantStart(AssistantStartEvent)
	OnAssistantDelta(AssistantDeltaEvent)
	OnToolCallDelta(ToolCallDeltaEvent)
	OnAssistantFinish(AssistantFinishEvent)
	OnToolStart(ToolStartEvent)
	OnToolOutput(ToolOutputEvent)
	OnToolFinish(ToolFinishEvent)
}

type HookFuncs struct {
	AssistantStart  func(AssistantStartEvent)
	AssistantDelta  func(AssistantDeltaEvent)
	ToolCallDelta   func(ToolCallDeltaEvent)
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

func (h HookFuncs) OnToolCallDelta(event ToolCallDeltaEvent) {
	if h.ToolCallDelta != nil {
		h.ToolCallDelta(event)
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

type ToolCallDeltaEvent struct {
	Index            int
	CallID           string
	RawName          string
	ResolvedName     string
	ArgumentsPreview string
	IsTentative      bool
	Timestamp        time.Time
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
