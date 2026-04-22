package runtime

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	agentapp "github.com/eazed/go-code/internal/application/agent"
)

const (
	maxToolHistory     = 8
	visibleToolHistory = 2
)

type assistantStartMsg struct {
	event agentapp.AssistantStartEvent
}

type assistantDeltaMsg struct {
	event agentapp.AssistantDeltaEvent
}

type assistantFinishMsg struct {
	event agentapp.AssistantFinishEvent
}

type toolCallDeltaMsg struct {
	event agentapp.ToolCallDeltaEvent
}

type toolStartMsg struct {
	event agentapp.ToolStartEvent
}

type toolOutputMsg struct {
	event agentapp.ToolOutputEvent
}

type toolFinishMsg struct {
	event agentapp.ToolFinishEvent
}

type promptDoneMsg struct {
	reply string
	err   error
}

type tickMsg time.Time

type toolHistoryItem struct {
	callID      string
	title       string
	state       string
	summary     string
	streamLine  string
	detail      string
	startedAt   time.Time
	finishedAt  time.Time
	lastUpdated time.Time
}

type model struct {
	cancel               context.CancelFunc
	eventCh              <-chan tea.Msg
	spinner              spinner.Model
	width                int
	animFrame            int
	selectedHistoryIndex int
	detailExpanded       bool

	assistantState   string
	assistantSince   time.Time
	assistantContent string
	assistantDoneAt  time.Time
	pendingToolName  string
	pendingToolArgs  string
	pendingToolAt    time.Time

	toolHistory     []toolHistoryItem
	lastToolStarted time.Time
	lastToolDoneAt  time.Time
	successCount    int
	failureCount    int

	reply  string
	runErr error
	done   bool
}

func RunPrompt(ctx context.Context, svc *agentapp.Service, session *agentapp.Session, prompt string) (string, error) {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	eventCh := make(chan tea.Msg, 256)
	go func() {
		defer close(eventCh)
		hook := agentapp.HookFuncs{
			AssistantStart: func(event agentapp.AssistantStartEvent) {
				eventCh <- assistantStartMsg{event: event}
			},
			AssistantDelta: func(event agentapp.AssistantDeltaEvent) {
				eventCh <- assistantDeltaMsg{event: event}
			},
			ToolCallDelta: func(event agentapp.ToolCallDeltaEvent) {
				eventCh <- toolCallDeltaMsg{event: event}
			},
			AssistantFinish: func(event agentapp.AssistantFinishEvent) {
				eventCh <- assistantFinishMsg{event: event}
			},
			ToolStart: func(event agentapp.ToolStartEvent) {
				eventCh <- toolStartMsg{event: event}
			},
			ToolOutput: func(event agentapp.ToolOutputEvent) {
				eventCh <- toolOutputMsg{event: event}
			},
			ToolFinish: func(event agentapp.ToolFinishEvent) {
				eventCh <- toolFinishMsg{event: event}
			},
		}
		reply, err := svc.RunPrompt(runCtx, session, prompt, hook)
		eventCh <- promptDoneMsg{reply: reply, err: err}
	}()

	m := newModel(cancel, eventCh)
	finalModel, err := tea.NewProgram(m).Run()
	if err != nil {
		return "", err
	}
	fm := finalModel.(model)
	return fm.reply, fm.runErr
}

