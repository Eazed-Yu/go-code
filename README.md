# go-code

单入口终端 AI 编程助手（`go-code`），行为对齐 `Claude Code` 的 CLI 语义，基于 `Cobra + Viper + DeepSeek(OpenAI 兼容接口)`，支持工具调用：

- `run_command`：执行真实 shell 命令
- `set_working_directory`：切换会话工作目录

## 用法

```bash
# 初始化配置
go run . --init-config

# 进入交互会话
go run .

# 带初始提示进入会话
go run . "请先查看项目结构，再修复测试失败"

# 非交互执行并退出
go run . -p "检查当前目录下的 Go 项目问题"
```

## 交互命令

- `/cwd` 查看当前工作目录
- `/paste` 进入多行输入模式（`/end` 提交，`/cancel` 取消）
- `/help` 查看帮助
- `/exit` 退出

## 配置

示例见 `configs/config.example.yaml`。

关键项：

- `deepseek.base_url`
- `deepseek.api_key`
- `deepseek.model`
- `assistant.system_prompt`
- `assistant.max_tool_rounds`
- `assistant.tool_timeout_sec`
- `assistant.max_output_chars`

环境变量覆盖前缀：`GOCODE_`（例如 `GOCODE_DEEPSEEK_API_KEY`）。

## 架构

- `cmd/`：单入口 CLI（REPL、`-p` 非交互、初始化配置）
- `internal/application/agent/`：代理循环（模型响应 -> 工具执行 -> 回填工具结果）
- `internal/infrastructure/deepseek/`：DeepSeek Chat Completions 适配
- `internal/infrastructure/shelltools/`：终端工具执行器
- `internal/config/`：配置加载与校验

## 检查

```bash
go test ./...
```
