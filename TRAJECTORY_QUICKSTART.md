# trajectory-cli 快速上手

查本人一页轨迹用 `query`，导出全部分页用 `download`。仅连接飞书 PRE 和 `ppe_trajectory_real_time` 泳道。

## 1. 安装与授权

macOS / Linux 需要 Git、Go 1.23+ 和已配置的 [lark-cli](https://github.com/larksuite/cli)。已安装并授权可直接跳到第 2 步。

```sh
git clone --depth 1 -b jhn_trajectory https://github.com/arnold9672/cli.git trajectory-src
(cd trajectory-src && GOBIN="$HOME/.local/bin" go install -mod=readonly ./cmd/trajectory-cli)
export PATH="$HOME/.local/bin:$PATH"
trajectory-cli --help
lark-cli auth status
```

复用 lark-cli 的用户登录态。缺少授权时由本人执行 `lark-cli auth login --scope "memory:hub"`。按邮箱下载时再加通讯录权限，使用 `--scope "memory:hub contact:user:search"`。多应用时给两个 CLI 传相同的 `--profile`。

## 2. 查询与下载

按需修改日期。含开始、不含结束，超过 7 天自动串行分段。来源可选 `im`（消息）、`doc`（文档）、`vc`（会议）。默认只取元数据，加 `--content` 获取有权查看的正文。

```sh
START='2026-12-21T00:00:00+08:00'
END='2026-12-22T00:00:00+08:00'

# 查询本人，输出 JSON
trajectory-cli query --start "$START" --end "$END" --sources im --page-size 20

# 下载本人，输出到当前目录下的新目录
trajectory-cli download --start "$START" --end "$END" --sources im,doc,vc --content --output ./my-export

# 下载同租户同事的轨迹（仅支持 BOE 环境和管理员授权租户）
# 将示例邮箱替换为同事的邮箱或当前应用下的 OpenID
trajectory-cli download --start "$START" --end "$END" --sources im --user colleague@example.com --output ./team-export
```

下载本人轨迹无需加入白名单。下载他人轨迹时，操作人须在下载白名单内并获得跨人授权。加 `--dry-run` 可离线预览参数，邮箱不会实际解析。

## 3. 读取结果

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

## 4. 按邮箱查询 Memory Graph

同一个 `jhn_trajectory` 分支也包含 `lark-memory-cli`。在前面克隆的目录编译即可：

```sh
(cd trajectory-src && go build -mod=readonly -o ./bin/lark-memory-cli .)
END_SEC=$(date +%s)
./trajectory-src/bin/lark-memory-cli memory +graph-range --as user \
  --user colleague@example.com --start-time-sec "$((END_SEC - 3600))" \
  --end-time-sec "$END_SEC" --format ndjson
```

将邮箱换为同租户用户的完整邮箱。邮箱查询需要 `memory:hub` 和 `contact:user:search` 两个 scope，在 PRE 的 `ppe_trajectory_real_time` 泳道执行，跨人访问须经管理员授权。`--as user` 使用当前登录人的身份。省略 `--user` 查询本人。时间按 Unix 秒传入，总范围最多 7 天。加 `--dry-run` 可预览邮箱解析和各时间窗的请求。
