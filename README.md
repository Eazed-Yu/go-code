# go-code

`go-code` 是一个在终端中运行的中文 AI 编程助手，基于 `Go + Cobra + Bubble Tea + Viper + DeepSeek(OpenAI 兼容接口)` 实现。

它的目标不是只回答问题，而是在终端里完成真实工作，例如查看项目结构、执行命令、切换目录和编辑文件。

## 主要能力

- 交互式终端会话
- 非交互单次执行
- 实时工具调用面板
- 真实 shell 命令执行
- 工作目录切换
- 基于字符串匹配的文件编辑
- 可配置的系统提示词、模型和超时参数

当前内置工具：

- `run_command`
- `set_working_directory`
- `edit_file`

## 快速开始

要求：

- Go 1.25 或更高版本
- 可用的 DeepSeek / OpenAI 兼容接口地址
- 对应 API Key

初始化配置文件：

```bash
go run . --init-config
```

编辑 `.go-code.yaml`，填入可用配置后启动：

```bash
go run .
```

非交互执行：

```bash
go run . -p "先查看项目结构，再运行测试并修复失败项"
```

## 使用方式

进入交互模式后，直接输入自然语言任务即可。

示例：

```text
检查当前 Go 项目的测试失败原因
```

```text
查看配置文件，并把日志级别改成 debug
```

```text
先列出目录结构，再解释 main.go 的入口逻辑
```

## 交互命令

- `/cwd` 查看当前工作目录
- `/paste` 进入多行输入模式
- `/end` 在多行模式中提交
- `/cancel` 在多行模式中取消
- `/help` 查看帮助
- `/exit` 退出程序

## 界面说明

默认交互模式使用 Bubble Tea 渲染终端界面，重点展示两类信息：

- 工具执行区：显示最近工具调用、状态、耗时和输出摘要
- 回复区：显示模型回复正文和当前运行状态

键位：

- `Ctrl+C` 取消当前执行
- `↑ / ↓` 切换工具记录
- `Enter` 展开或折叠工具详情

## 配置

参考文件：

- `configs/config.example.yaml`
- `.go-code.yaml`

示例配置：

```yaml
app:
  name: "go-code"
  env: "dev"

log:
  level: "info"

assistant:
  system_prompt: |
    你是一个在终端中工作的中文编码助手。
    优先通过命令完成真实操作，避免空泛建议。
  max_history: 20
  temperature: 0.2
  max_tokens: 2048
  max_tool_rounds: 50
  tool_timeout_sec: 120
  max_output_chars: 12000

deepseek:
  base_url: "https://api.deepseek.com"
  api_key: "replace-with-your-deepseek-api-key"
  model: "deepseek-chat"
  request_timeout_sec: 120
```

常用配置项：

- `assistant.system_prompt`：系统提示词
- `assistant.max_history`：保留的上下文消息数量
- `assistant.max_tool_rounds`：单轮任务中允许的工具调用回合数
- `assistant.tool_timeout_sec`：工具执行超时
- `assistant.max_output_chars`：工具输出最大保留长度
- `deepseek.base_url`：兼容 OpenAI Chat Completions 的接口地址
- `deepseek.api_key`：API Key
- `deepseek.model`：模型名

也支持通过环境变量覆盖，前缀为 `GOCODE_`，例如：

```bash
GOCODE_DEEPSEEK_API_KEY=your-key
```

## 项目结构

```text
cmd/                               CLI 入口
configs/                           配置示例
internal/application/agent/        Agent 循环与工具调度
internal/config/                   配置加载与校验
internal/infrastructure/deepseek/  大模型客户端
internal/infrastructure/shelltools/终端与文件工具执行器
internal/ui/runtime/               终端运行时界面
```

## 本地开发

运行测试：

```bash
go test ./...
```

格式化代码：

```bash
gofmt -w .
```

## 注意事项

- `.go-code.yaml` 已在 `.gitignore` 中，默认不会被提交
- 工具会执行真实命令，请在可信项目目录中使用
- 文件编辑工具按文本匹配替换，不是 AST 级别重写

