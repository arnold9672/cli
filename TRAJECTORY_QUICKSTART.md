# 轨迹与 Memory Graph CLI 快速上手

`trajectory-cli` 查询或下载用户行为轨迹；`lark-memory-cli` 查询指定时间内的 Memory Graph 节点和边。两个工具一起安装，复用同一个 `lark-cli` 用户登录态。

## 1. 安装与授权

macOS / Linux 需要 Git、Make、Go 1.23+ 和已配置的 [lark-cli](https://github.com/larksuite/cli)。

```sh
git clone --depth 1 -b jhn_trajectory https://github.com/arnold9672/cli.git trajectory-src
make -C trajectory-src install-trajectory-tools
export PATH="$HOME/.local/share/trajectory-tools/bin:$PATH"
trajectory-cli --help
lark-memory-cli memory +graph-range --help
```

已有该分支的本地副本时，在仓库执行 `git pull --ff-only && make install-trajectory-tools` 即可同时升级。新终端也要设置上述 `PATH`。用 `lark-cli auth status` 检查登录态；需要授权时由本人执行 `lark-cli auth login --scope "memory:hub"`。按姓名或邮箱查人时改用 `--scope "memory:hub contact:user:search"`。使用多个 profile 时，登录和查询使用同一 `--profile`。

## 2. 命令与参数

下面的命令都取最近一小时。将 `张三` 或 `colleague@example.com` 换为已获授权的同租户同事姓名或邮箱。

```sh
END_SEC=$(date +%s)
START_SEC=$((END_SEC - 3600))
START_MS=$((START_SEC * 1000))
END_MS=$((END_SEC * 1000))

# 查本人一页轨迹（JSON）
trajectory-cli query --start "$START_MS" --end "$END_MS" --sources im --page-size 20

# 下载本人轨迹及可见正文到新目录
trajectory-cli download --start "$START_MS" --end "$END_MS" --sources im,doc,vc --content --output ./my-export

# 下载已获授权的同租户同事轨迹
trajectory-cli download --start "$START_MS" --end "$END_MS" --sources im --user colleague@example.com --output ./team-export

# 邮箱搜不到时，可直接按姓名下载
trajectory-cli download --start "$START_MS" --end "$END_MS" --sources im --user_name "张三" --output ./name-export

# 按姓名查 Memory Graph
lark-memory-cli memory +graph-range --as user --user_name "张三" \
  --start-time-sec "$START_SEC" --end-time-sec "$END_SEC" --format ndjson
```

**遇到重名怎么办？** 两个命令都只在结果完整、仅有一人且姓名精确匹配时自动继续。重名、仅模糊匹配或还有下一页时，CLI 退出并在 stderr 的 `error.candidates` 列出可见候选（退出码 10）。请让用户按姓名、部门或邮箱确认，再把原命令的 `--user_name "张三"` 换成 `--user <open_id>`，保持同一 `--profile`。不要默认选第一人。`error.has_more=true` 时可输入更完整的姓名缩小范围。没有可用候选时停止，不会改查本人。

| 参数 | 轨迹 `query` / `download` | Memory `+graph-range` |
| --- | --- | --- |
| 时间 | `--start` / `--end`：RFC3339 或 Unix **毫秒**，含开始、不含结束；超过 7 天自动串行分段。 | `--start-time-sec` / `--end-time-sec`：Unix **秒**，一次命令最多 7 天。 |
| 身份与目标 | `query` 只查本人。`download` 默认本人，可用 `--user_name` 指定姓名或 `--user` 指定邮箱或当前应用的 OpenID。 | `--as user` 使用登录人身份。目标参数与 `download` 相同，省略时查本人。 |
| 内容与输出 | `--sources` 可选 `im`（消息）、`doc`（文档）、`vc`（会议）；默认元数据，`--content` 取可见正文。`query` 用 `--page-size` 指定页大小，`download` 用 `--output` 指定新目录。 | `--format ndjson` 按行输出，便于 Agent 处理；也可用 `--format json`。 |
| 预览 | `--dry-run` 离线预览请求。 | `--dry-run` 预览姓名或邮箱解析步骤和分窗请求。 |

`--user_name` 与 `--user` 不能同时使用。轨迹命令和指定目标的 Graph 查询连接飞书 PRE 的 `ppe_trajectory_real_time` 泳道。Graph 未指定目标时沿用原有路由。本人查询及下载无需跨人白名单；访问他人数据要求同租户、管理员授权且操作人已加白。跨人轨迹下载仅支持 BOE 环境和管理员授权租户。

## 3. 轨迹结果与字段

一条轨迹记录一次用户行为。`query` 返回的记录在 `data.items[]` 中。`download` 成功后，记录写入 `items.jsonl`，每行一个 JSON 对象。

### 轨迹字段

| 字段 | 含义 |
| --- | --- |
| `trajectory_id` | 轨迹事件的稳定标识。多次拉取同一时间段时，可用它对事件去重。 |
| `source` | 行为来源。`im` 为消息，`doc` 为文档，`vc` 为会议。 |
| `entity_type` | 行为作用的对象类型，如 `MESSAGE`（消息）、`DOCX`（文档）、`MEETING`（会议）。 |
| `action` | 用户做了什么。消息常见 `READ`（阅读）、`SEND`（发送）、`REPLY`（回复）、`REACTION`（表情回应）。文档常见 `READ`、`EDIT`（编辑）。会议常见 `PARTICIPANT_JOIN`（入会）、`PARTICIPANT_LEAVE`（离会）。 |
| `create_time_ms`、`update_time_ms` | 轨迹事件的创建时间和更新时间，均为 Unix 毫秒时间戳。 |
| `title` | 文档标题或会议主题，有值时返回。 |
| `contents[]` | 加 `--content` 时返回的可见正文片段。按数组顺序读取。`kind` 表示类型，如 `message`（消息）、`block`（文档块）、`discussion`（文档讨论）。`text` 是片段文本。文档编辑可能附带编辑前的 `before_text`。`truncated=true` 表示该片段已截断。 |
| `pack_status`、`pack_reason` | 该条轨迹的正文获取状态及可选原因。常见状态有 `not_requested`（未请求正文）、`success`（获取成功）、`partial`（部分可用）、`unavailable`（不可用）、`failed`（获取失败）。 |

下面是一条虚构的消息轨迹。`action=READ` 表示用户读到了 `text` 中的消息。查找用户主动发送的消息时，用 `action=SEND` 筛选。

```json
{
  "trajectory_id": "example-event-id",
  "source": "im",
  "entity_type": "MESSAGE",
  "action": "READ",
  "create_time_ms": 1797984000000,
  "update_time_ms": 1797984000000,
  "pack_status": "success",
  "contents": [
    { "kind": "message", "text": "周四下午一起过一下方案。" }
  ]
}
```

### 判断数据是否取全

- **查询**　只要 `data.has_more=true`，即使本页 `items` 为空，也要保留原参数，用 `--page-token` 传回 `data.page_token`。单条轨迹若有 `content_page_token`，用 `--content-page-token` 单独续取该条正文。
- **下载**　退出码为 0 时读取 `items.jsonl`。在 `manifest.json` 中，`count` 是已写入的记录数，`pagination_finished` 表示是否翻完列表，`coverage=unknown` 表示数据覆盖范围尚未核实。
- **导出不完整**　查看 stderr 和清单中的 `first_coverage_gap`、`content_gaps`（请求正文后，正文状态未达到 `success` 的记录数）及 `last_log_id`。已写入的记录保存在 `items.partial.jsonl`。若缺口原因为 `waiting_partition`，说明相应数据尚未就绪，此时 0 条不能作为用户没有活动的依据。重试请换新目录。

## 4. Graph 字段速查

`+graph-range --format ndjson` 每行一个时间窗。`data.start_time_sec`、`data.end_time_sec` 是 Unix 秒，含开始、不含结束。图在 `data.data` 下：

| 字段 | 怎么读 |
| --- | --- |
| `nodes[]` | 图中的对象。`node_type`：`1` 会话（日）、`2` 文档（日）、`3` 会议、`4` 用户。会话日节点数不等于消息条数。 |
| `node_id` / `source_id` / `root_id` | `node_id` 用于连接边；`source_id` 指向来源对象；`root_id` 用于向外查一跳。 |
| `edges[]` | 每条边读作 `from_node_id` → `relation_type` → `to_node_id`，两端对应 `node_id`；`edge_id` 标识这条关系。 |
| `event_time_sec` / `graph_date` | 事件发生时间（Unix 秒）／节点归属日期。 |
| `detail.markdown` / `detail.source[]` | 节点或边的可选正文／来源引用。要判断“谁做了什么”，读正文；仅凭关系类型不能确定操作者。 |

下面将一条虚构记录展开为多行 JSON，实际 NDJSON 输出仍是一行一条记录。示例中，`chat-day-1` 是会话日节点，`doc-day-1` 是文档日节点。两者之间的 `im_doc_share` 表示该文档在会话中被分享；这条样例没有记录分享人。

```json
{
  "ok": true,
  "identity": "user",
  "data": {
    "window_index": 1,
    "start_time_sec": 1797984000,
    "end_time_sec": 1797987600,
    "data": {
      "nodes": [
        {
          "node_id": "chat-day-1",
          "node_type": 1,
          "source_id": "chat-demo",
          "event_time_sec": 1797984300
        },
        {
          "node_id": "doc-day-1",
          "node_type": 2,
          "source_id": "doc-demo",
          "event_time_sec": 1797984300
        }
      ],
      "edges": [
        {
          "edge_id": "edge-1",
          "from_node_id": "chat-day-1",
          "relation_type": "im_doc_share",
          "to_node_id": "doc-day-1",
          "event_time_sec": 1797984300,
          "detail": {
            "markdown": "群里分享了《项目计划》。",
            "source": [
              {
                "entity_type": "doc",
                "entity_id": "doc-demo",
                "doc_title": "项目计划"
              }
            ]
          }
        }
      ]
    }
  }
}
```