func newModel(cancel context.CancelFunc, eventCh <-chan tea.Msg) model {
	s := spinner.New()
	s.Spinner = spinner.Dot
	return model{
		cancel:           cancel,
		eventCh:          eventCh,
		spinner:          s,
		assistantState:   "等待模型响应",
		assistantContent: "",
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, waitEventCmd(m.eventCh), tickCmd())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			m.cancel()
			m.runErr = context.Canceled
			m.done = true
			return m, tea.Quit
		case "up", "k":
			if len(m.toolHistory) > 0 && m.selectedHistoryIndex > 0 {
				m.selectedHistoryIndex--
			}
			return m, nil
		case "down", "j":
			if len(m.toolHistory) > 0 && m.selectedHistoryIndex < len(m.toolHistory)-1 {
				m.selectedHistoryIndex++
			}
			return m, nil
		case "enter", " ":
			if len(m.toolHistory) > 0 {
				m.detailExpanded = !m.detailExpanded
			}
			return m, nil
		}
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		if m.done {
			return m, nil
		}
		return m, cmd
	case tickMsg:
		if m.done {
			return m, nil
		}
		m.animFrame = (m.animFrame + 1) % 4
		return m, tickCmd()
	case assistantStartMsg:
		m.assistantSince = msg.event.StartedAt
		m.assistantDoneAt = time.Time{}
		m.assistantState = "生成中"
		m.assistantContent = ""
		m.pendingToolName = ""
		m.pendingToolArgs = ""
		m.pendingToolAt = time.Time{}
		return m, waitEventCmd(m.eventCh)
	case assistantDeltaMsg:
		if msg.event.Content != "" {
			m.assistantContent += msg.event.Content
		}
		return m, waitEventCmd(m.eventCh)
	case toolCallDeltaMsg:
		name := msg.event.ResolvedName
		if strings.TrimSpace(name) == "" {
			name = msg.event.RawName
		}
		m.pendingToolName = name
		m.pendingToolArgs = msg.event.ArgumentsPreview
		m.pendingToolAt = msg.event.Timestamp
		m.assistantState = "正在执行工具"
		return m, waitEventCmd(m.eventCh)
	case assistantFinishMsg:
		m.assistantSince = msg.event.StartedAt
		m.assistantDoneAt = msg.event.FinishedAt
		if len(msg.event.Message.ToolCalls) > 0 {
			m.assistantState = "已发起工具调用"
		} else {
			m.assistantState = "回复完成"
		}
		if strings.TrimSpace(msg.event.Message.Content) != "" {
			m.assistantContent = msg.event.Message.Content
		}
		return m, waitEventCmd(m.eventCh)
	case toolStartMsg:
		m.pendingToolName = ""
		m.pendingToolArgs = ""
		m.pendingToolAt = time.Time{}
		item := toolHistoryItem{
			callID:      msg.event.CallID,
			title:       msg.event.Title,
			state:       "执行中",
			summary:     msg.event.Summary,
			streamLine:  "等待工具输出...",
			detail:      "尚未产生详情",
			startedAt:   msg.event.StartedAt,
			lastUpdated: msg.event.StartedAt,
		}
		m.toolHistory = append([]toolHistoryItem{item}, m.toolHistory...)
		if len(m.toolHistory) > maxToolHistory {
			m.toolHistory = m.toolHistory[:maxToolHistory]
		}
		m.lastToolStarted = msg.event.StartedAt
		m.selectedHistoryIndex = 0
		return m, waitEventCmd(m.eventCh)
	case toolOutputMsg:
		idx := m.findToolIndex(msg.event.CallID)
		if idx >= 0 {
			line := normalizeSingleLine(msg.event.Content)
			if line != "" {
				m.toolHistory[idx].streamLine = tailText(line, 140)
				m.toolHistory[idx].detail = appendDetail(m.toolHistory[idx].detail, msg.event.StreamName, line)
				m.toolHistory[idx].lastUpdated = msg.event.Timestamp
			}
		}
		return m, waitEventCmd(m.eventCh)
	case toolFinishMsg:
		idx := m.findToolIndex(msg.event.CallID)
		if idx >= 0 {
			if msg.event.Result.OK {
				m.toolHistory[idx].state = "成功"
				m.successCount++
			} else {
				m.toolHistory[idx].state = "失败"
				m.failureCount++
			}
			m.toolHistory[idx].streamLine = foldText(buildResultLine(msg.event), 140)
			m.toolHistory[idx].detail = buildToolDetail(msg.event)
			m.toolHistory[idx].finishedAt = msg.event.FinishedAt
			m.toolHistory[idx].lastUpdated = msg.event.FinishedAt
			m.lastToolDoneAt = msg.event.FinishedAt
		}
		return m, waitEventCmd(m.eventCh)
	case promptDoneMsg:
		m.reply = msg.reply
		m.runErr = msg.err
		m.done = true
		return m, tea.Quit
	}
	return m, nil
}

func (m model) View() string {
	width := m.width
	if width <= 0 {
		width = 120
	}
	contentWidth := maxInt(72, width-4)

	theme := uiTheme()
	summary := theme.panel.Render(m.renderSummary(contentWidth - 4))
	tools := theme.panel.Render(m.renderTools(contentWidth - 4))
	reply := theme.replyPanel.Render(m.renderReply(contentWidth - 4))

	hint := theme.footer.Render("Ctrl+C 取消  ·  ↑/↓ 选择工具  ·  Enter 展开详情")
	if m.done {
		hint = theme.footer.Render("执行完成")
	}

	return lipgloss.JoinVertical(lipgloss.Left, summary, tools, reply, hint)
}

