# trajectory-cli 联调说明

首次使用请看 [安装与使用速查](TRAJECTORY_QUICKSTART.md)。

本地分支 `jhn_trajectory` 基于 `jhn_memory`。新命令独立构建，复用 lark-cli 的用户登录态，不需要安装或覆盖原有二进制。

```sh
go build -mod=readonly -o ./bin/trajectory-cli ./cmd/trajectory-cli
./bin/trajectory-cli --help
```

先用 lark-cli 登录已开通 `memory:hub` 的应用。登录态缺少权限时，执行 `lark-cli auth login --scope "memory:hub"`。使用多个应用时，两边指定相同的 `--profile`。轨迹命令仅使用用户身份，服务端继续校验 scope、灰度和下载权限。

## 路由限制

所有轨迹页（含正文续页）都使用 `POST https://open.feishu-pre.cn/open-apis/search/v2/memory_hub/trajectory_query`。固定请求头为 `X-Use-PPE: 1`、`X-TT-Env: ppe_trajectory_real_time`、`X-Schedule-Vdc: hl`。不接受 URL、泳道、身份或自定义请求头参数，不跟随重定向，不自动切换域名或改用其他 RPC。登录、令牌续期沿用 lark-cli 原有鉴权流程。客户端能限制发出的请求，服务端后续 RPC 的实际泳道需用 LogID 核实。

## 查询本人

```sh
./bin/trajectory-cli query --sources im \
  --start 2026-12-21T00:00:00+08:00 --end 2026-12-22T00:00:00+08:00 \
  --page-size 20
```

- 传 `--dry-run` 可查看请求，不读凭证、不访问网络、不创建文件。超过 7 天时，预览的 `body` 是本次首个请求，`window_count` 是原始时间范围的总窗口数。预览含显式输入的目标和分页参数，请勿转发含真实令牌的输出。
- 起止时间也支持 13 位 Unix 毫秒。时间范围左闭右开。每次请求最多 7 天（168 小时），更长的范围由 CLI 从起点向后串行分窗，最后一段按实际剩余时长请求。总范围可以超过 31 天。每页 1 到 100 条，默认 20。可用 `--actions`、`--entity-types` 传逗号分隔的过滤条件。
- 查询默认来源为 `im,doc,vc`，一次返回一页。读取 `data.items` 和 `data.log_id`。当 `data.has_more` 为真，下一次保留原参数，加 `--page-token` 传入 `data.page_token`，即使当前页为空也需继续。
- 默认不请求正文。显式传 `--content` 后，若某条有 `content_page_token`，保留原筛选和正文开关，用 `--content-page-token` 续取该条，不带列表游标。
- 查询只支持本人。一个窗口结束时，若本页还有余量，CLI 会继续从后续窗口取数。每页最多返回 `--page-size` 条，是否继续以 `has_more` 为准。跨窗口时 `log_id` 对应最后一次请求，`source_statuses` 按请求顺序追加。
- 跨窗口续页请保留原始起止时间、筛选条件、每页条数和正文开关，原样传回 CLI 输出的列表或正文令牌。此前直接由服务端签发的超过 7 天的旧游标需从首屏重新查询。

例如查询 15 天的轨迹，CLI 依次处理 7 天、7 天和 1 天。加上 `--dry-run` 可查看首个窗口和窗口数。

```sh
trajectory-cli query --sources im --start 2026-12-07T00:00:00+08:00 \
  --end 2026-12-22T00:00:00+08:00 --page-size 20 --dry-run
```

## 下载

```sh
./bin/trajectory-cli download --sources im,doc \
  --start 1797782400000 --end 1797868800000 --output ./export-self

./bin/trajectory-cli download --sources im --user ou_example_target \
  --start 1797782400000 --end 1797868800000 --output ./export-target --dry-run
```

也可以直接指定同租户同事的邮箱。请用实际地址替换示例值。

```sh
trajectory-cli download --user colleague@example.com --sources im \
  --start 2026-12-21T00:00:00+08:00 --end 2026-12-22T00:00:00+08:00 \
  --output ./export-colleague
```

