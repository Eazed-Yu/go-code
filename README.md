# go-code

单入口终端 AI 编程助手（`go-code`），行为对齐 `Claude Code` 的 CLI 语义，基于 `Cobra + Bubble Tea + Viper + DeepSeek(OpenAI 兼容接口)`，支持工具调用：

- `run_command`：执行真实 shell 命令
- `set_working_directory`：切换会话工作目录
- `edit_file`：按字符串匹配原地编辑文件或创建新文件

## 终端交互升级

- 默认交互模式会显示 Bubble Tea 面板，而不是简单地向终端不断追加日志
- LLM 回复会以真正流式 token 方式刷新到面板上半区
- 当模型开始生成 `tool_calls.function.name` 时，UI 会提前显示“预测工具调用”，不必等完整参数结束
- 下半区会显示最近工具历史列表，支持查看最近多次工具调用
- 使用 `↑/↓` 选择工具历史，`Enter` 展开或折叠详情
- 详情面板会展示摘要、耗时、结果，以及折叠后的 stdout/stderr
- 标题右侧会持续刷新当前阶段耗时，超长内容会自动折叠
- 执行中可使用 `Ctrl+C` 取消当前 prompt

## 用法

```bash
# 初始化配置
go run . --init-config

# 进入交互会话
go run .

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
- `internal/application/agent/`：代理循环（模型响应 -> 工具执行 -> 回填工具结果）与工具 hook 事件
- `internal/infrastructure/deepseek/`：DeepSeek Chat Completions 适配
- `internal/infrastructure/shelltools/`：终端工具执行器
- `internal/ui/runtime/`：Bubble Tea 执行期工具面板
- `internal/config/`：配置加载与校验

## 检查

```bash
go test ./...
```
