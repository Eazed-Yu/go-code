package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	agentapp "github.com/eazed/go-code/internal/application/agent"
	"github.com/eazed/go-code/internal/config"
	"github.com/eazed/go-code/internal/infrastructure/deepseek"
	"github.com/eazed/go-code/internal/infrastructure/shelltools"
	"github.com/eazed/go-code/internal/logging"
	uiruntime "github.com/eazed/go-code/internal/ui/runtime"
	"github.com/eazed/go-code/internal/version"
	"github.com/spf13/cobra"
)

const developerPrompt = `
你是 SimpleCode，一个在终端中工作的中文编码助手。

工作规则：
1. 始终使用简体中文和用户沟通。
2. 优先通过终端命令完成实际工作，不要假装已经读写文件或运行构建。
3. 修改代码后主动执行可用的检查命令并根据错误继续修复。
4. 每次行动前先判断当前目录和项目结构，必要时先查看关键配置文件。
5. 命令失败后先分析 stderr，再尝试其他合理命令。
6. 最终回复简洁说明做了什么、运行了哪些检查、结果如何。
`

var (
	cfgFile       string
	systemPrompt  string
	initConfigOut string
	initConfig    bool
	printMode     bool
)

var rootCmd = &cobra.Command{
	Use:   "go-code [prompt]",
	Short: "Single-entry AI coding assistant in terminal",
	Long:  "Single-entry AI coding assistant built with Cobra, Viper, and DeepSeek-compatible API.",
	Args:  cobra.ArbitraryArgs,
	RunE:  runRoot,
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file path (default: .go-code.yaml)")
	rootCmd.Flags().BoolVar(&initConfig, "init-config", false, "generate default config file and exit")
	rootCmd.Flags().StringVar(&initConfigOut, "init-config-out", ".go-code.yaml", "config output path")
	rootCmd.Flags().BoolVarP(&printMode, "print", "p", false, "run non-interactively and print the result")
	rootCmd.Flags().StringVar(&systemPrompt, "system", "", "system prompt override")

	rootCmd.Version = version.Version
	rootCmd.SetVersionTemplate("{{printf \"%s\\n\" .Version}}")
}

func runRoot(cmd *cobra.Command, args []string) error {
	if initConfig {
		return WriteDefaultConfig(initConfigOut)
	}

	cfg, err := config.Load(cfgFile)
	if err != nil {
		return err
	}

	logger := logging.New(cfg.Log.Level)
	client := deepseek.NewClient(cfg.DeepSeek, logger)
	toolExecutor := shelltools.NewExecutor(cfg.Assistant.MaxOutputChars)

	agentSvc, err := agentapp.NewService(client, toolExecutor, cfg.DeepSeek.Model, cfg.Assistant.MaxToolRounds)
	if err != nil {
		return err
	}

	effectivePrompt := strings.TrimSpace(systemPrompt)
	if effectivePrompt == "" {
		effectivePrompt = strings.TrimSpace(cfg.Assistant.SystemPrompt)
	}
	if effectivePrompt == "" {
		effectivePrompt = developerPrompt
	}

	session := agentSvc.NewSession(effectivePrompt)

	if len(args) > 0 {
		prompt := strings.TrimSpace(strings.Join(args, " "))
		if prompt == "" {
			return errors.New("prompt is empty")
		}

		if piped := readPipedInput(); piped != "" {
			prompt = prompt + "\n\n[stdin]\n" + piped
		}

		reply, runErr := runPrompt(cmd.Context(), agentSvc, &session, prompt)
		if runErr != nil {
			return runErr
		}
		if printMode {
			_, _ = fmt.Fprintf(os.Stdout, "\n[AI]\n%s\n", reply)
		}
		if printMode {
			return nil
		}
	}

	printBanner(cfg, session.Cwd)
	return interactiveLoop(cmd.Context(), agentSvc, &session)
}

func runPrompt(ctx context.Context, svc *agentapp.Service, session *agentapp.Session, prompt string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if printMode {
		return svc.RunPrompt(runCtx, session, prompt, newConsoleHook(os.Stdout))
	}
	return uiruntime.RunPrompt(runCtx, svc, session, prompt)
}

