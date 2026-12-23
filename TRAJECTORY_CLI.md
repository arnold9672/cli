# trajectory-cli 联调说明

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

- 传 `--dry-run` 可查看请求，不读凭证、不访问网络、不创建文件。预览含显式输入的目标和分页参数，请勿转发含真实令牌的输出。
- 起止时间也支持 13 位 Unix 毫秒。时间范围左闭右开，最多 31 天。每页 1 到 100 条，默认 20。可用 `--actions`、`--entity-types` 传逗号分隔的过滤条件。
- 查询默认来源为 `im,doc,vc`，一次返回一页。读取 `data.items` 和 `data.log_id`。当 `data.has_more` 为真，下一次保留原参数，加 `--page-token` 传入 `data.page_token`，即使当前页为空也需继续。
- 默认不请求正文。显式传 `--content` 后，若某条有 `content_page_token`，保留原筛选和正文开关，用 `--content-page-token` 续取该条，不带列表游标。
- 查询只支持本人。

## 下载

```sh
./bin/trajectory-cli download --sources im,doc \
  --start 1797782400000 --end 1797868800000 --output ./export-self

./bin/trajectory-cli download --sources im --user ou_example_target \
  --start 1797782400000 --end 1797868800000 --output ./export-target --dry-run
```

下载必须显式提供来源。默认下载本人，`--user` 仅接受调用应用下的目标 OpenID。服务端须同时校验操作人下载白名单、同租户和跨人授权。不得将目标身份用作登录身份。

指定当前工作目录下尚不存在的相对目录。目录权限为 0700，文件权限为 0600。命令自动翻页，按服务端顺序逐条写入 JSONL，不合并独立事件。开启 `--content` 后独立续取每条的正文。

- 成功时读取 `items.jsonl` 和 `manifest.json`。清单内的 `pagination_finished` 只表示分页结束。未核实的覆盖范围为 `unknown`。
- 发现缺口、无效游标或请求失败时命令非零退出。已写入的记录保存在 `items.partial.jsonl`。检查 stderr 的错误码、LogID 和清单，重试请换新目录。不要提交导出数据。
- 下载依赖服务端提供兼容的下载 RPC。浏览器的 DownloadTrajectoryWeb 校验网页 SSO，会话只对应本人。CLI 不会模拟网页身份或用查询结果冒充下载。

## 验证

```sh
go test ./cmd/trajectory-cli ./tests/cli_e2e/trajectory
go vet ./cmd/trajectory-cli ./tests/cli_e2e/trajectory
```

真实请求需显式设置 `TRAJECTORY_LIVE_MODE=query` 或 `download`，同时指定 `TRAJECTORY_START` 和 `TRAJECTORY_END`，运行 `go test -count=1 ./tests/cli_e2e/trajectory -run TestLiveSelf`。只使用当前登录人的 IM 数据，下载文件随测试临时目录清理。