下载必须显式提供来源。未指定目标时下载本人轨迹，无需加入白名单。`--user` 接受邮箱或当前应用下的 OpenID（`ou_...`）。

下载他人轨迹仅支持 BOE 环境和管理员授权租户。服务端会校验操作人与目标用户是否在同一租户、操作人是否在下载白名单内并具备跨人授权。不得将目标身份用作登录身份。

- 姓名和邮箱模式额外需要用户权限 `contact:user:search`。CLI 使用同一 profile 和用户身份，在相同 PRE 域名及 PPE 泳道调用 `POST /open-apis/contact/v3/users/search`。邮箱按普通邮箱或企业邮箱完整匹配，忽略大小写。每次下载只解析一次，所有窗口和续页复用该 OpenID。
- 按姓名搜索可将 `--user colleague@example.com` 替换为 `--user_name "张三"`。只在结果完整且唯一一人姓名精确匹配时继续。需确认时返回退出码 10 及 `error.candidates`，不创建目录。用户确认后改用 `--user <open_id>` 重试，不要同时传两个参数。
- 若查询结果不完整、无法确认同租户、未匹配或匹配了多个用户，CLI 会停止，不会退回本人。可改用当前 profile 取得的 OpenID。其他应用提供的 OpenID 可能触发 `99992361 open_id cross app`。
- 姓名和邮箱模式下 `--dry-run` 只显示解析步骤和占位符 `<resolved_open_id>`，不会访问通讯录或验证目标身份。

指定当前工作目录下尚不存在的相对目录。目录权限为 0700，文件权限为 0600。命令逐窗串行处理，每个窗口自动翻完所有页后再进入下一个窗口，所有窗口按顺序写入同一份 JSONL，CLI 逐条保留服务端返回的记录。开启 `--content` 后独立续取每条的正文。

- 成功时读取 `items.jsonl` 和 `manifest.json`。清单内的 `pagination_finished` 只表示分页结束。未核实的覆盖范围为 `unknown`。
- 发现缺口、无效游标或请求失败时命令非零退出。请求失败时停止后续窗口。已写入的记录保存在 `items.partial.jsonl`。检查 stderr 的错误码、LogID 和清单，重试请换新目录。不要提交导出数据。
- 来源或覆盖范围不完整时，清单的 `first_coverage_gap` 记录首个缺口的来源、状态、LogID 及接口返回的动作和原因。例如当天 IM 返回 `waiting_partition` 时，0 条结果仍需等待分区就绪后复查。
- `download` 走专用的 `DownloadTrajectory`，`query` 仍走 `QueryTrajectory`。开启 `--content` 后服务端会补齐文档和会议详情，CLI 导出接口允许的文本。服务端可能缩小每页条数，CLI 会按 `has_more` 续取。切换前的下载游标已失效，请使用新目录重新下载。

## 验证

```sh
go test ./cmd/trajectory-cli ./tests/cli_e2e/trajectory
go vet ./cmd/trajectory-cli ./tests/cli_e2e/trajectory
```

真实请求需显式设置 `TRAJECTORY_LIVE_MODE=query` 或 `download`，同时指定 `TRAJECTORY_START` 和 `TRAJECTORY_END`，运行 `go test -count=1 ./tests/cli_e2e/trajectory -run TestLiveSelf`。只使用当前登录人的 IM 数据，下载文件随测试临时目录清理。测试本人邮箱路径时，另设 `TRAJECTORY_SELF_EMAIL` 为本人邮箱并使用下载模式。测试姓名路径时改设 `TRAJECTORY_SELF_NAME` 为本人唯一全名。

要验证跨窗查询，设置 `TRAJECTORY_LIVE_MODE=windows` 和 RFC3339 格式的 `TRAJECTORY_START`，运行 `go test -count=1 ./tests/cli_e2e/trajectory -run TestLiveQueryWindows`。测试对比本人连续 8 天的会议离会事件和分别请求 7 天、1 天的结果，两个窗口都有数据且合计不超过 100 条时会校验跨窗翻页。
