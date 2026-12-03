# lark-work-map-cli · 工作地图

`lark-work-map-cli` 读取当前用户的工作地图，根图列出项目与工作流，子图提供职责、进展和资料引用。

| 工具 | 发布分支 | 更新命令 |
|---|---|---|
| Memory、List、Graph 通用版 `lark-memory-cli` | `jhn_memory` | `lark-memory-cli --update` |
| 工作地图专用版 `lark-work-map-cli` | `codex/work-map-only` | `lark-work-map-cli --update` |

两个入口分别使用自己的源码目录、程序和 Skill。工作地图默认源码目录为 `~/.lark-cli-work-map`，程序位于 `~/.local/libexec/lark-work-map-cli`，Skill 名为 `work-map`。飞书登录配置按需复用。

## 首次安装

把下面这句话发给 Codex 或其他 Agent：

> 请参考这份文档，帮我安装工作地图专用 CLI lark-work-map-cli，完成必要授权后测试根图和子图读取，并验证 lark-memory-cli 与 lark-cli 的命令和 Skills 可正常使用。[安装文档](https://github.com/arnold9672/cli/blob/codex/work-map-only/README.md)

手动安装需要 Git、curl、Bash 和 Go 1.23+：

```bash
bash -o pipefail -c 'curl -fsSL https://raw.githubusercontent.com/arnold9672/cli/codex/work-map-only/scripts/install-work-map.sh | bash'
export PATH="$HOME/.local/bin:$PATH"
```

已有正常 Memory 安装时也执行上述命令。安装器管理工作地图自己的目录和 `work-map` Skill。重开 Agent 会话后，可以使用 `$work-map` 或询问“我手上有哪些项目”。

## 已有工作地图安装，升级到独立命令

> 请参考这份文档，检查本机的安装来源，将工作地图升级为独立的 lark-work-map-cli，测试根图和子图，并确认正常 Memory 版仍使用 lark-memory-cli、从 jhn_memory 更新。[安装文档](https://github.com/arnold9672/cli/blob/codex/work-map-only/README.md)

已安装 `lark-work-map-cli` 时可直接更新。早期工作地图曾占用 `lark-memory-cli` 入口和 `~/.lark-cli-memory` 源码目录，该安装需先确认旧程序目录中 `update-source` 记录的分支为 `codex/work-map-only`，再用旧源码目录中的 `bin/memoryctl uninstall` 移除早期工作地图程序和受管 Skill，随后执行上面的独立安装命令。需要继续使用 Memory 版时，按 [`jhn_memory` 分支的安装文档](https://github.com/arnold9672/cli/tree/jhn_memory)恢复。正常 Memory 版通过其原有安装和升级流程管理。

## 登录和读取

已有有效飞书配置时可以直接授权或读取。首次配置执行：

```bash
lark-work-map-cli config init
lark-work-map-cli auth login --scope "memory:hub"
```

```bash
lark-work-map-cli memory --help
lark-work-map-cli memory +get --memory-key work_map --as user
lark-work-map-cli memory +get --memory-key work_map --sub-key '<根图中的 node_id>' --as user
```

根图和子图由服务端选择默认变体，默认泳道为 `ppe_memory_build_283`。可用非空 `LARKSUITE_CLI_MEMORY_TT_ENV` 覆盖泳道。完整返回和引用规则见 [使用指南](./MEMORY_SHORTCUTS.md)。

## 更新

```bash
lark-work-map-cli update --check --json
lark-work-map-cli --update
```

更新器读取工作地图自己的安装记录，校验 `edition=work-map` 和发布分支。缺少记录时使用工作地图发布分支。每次只更新工作地图程序和 `work-map` Skill。

## 卸载和停用

一键卸载工作地图：

```bash
bash -o pipefail -c 'curl -fsSL https://raw.githubusercontent.com/arnold9672/cli/codex/work-map-only/scripts/install-work-map.sh | bash -s -- --uninstall'
```

卸载只移除工作地图的入口、二进制、受管 Skill 和控制脚本，保留源码和飞书登录配置。自定义目录使用 `LARK_CLI_WORK_MAP_DIR`，自定义前缀使用 `LARK_CLI_WORK_MAP_PREFIX`。正常 Memory 的 `LARK_CLI_MEMORY_DIR` 独立管理其安装。

```bash
"$HOME/.lark-cli-work-map/bin/workmapctl" status --json
"$HOME/.lark-cli-work-map/bin/workmapctl" disable
"$HOME/.lark-cli-work-map/bin/workmapctl" enable
```

## 本地构建和验证

```bash
make build
./lark-cli memory +get --memory-key work_map --as user --dry-run
```

验证时记录两条命令的版本与安装路径，分别执行更新并确认仍从各自分支更新，再验证工作地图的安装、刷新、卸载全过程中，Memory 的程序和 Skills 保持可用。