func (m model) renderSummary(width int) string {
	stats := []string{
		renderStat("回复状态", m.assistantState, metricToneInfo()),
		renderStat("工具总数", fmt.Sprintf("%d", len(m.toolHistory)), metricToneNeutral()),
		renderStat("成功", fmt.Sprintf("%d", m.successCount), metricToneSuccess()),
		renderStat("失败", fmt.Sprintf("%d", m.failureCount), metricToneDanger()),
	}

	meta := []string{
		renderMetaLine("LLM耗时", formatWindowDuration(m.assistantSince, m.assistantDoneAt)),
		renderMetaLine("最近工具", formatWindowDuration(m.lastToolStarted, m.lastToolDoneAt)),
		renderMetaLine("回复长度", fmt.Sprintf("%d 字符", len([]rune(strings.TrimSpace(m.assistantContent))))),
	}
	if m.pendingToolName != "" {
		meta = append(meta, renderMetaLine("执行工具", m.pendingToolName))
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		strings.Join(stats, "  "),
		strings.Join(meta, "  ·  "),
	)
}

func (m model) renderReply(width int) string {
	lines := []string{
		joinLeftRight("LLM 回复", formatWindowDuration(m.assistantSince, m.assistantDoneAt), width-2),
		mutedStyle().Render("实时正文"),
	}
	if m.pendingToolName != "" {
		pending := liveAccent(m.animFrame) + " 正在执行工具: " + m.pendingToolName
		if m.pendingToolArgs != "" {
			pending += "  ·  参数流: " + tailText(m.pendingToolArgs, maxInt(24, width-18))
		}
		lines = append(lines, liveStyle().Render(pending))
	}

	replyText := strings.TrimSpace(m.assistantContent)
	if replyText == "" {
		replyText = "等待模型输出..."
	}
	lines = append(lines, blockText(replyText, width-2, 8)...)
	lines = append(lines, "")
	lines = append(lines, m.renderReplyStatusBar(width-2))
	return strings.Join(lines, "\n")
}

func (m model) renderReplyStatusBar(width int) string {
	left := "go-code 控制台"
	if !m.done {
		left = fmt.Sprintf("%s %s", m.spinner.View(), left)
	}
	statusParts := []string{"回复状态: " + m.assistantState}
	if m.pendingToolName != "" {
		statusParts = append(statusParts, "正在执行工具: "+m.pendingToolName)
	}
	if m.runErr != nil {
		statusParts = append(statusParts, "执行错误")
	}
	right := strings.Join(statusParts, "  ·  ")
	return mutedStyle().Render(joinLeftRight(left, right, width))
}

func (m model) renderTools(width int) string {
	lines := []string{
		joinLeftRight("工具执行", fmt.Sprintf("历史 %d", len(m.toolHistory)), width-2),
	}
	if len(m.toolHistory) == 0 {
		lines = append(lines, mutedStyle().Render("当前没有工具调用"))
		return strings.Join(lines, "\n")
	}

	selected := m.toolHistory[m.selectedHistoryIndex]
	listWidth := maxInt(30, width/2-6)
	detailWidth := maxInt(28, width-listWidth-4)
	listPanel := m.renderToolList(listWidth)
	detailPanel := m.renderToolDetail(selected, detailWidth)
	lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, listPanel, "  ", detailPanel))
	return strings.Join(lines, "\n")
}

func (m model) renderToolList(width int) string {
	lines := []string{mutedStyle().Render("最近工具")}
	start, end := visibleHistoryRange(len(m.toolHistory), m.selectedHistoryIndex, visibleToolHistory)
	for idx := start; idx < end; idx++ {
		item := m.toolHistory[idx]
		marker := " "
		if idx == m.selectedHistoryIndex {
			marker = "▌"
		}
		state := statusBadge(item.state)
		duration := toolDuration(item).Round(100 * time.Millisecond).String()
		title := item.title
		if item.state == "执行中" {
			title = liveAccent(m.animFrame) + " " + title
		}
		line := fmt.Sprintf("%s%s %s · %s · %s", marker, state, title, duration, tailText(item.streamLine, maxInt(18, width/3)))
		lines = append(lines, fitWidth(line, width))
	}
	if len(m.toolHistory) > visibleToolHistory {
		lines = append(lines, mutedStyle().Render(fmt.Sprintf("窗口 %d-%d / %d", start+1, end, len(m.toolHistory))))
	}
	return lipgloss.NewStyle().
		Width(width).
		Border(lipgloss.NormalBorder(), false, true, false, false).
		BorderForeground(colorSubtle()).
		PaddingRight(1).
		Render(strings.Join(lines, "\n"))
}

