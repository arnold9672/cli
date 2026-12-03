# 工作地图使用指南

`memory +get` 接受 `--memory-key work_map`，以当前飞书用户身份读取工作地图。所需 scope 为 `memory:hub`。

## 安装和授权

首次安装、工作地图独立入口升级、授权和后续更新的命令见 [README](./README.md)。发布仓库为 `arnold9672/cli`，分支为 `codex/work-map-only`。安装、更新和卸载管理工作地图自己的目录和 `work-map` Skill，Memory 通用版由 `lark-memory-cli` 及 `jhn_memory` 分支独立管理。

安装后执行 `lark-work-map-cli memory --help`，Memory 域应只列出 `+get`。重开 Codex 或其他 Agent 会话后，工作地图专用的 `work-map` Skill 生效。可以询问“我手上有哪些项目”“这个项目我负责什么”，或显式使用 `$work-map`。

## 从根图定位项目

```bash
lark-work-map-cli memory +get --memory-key work_map --as user
```

省略 `--sub-key` 时，`data.payload` 是根图 Markdown。对项目盘点、任务归属和相关资料定位，先读根图，再用正文选取需要展开的项目或工作流。已有明确的飞书资料链接时，可直接用 `lark-cli` 读原文。

## 展开子图

把根图里的 `node_id` 原样传入。旧图以 `[P1]` 等编号标项目时，从根图自己的引用表取对应键。

```bash
lark-work-map-cli memory +get --memory-key work_map --as user \
  --sub-key '<根图中的项目 node_id>' --sub-key '<根图中的工作流 node_id>'
```

上面的两个值是占位符，执行时替换为本次根图中实际存在的标识。只需要一张子图时传一个 `--sub-key` 即可。

- 重复传 `--sub-key`，每次最多读取 50 项。键是由字母、数字、下划线或连字符组成的相对路径，最多 6 层。
- `data.items` 按请求顺序返回，即使只传一个键也使用数组。每项用 `ok` 判断成功情况。任一项失败时退出码非零，标准输出仍保留各项结果。
- 子图找不到时重新读取一次根图核对键。只重试错误标为 `retryable: true` 的请求，并遵循 `retry_after_seconds`。
- 在引用所在页查原文参数。例如文档用 `token`，会话用 `chat_id`，会议用 `meeting_id`，再交给 `lark-cli`。同一批子图各自有独立引用表。

## 请求与排查

| 设置 | 默认值与行为 |
|---|---|
| `--memory-key` | 必填，值为 `work_map` |
| `--payload-mode` | `node` |
| `--format` | `json` |
| `x-tt-env` | `ppe_memory_build_283`，可通过非空 `LARKSUITE_CLI_MEMORY_TT_ENV` 覆盖 |

工作地图由服务端选择默认变体，根图和子图使用相同的泳道。`--dry-run` 展示请求体和泳道。根图失败和批量请求整体失败通过标准错误返回。响应格式校验失败时，检查 `error.log_id`。

## Markdown 引用示例

```markdown
查项目进展或负责人，展开项目，node_id 为 `projects/map-protocol`。
核对接口字段，读《工作地图读取协议》[D01]。

## 引用

| 编号 | 类型 | 读取参数 |
| --- | --- | --- |
| D01 | doc | doc_type=docx, token=<文档 token> |
```

每个引用只在所在页有效。生成页面时，检查编号是否唯一、类型和标识是否齐全。
