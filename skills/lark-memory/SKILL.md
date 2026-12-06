---
name: lark-memory
version: 0.1.10
description: "Route requests for long-term context, preferences, history, and Memory Graph. Use the work map when asked to open it, list the user's projects, identify which project a task belongs to, or locate project materials missing from the conversation."
metadata:
  requires:
    bins: ["lark-memory-cli"]
  cliHelp: "lark-memory-cli memory --help"
---

# Memory Hub

**CRITICAL — 开始前 MUST 先用 Read 工具读取 [`../lark-shared/SKILL.md`](../lark-shared/SKILL.md)，其中包含认证、权限处理。**

## 何时使用

使用本 skill：

- 用户提到 memory、记忆、偏好、长期上下文、历史决策、项目背景。
- 用户想梳理手上的项目、确认一件事归哪个项目，或找回项目的设计稿、讨论和会议出处。
- 当前任务缺少用户长期偏好、团队约定或历史背景，且这些信息不应从实时系统推断。
- 需要先发现有哪些可读 memory，再按最小必要原则读取其中一个。

不要使用本 skill：

- 查询最新事实、代码当前状态、线上事故、实时配置、价格、排期或权限状态。
- 替代代码搜索、日志、文档、接口测试或真实系统返回。
- 批量倾倒所有 memory 内容，或把 memory 原文写入仓库、日志、临时文档。

## 命令路由

- 用户显式选择 `memory-list`、`memory-get`、`memory-graph-range`、`memory-graph-one-hop`、
  `memory-graph-search` 或 `memory-writing-style` 时，优先遵循对应的命令 skill；本 skill 仅作为总路由和共享契约。
- 用户说“打开工作地图”“我手上有哪些项目”，或回答问题需要先定位所属项目、找到缺少的项目材料时，直接用 `memory +get --memory-key work_map` 读根图。后续按 [memory-get](../memory-get/SKILL.md) 选择子图或原文。
- 用户给了文档链接、会话或会议 ID，让你总结或核对内容时，直接用对应的飞书工具读原文。如果当前对话已经有回答所需的事实，直接使用。
- 用户想看有哪些记忆时，用 `memory +list` 返回目录。需要读取普通记忆时，已知 key 就用 `+get`，未知则先按目录的 `name`、`description` 选择。
- 仅当用户明确要求查询历史 Memory Graph 节点或边时使用 `memory +graph-range`；不得用
  `+list` / `+get` 替代 Graph 查询。
- `memory +graph-query` 已移除；所有调用必须使用 `memory +graph-range`。
- 已知可靠的 NodeType + RootID，需要沿 Graph 查看直接关联内容时使用 `memory +graph-one-hop`；
  不得用 SourceID 猜 RootID，不得由 CLI 自动循环多跳。
- 用户选择 `memory-graph-search` 或输入 `memory graph search <query>` 时，改用独立的
  `memory-graph-search` skill。
- 用户显式选择 `memory-writing-style` 时，将其名称后的文本作为写作请求。用户要求按自己的风格总结、写作或改写时也用这个 Skill。例如“按我的风格写项目周报”，项目事实已经给齐就直接写；还需梳理涉及哪些项目或找材料时，再读工作地图。

## 普通 Memory 的 List/Get 流程

1. 需要发现 key 或查询可用 variant 时，先列出当前用户可见的 memory：

```bash
lark-memory-cli memory +list --as user --format json
```

2. 从返回的 `memories[].memory_key` 中选择最小必要项，并按 `variants` 选择读取版本：

   - 如果 `variants` 中存在 `agentic_v1`，优先读取 `agentic_v1`。
   - 如果不存在 `agentic_v1`，读取 `default_variant_key`；如果该字段为空，再不传 `--variant-key` 走服务端默认值。

3. 读取单个 memory：

```bash
lark-memory-cli memory +get --memory-key <memory_key> --variant-key <variant_key> --as user --format json
```

普通 Memory 的 `+get` 默认使用 `--payload-mode full`。如只需要元信息或摘要，可以显式传：

```bash
lark-memory-cli memory +get --memory-key <memory_key> --payload-mode summary --as user --format json
lark-memory-cli memory +get --memory-key <memory_key> --payload-mode metadata --as user --format json
```

4. 只使用与当前任务相关的字段；最终回答里不要无关复述 memory 内容。

## 命令

| 目标 | 命令 |
|---|---|
| 列出可见 memory | `lark-memory-cli memory +list --as user --format json` |
| 获取 memory 详情 | `lark-memory-cli memory +get --memory-key <key> --as user --format json` |
| 获取指定 variant | `lark-memory-cli memory +get --memory-key <key> --variant-key <variant> --as user --format json` |
| 获取并应用个人写作风格 | `lark-memory-cli memory +writing-style --as user --format json` |
| 查询历史 Graph | `lark-memory-cli memory +graph-range --start-time-sec <start> --end-time-sec <end> --as user --format ndjson` |
| 查询一跳关系 | `lark-memory-cli memory +graph-one-hop --root '<node_type>:<root_id>' --hop <1-10> --as user --format json` |
| 实时 9 源图谱扫描 | `lark-memory-cli memory +live-scan --today --as user --format json` |
| 实时节点/边详情 | `lark-memory-cli memory +live-detail --id '<node_id>' --body --as user --format json` |
| 实时一跳邻居扩展 | `lark-memory-cli memory +live-neighbors --id '<node_id>' --today --as user --format json` |
| 调试请求结构 | 在上述命令后追加 `--dry-run` |

## 权限与身份