func (m model) renderToolDetail(item toolHistoryItem, width int) string {
	lines := []string{
		joinLeftRight(item.title, statusBadge(item.state), width-2),
		renderMetaLine("耗时", toolDuration(item).Round(100*time.Millisecond).String()) + "  ·  " + renderMetaLine("摘要", fitWidth(foldText(item.summary, width*2), maxInt(12, width-22))),
		renderMetaLine("输出", fitWidth(item.streamLine, maxInt(12, width-10))),
	}
	if m.detailExpanded {
		lines = append(lines, mutedStyle().Render("详情"))
		lines = append(lines, blockText(item.detail, width-2, 5)...)
	} else {
		lines = append(lines, mutedStyle().Render("按 Enter 展开详情"))
	}
	return lipgloss.NewStyle().Width(width).Render(strings.Join(lines, "\n"))
}

func (m model) findToolIndex(callID string) int {
	for idx := range m.toolHistory {
		if m.toolHistory[idx].callID == callID {
			return idx
		}
	}
	return -1
}

func waitEventCmd(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return promptDoneMsg{}
		}
		return msg
	}
}

func tickCmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func buildResultLine(event agentapp.ToolFinishEvent) string {
	parts := []string{event.Duration.Round(100 * time.Millisecond).String()}
	if event.Result.Message != "" {
		parts = append(parts, event.Result.Message)
	}
	if event.Result.Stdout != "" {
		parts = append(parts, "stdout="+normalizeSingleLine(event.Result.Stdout))
	}
	if event.Result.Stderr != "" {
		parts = append(parts, "stderr="+normalizeSingleLine(event.Result.Stderr))
	}
	return strings.Join(parts, " | ")
}

func buildToolDetail(event agentapp.ToolFinishEvent) string {
	lines := []string{
		"摘要: " + event.Summary,
		"耗时: " + event.Duration.Round(100*time.Millisecond).String(),
	}
	if event.Result.Message != "" {
		lines = append(lines, "结果: "+event.Result.Message)
	}
	if event.Result.Stdout != "" {
		lines = append(lines, "Stdout: "+normalizeSingleLine(event.Result.Stdout))
	}
	if event.Result.Stderr != "" {
		lines = append(lines, "Stderr: "+normalizeSingleLine(event.Result.Stderr))
	}
	return strings.Join(lines, "\n")
}

func appendDetail(detail, streamName, line string) string {
	prefix := streamName
	if prefix == "" {
		prefix = "output"
	}
	entry := strings.ToUpper(prefix) + ": " + line
	if detail == "" || detail == "尚未产生详情" {
		return entry
	}
	return tailLines(detail+"\n"+entry, 10)
}

func toolDuration(item toolHistoryItem) time.Duration {
	if item.startedAt.IsZero() {
		return 0
	}
	if !item.finishedAt.IsZero() {
		return item.finishedAt.Sub(item.startedAt)
	}
	return time.Since(item.startedAt)
}

func formatWindowDuration(start, end time.Time) string {
	if start.IsZero() {
		return "-"
	}
	if !end.IsZero() {
		return end.Sub(start).Round(100 * time.Millisecond).String()
	}
	return time.Since(start).Round(100 * time.Millisecond).String()
}

func blockText(v string, width int, maxLines int) []string {
	wrapped := wrapText(v, maxInt(20, width))
	lines := strings.Split(wrapped, "\n")
	if len(lines) > maxLines {
		lines = append(lines[:maxLines-1], mutedStyle().Render("..."))
	}
	return lines
}

func wrapText(v string, width int) string {
	if width <= 0 {
		return v
	}
	words := strings.Fields(strings.ReplaceAll(strings.ReplaceAll(v, "\r", ""), "\n", " \n "))
	if len(words) == 0 {
		return ""
	}
	var lines []string
	var current string
	for _, word := range words {
		if word == "\n" {
			lines = append(lines, strings.TrimSpace(current))
			current = ""
			continue
		}
		candidate := strings.TrimSpace(current + " " + word)
		if current != "" && len([]rune(candidate)) > width {
			lines = append(lines, strings.TrimSpace(current))
			current = word
			continue
		}
		current = candidate
	}
	if strings.TrimSpace(current) != "" {
		lines = append(lines, strings.TrimSpace(current))
	}
	return strings.Join(lines, "\n")
}

