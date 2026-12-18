# 选型依据
[Codex CLI](https://learn.chatgpt.com/docs/non-interactive-mode) 提供应答 Schema 和事件流，须额外限制工具。[Agents SDK](https://openai.github.io/openai-agents-python/running_agents/) 提供 Runner、会话和轮次管理，禁用外发跟踪。Go 使用 [Responses 工具调用](https://developers.openai.com/api/docs/guides/function-calling) 独立循环，便于接入既有服务。先比较同一模型与工具，不预判准确率。