- 只使用 user 身份：`--as user`。
- 基础 Memory/Graph 命令必需 scope：`memory:hub`。
- 实时图谱命令（`+live-scan` / `+live-detail` / `+live-neighbors`）支持 9 个来源（`approval`、`base`、`calendar`、`doc`、`im`、`mail`、`meeting`、`sheets`、`task`）：
  - `im` / `doc` / `meeting` 走内部通道，只需 `memory:hub`；
  - 其余 6 源需要对应的最小只读 user scope；执行 `lark-memory-cli auth login --domain memory` 可一键拉齐全部 18 项权限。
  - `+live-scan` 建议优先使用 `--today` 或短时间窗（1～7 天），按需传 `--sources` 收敛耗时与所需权限，并用 `--max-pages` 控制自动翻页上限；注意检查返回结果中的 `source_status.<source>.status`（`ok`/`failed`/`skipped`），单源失败时不得把结果当全量成功。
- 如果报 scope 或登录问题，按 `lark-shared` 的用户授权恢复流程处理；不要切到 bot。

## 输出使用规则

- `+list` 重点读取：`memories[].memory_key`、`name`、`variants`、`default_variant_key`、`status`、`description`、`showcase`。
- 普通 Memory 的 variant 依次选 `agentic_v1`、`default_variant_key`、服务端默认值。工作地图默认使用 `4`，可通过 `--variant-key` 覆盖。
- 普通 Memory 的 `+get` 重点读取：`memory_key`、`variant_key`、`status`、`payload_type`、`payload`、`metadata`。
- `payload` 可能是 JSON 字符串，具体结构由 `payload_type` 决定；不要在 CLI 层假设统一 schema。
- `status != ready` 时，不要把内容当作完整事实使用，应向用户说明 memory 尚未就绪或读取失败。

## Graph 查询契约

- 只查询当前登录用户。“我的 Graph”直接使用当前登录身份；请求体中的 `user_id` 自动使用登录态
  `open_id`。不接受 UID，不做 UID/open_id 转换，也不依赖通讯录；不得查询或尝试推断其他用户。
- 登录态缺少有效 `open_id` 时，提示用户执行
  `lark-memory-cli auth login --scope "memory:hub"`，不要向用户索取 `user_id`。
- 时间范围是 Unix 秒半开区间 `[start_time_sec, end_time_sec)`，须满足
  `0 < end-start <= 604800`。超过七天时请用户缩小范围，不要自行截断。
- CLI 从精确起点拆成连续、最多 `86400` 秒的窗口，最多七个窗口并发请求。每个窗口对
  API code `2200`、任何 typed network 错误（即使 `Retryable=false`）或其他 retryable 错误按固定
  `200ms` 间隔最多调用三次；context cancel/deadline、auth、permission、validation 与
  content safety 错误即使标记为 `Retryable` 也不重试。输出仍严格按时间顺序返回。追加 `--dry-run` 会生成全部窗口
  请求计划，唯一硬保证是不会调用 Graph API。命令仍会加载身份/配置，并尝试执行 token/scope 预检；
  预检可能刷新凭证或访问非 Graph 认证端点。dry-run 成功不证明 user token、所需 scope 或真实 Graph API 调用可用。
- 输出仅支持 `json`、`ndjson`、`pretty`；`table`、`csv` 和 `--jq` 不适用于 Graph 流式输出。
- Agent 优先使用 `--format ndjson`，只消费完整行，并始终检查进程退出状态。最早失败窗口会使命令整体
  以非零状态退出；已输出行只是它之前连续成功的有效但不完整前缀，更晚的窗口即使已请求成功也绝不渲染。
  必须明确标注“部分/不完整”，不得声称全范围成功。

## OneHop 契约

- NodeType 编号：IM_DAY=1、DOC_DAY=2、MEETING=3、USER=4、CALENDAR=5；当前目标过滤只支持 1、2、3。
- 只有已经确认 NodeType + RootID 时才能调用；`--root` 格式为 `<node_type>:<root_id>`，可重复。
- `--lookback-days` 默认 7，表示截至执行时刻的完整滚动窗口；一次命令只发送一次 OneHop 请求，
  不切成 24 小时窗口，不自动继续下一跳。
- `--hop` 必填且只能为 1～10，用于标识 Agent 当前探索层数；API 本身每次仍只查询一跳。
- 输出只使用 `json` 或 `pretty`；需要机器处理时使用 `json`。
- USER（4）不能作为 Root 或目标类型，CALENDAR（5）尚未支持作为 Root 或目标过滤。未显式传
  `--node-type` 时不发送 `filters.node_types`；返回后再删除 USER 节点和与其相连的边。
- `expanded_from` 表明结果来自哪个请求 Root、实际上游 NodeID 和关系边；多来源必须全部保留。
  `expandable=false` 表示节点没有可靠 RootID，禁止用 SourceID 代替。
- 检查 `meta.filtered_user_node_count`、`meta.filtered_user_edge_count`、`meta.node_count`、
  `meta.edge_count`、`meta.detail_bytes`、`meta.took_ms`、`meta.trace_id` 和 `meta.log_id`。
- CLI 不截断结果。下游失败、超时、413 或响应结构异常时，不得把已有内容当完整成功结果。

## 安全规则

- 最小读取：按任务选择一个相关入口。工作地图直接读根图；普通记忆按需查目录；明确的 Graph 查询按上述契约执行。
- 最小披露：只在答案里使用必要结论，不展开无关原文。
- 不写入：除非用户明确要求，不把 memory 或 Graph 详情保存到代码、文档、日志或长期存储。
- Graph 详情不得批量复述，只披露完成当前任务所必需的信息。
- 不当实时真相：memory 只代表历史上下文，不能覆盖当前代码、文档、日志、接口和用户最新指令。
