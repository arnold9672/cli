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

- **查询** 读取 `data.items`。若 `data.has_more=true`，保留原参数，加 `--page-token` 传回 `data.page_token`。
- **下载** 退出码为 0 时读取 `items.jsonl` 和 `manifest.json`。核对 `count` 和 `coverage`，`unknown` 表示覆盖范围未核实。
- **失败** 检查 stderr 和清单中的 `first_coverage_gap`、`last_log_id`。`items.partial.jsonl` 仅含部分结果。`waiting_partition` 表示数据尚未就绪，不能按 0 条下结论。重试请换新目录。