func tailLines(v string, maxLines int) string {
	lines := strings.Split(v, "\n")
	if len(lines) <= maxLines {
		return v
	}
	return strings.Join(lines[len(lines)-maxLines:], "\n")
}

func normalizeSingleLine(v string) string {
	v = strings.ReplaceAll(v, "\r", " ")
	v = strings.ReplaceAll(v, "\n", " ")
	v = strings.Join(strings.Fields(v), " ")
	return strings.TrimSpace(v)
}

func foldText(v string, limit int) string {
	if strings.Contains(v, "\n") {
		v = strings.Join(strings.Fields(v), " ")
	}
	v = strings.TrimSpace(v)
	if limit <= 0 || len([]rune(v)) <= limit {
		return v
	}
	runes := []rune(v)
	head := limit / 2
	tail := limit - head - 1
	if tail < 0 {
		tail = 0
	}
	return string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
}

func tailText(v string, limit int) string {
	runes := []rune(normalizeSingleLine(v))
	if limit <= 0 || len(runes) <= limit {
		return string(runes)
	}
	return "…" + string(runes[len(runes)-limit+1:])
}

func fitWidth(v string, width int) string {
	if width <= 0 {
		return v
	}
	return tailText(v, width)
}

func joinLeftRight(left, right string, width int) string {
	if width <= 0 {
		return left + " " + right
	}
	leftRunes := []rune(left)
	rightWidth := lipgloss.Width(right)
	if len(leftRunes)+1+rightWidth >= width {
		left = fitWidth(left, maxInt(8, width-rightWidth-1))
		leftRunes = []rune(left)
	}
	spaces := width - len(leftRunes) - rightWidth
	if spaces < 1 {
		spaces = 1
	}
	return left + strings.Repeat(" ", spaces) + right
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func visibleHistoryRange(total, selected, visible int) (int, int) {
	if total <= 0 || visible <= 0 {
		return 0, 0
	}
	if total <= visible {
		return 0, total
	}
	start := selected
	if start > total-visible {
		start = total - visible
	}
	if start < 0 {
		start = 0
	}
	end := minInt(total, start+visible)
	return start, end
}

type tone struct {
	bg string
	fg string
}

func metricToneInfo() tone    { return tone{bg: "#DCEBFF", fg: "#0B4F8A"} }
func metricToneSuccess() tone { return tone{bg: "#DDF7E8", fg: "#0D6B39"} }
func metricToneDanger() tone  { return tone{bg: "#FDE2E2", fg: "#9F1D1D"} }
func metricToneNeutral() tone { return tone{bg: "#ECE7E1", fg: "#4E4036"} }

func renderStat(label, value string, t tone) string {
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#6A5D52"))
	valueStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.fg)).
		Background(lipgloss.Color(t.bg)).
		Padding(0, 1).
		Bold(true)
	return labelStyle.Render(label+":") + " " + valueStyle.Render(value)
}

func renderMetaLine(label, value string) string {
	return mutedStyle().Render(label+": ") + lipgloss.NewStyle().Bold(true).Render(value)
}

func statusBadge(state string) string {
	switch state {
	case "成功":
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#0D6B39")).Background(lipgloss.Color("#DDF7E8")).Padding(0, 1).Render(state)
	case "失败":
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#9F1D1D")).Background(lipgloss.Color("#FDE2E2")).Padding(0, 1).Render(state)
	case "执行中":
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#0B4F8A")).Background(lipgloss.Color("#DCEBFF")).Padding(0, 1).Render(state)
	default:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#4E4036")).Background(lipgloss.Color("#ECE7E1")).Padding(0, 1).Render(state)
	}
}

func mutedStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color("#74695F"))
}

func liveStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color("#0B4F8A"))
}

func liveAccent(frame int) string {
	frames := []string{"·", "•", "◦", "•"}
	return frames[frame%len(frames)]
}

type theme struct {
	panel      lipgloss.Style
	replyPanel lipgloss.Style
	footer     lipgloss.Style
}

func uiTheme() theme {
	border := lipgloss.Color("#CBBBAA")
	return theme{
		panel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(border).
			Padding(1, 1).
			MarginTop(1),
		replyPanel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#B8D6F8")).
			Background(lipgloss.Color("#FCFEFF")).
			Padding(1, 1).
			MarginTop(1),
		footer: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#74695F")).
			MarginTop(1),
	}
}

func colorSubtle() lipgloss.Color {
	return lipgloss.Color("#D8CDC1")
}