func interactiveLoop(ctx context.Context, svc *agentapp.Service, session *agentapp.Session) error {
	reader := bufio.NewReader(os.Stdin)
	for {
		_, _ = fmt.Fprint(os.Stdout, "你> ")
		line, err := reader.ReadString('\n')
		if err != nil {
			return err
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		switch line {
		case "/exit", "/quit":
			return nil
		case "/cwd":
			_, _ = fmt.Fprintf(os.Stdout, "%s\n\n", session.Cwd)
			continue
		case "/help":
			printHelp()
			continue
		case "/paste":
			text, ok := collectMultilineInput(reader)
			if !ok {
				continue
			}
			line = text
		}

		reply, runErr := runPrompt(ctx, svc, session, line)
		if runErr != nil {
			_, _ = fmt.Fprintf(os.Stdout, "\n[错误] %s\n\n", runErr.Error())
			continue
		}
		if printMode {
			_, _ = fmt.Fprintf(os.Stdout, "\n[AI]\n%s\n\n", strings.TrimSpace(reply))
		}
	}
}

func collectMultilineInput(reader *bufio.Reader) (string, bool) {
	_, _ = fmt.Fprint(os.Stdout, "\n[系统] 多行输入模式：/end 提交，/cancel 取消。\n")
	lines := make([]string, 0, 16)
	for {
		_, _ = fmt.Fprint(os.Stdout, "... ")
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", false
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "/cancel" {
			_, _ = fmt.Fprint(os.Stdout, "[系统] 已取消。\n\n")
			return "", false
		}
		if line == "/end" {
			text := strings.TrimSpace(strings.Join(lines, "\n"))
			if text == "" {
				_, _ = fmt.Fprint(os.Stdout, "[系统] 多行输入为空。\n\n")
				return "", false
			}
			return text, true
		}
		lines = append(lines, line)
	}
}

func printBanner(cfg *config.Config, cwd string) {
	_, _ = fmt.Fprintf(
		os.Stdout,
		"[系统] go-code 已启动\n[目录] %s\n[模型] %s\n[提示] 输入 /help 查看命令。\n\n",
		cwd,
		cfg.DeepSeek.Model,
	)
}

func printHelp() {
	_, _ = fmt.Fprint(os.Stdout, `
go-code

用法：
  go-code                  进入交互模式
  go-code "任务描述"       带初始提示进入会话
  go-code -p "任务描述"    非交互执行并退出
  go-code --init-config    生成配置文件

交互命令：
  /cwd                     查看当前工作目录
  /paste                   进入多行输入模式
  /end                     在多行模式中提交
  /cancel                  在多行模式中取消
  /help                    查看帮助
  /exit                    退出
`+"\n")
}

func readPipedInput() string {
	info, err := os.Stdin.Stat()
	if err != nil {
		return ""
	}
	if (info.Mode() & os.ModeCharDevice) != 0 {
		return ""
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

type consoleHook struct {
	out io.Writer
}

func newConsoleHook(out io.Writer) agentapp.Hook {
	return consoleHook{out: out}
}

func (h consoleHook) OnToolStart(event agentapp.ToolStartEvent) {
	_, _ = fmt.Fprintf(h.out, "\n[tool:start] %s | %s\n", event.Title, foldConsole(event.Summary, 140))
}

func (h consoleHook) OnAssistantStart(event agentapp.AssistantStartEvent) {
	_, _ = fmt.Fprint(h.out, "\n[assistant:start]\n")
}

func (h consoleHook) OnAssistantDelta(event agentapp.AssistantDeltaEvent) {
	line := event.Content
	if line == "" {
		return
	}
	_, _ = fmt.Fprint(h.out, line)
}

func (h consoleHook) OnToolCallDelta(event agentapp.ToolCallDeltaEvent) {
	name := event.ResolvedName
	if strings.TrimSpace(name) == "" {
		name = event.RawName
	}
	if strings.TrimSpace(name) == "" {
		return
	}
	preview := ""
	if strings.TrimSpace(event.ArgumentsPreview) != "" {
		preview = " | " + foldConsole(event.ArgumentsPreview, 80)
	}
	_, _ = fmt.Fprintf(h.out, "\n[assistant:tool] %s%s\n", name, preview)
}

func (h consoleHook) OnAssistantFinish(event agentapp.AssistantFinishEvent) {
	_, _ = fmt.Fprintf(h.out, "\n[assistant:end] %s\n", event.Duration.Round(100*time.Millisecond).String())
}

func (h consoleHook) OnToolOutput(event agentapp.ToolOutputEvent) {
	line := normalizeConsoleLine(event.Content)
	if line == "" {
		return
	}
	_, _ = fmt.Fprintf(h.out, "[tool:stream] %s\n", foldConsole(line, 140))
}

func (h consoleHook) OnToolFinish(event agentapp.ToolFinishEvent) {
	status := "ok"
	if !event.Result.OK {
		status = "error"
	}
	_, _ = fmt.Fprintf(h.out, "[tool:end] %s | %s | %s\n", event.Title, status, foldConsole(event.Result.Message, 140))
}

func normalizeConsoleLine(v string) string {
	v = strings.ReplaceAll(v, "\r", " ")
	v = strings.ReplaceAll(v, "\n", " ")
	return strings.Join(strings.Fields(v), " ")
}

func foldConsole(v string, limit int) string {
	v = normalizeConsoleLine(v)
	runes := []rune(v)
	if len(runes) <= limit || limit <= 0 {
		return v
	}
	head := limit / 2
	tail := limit - head - 1
	if tail < 0 {
		tail = 0
	}
	return string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
}
