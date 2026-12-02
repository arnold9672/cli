# lark-memory-cli · 工作地图专用版

`lark-memory-cli` 通过 `memory +get --memory-key work_map` 读取当前用户的工作地图。根图列出项目与工作流，子图提供详细进展、职责和资料引用。

```bash
# 读根图
lark-memory-cli memory +get --memory-key work_map --as user

# 将占位符替换为根图里的 node_id
lark-memory-cli memory +get --memory-key work_map --as user --sub-key '<根图中的 node_id>'
```

根图和子图使用服务端默认变体，默认走 PPE 泳道 `ppe_memory_build_283`。可通过 `LARKSUITE_CLI_MEMORY_TT_ENV` 覆盖泳道。完整的调用和返回约定见 [工作地图使用指南](./MEMORY_SHORTCUTS.md)。

## 首次安装

可以把下面这句话直接发给 Codex 或其他 Agent：

> 请参考这份文档，帮我首次安装工作地图版 `lark-memory-cli`，完成必要授权后测试根图和子图读取，并验证与 `lark-cli` 的命令入口、登录配置和 Skill 是否兼容。[安装文档](https://github.com/arnold9672/cli/blob/codex/work-map-only/README.md)

手动安装需要 Git、curl、Bash 和 Go 1.23+。发布仓库为 `arnold9672/cli`，分支为 `codex/work-map-only`：

```bash
bash -o pipefail -c 'curl -fsSL https://raw.githubusercontent.com/arnold9672/cli/codex/work-map-only/scripts/install-work-map.sh | bash'
export PATH="$HOME/.local/bin:$PATH"
```

首次使用飞书 CLI 时，先配置应用，再授权工作地图所需的 `memory:hub`。已有应用配置时可以直接登录，已有有效授权时可以直接读取：

```bash
lark-memory-cli config init
lark-memory-cli auth login --scope "memory:hub"
```

## 已有安装，升级到工作地图

可以把下面这句话直接发给 Codex 或其他 Agent：

> 请参考这份文档，先卸载本机已有的 `lark-memory-cli`，保留飞书登录配置，再安装工作地图版，完成后测试根图和子图读取，并验证与 `lark-cli` 的命令入口、登录配置和 Skill 是否兼容。[安装文档](https://github.com/arnold9672/cli/blob/codex/work-map-only/README.md)

手动操作时先卸载，再重新安装。卸载在同一个脚本后加 `--uninstall`，脚本会定位默认安装或读取安装记录，并下载新版卸载器。已有通用版也可以这样卸载，只需要 Git、curl 和 Bash：

```bash
bash -o pipefail -c 'curl -fsSL https://raw.githubusercontent.com/arnold9672/cli/codex/work-map-only/scripts/install-work-map.sh | bash -s -- --uninstall'
```

卸载会删除命令入口、二进制、受管 Skill 和控制脚本。源码目录、共享 Skill、旧 Skill 归档和飞书登录配置会保留。接着重新安装：

```bash
bash -o pipefail -c 'curl -fsSL https://raw.githubusercontent.com/arnold9672/cli/codex/work-map-only/scripts/install-work-map.sh | bash'
export PATH="$HOME/.local/bin:$PATH"
```

安装器复用源码目录并切换到工作地图分支，安装工作地图专用的 `memory-get` Skill，归档旧版遗留入口。已有有效登录态会继续复用，需要重新授权时执行 `lark-memory-cli auth login --scope "memory:hub"`。

默认源码目录为 `~/.lark-cli-memory`，安装前缀为 `~/.local`。新版安装记录中的自定义源码目录会自动识别。自定义安装前缀的用户可通过 `LARK_CLI_PREFIX` 指定前缀，缺少安装记录的自定义源码目录可通过 `LARK_CLI_MEMORY_DIR` 指定。

## 验证和使用

```bash
# Memory 域只显示工作地图读取命令 +get
lark-memory-cli memory --help

# 读取根图
lark-memory-cli memory +get --memory-key work_map --as user

# 将占位符替换为刚读取的根图中的 node_id
lark-memory-cli memory +get --memory-key work_map \
  --sub-key '<根图中的 node_id>' --as user

# 检查请求体和默认 PPE 泳道
lark-memory-cli memory +get --memory-key work_map --as user --dry-run
```

安装完成后重开 Codex 或其他 Agent 会话，加载工作地图的 `memory-get` Skill。可直接询问“我手上有哪些项目”“这个项目我负责什么”，或显式使用 `$memory-get`。

## 工作地图版本后续更新

```bash
lark-memory-cli update --check --json
lark-memory-cli --update
```

两条命令都使用安装时记录的源码目录和分支，从该目录的 `origin` 获取更新。缺少安装记录时使用其源码当前分支。已有通用版升级到工作地图时，按前面的卸载重装流程操作。

如果以后从另一个发布分支安装，在安装时设置 `LARK_CLI_MEMORY_BRANCH`。新仓库可指定 `LARK_CLI_MEMORY_REPO` 和独立的 `LARK_CLI_MEMORY_DIR`。同一个默认安装位置代表一个版本；并行发行的产品需要各自的命令入口和 Skill 名。

## 停用和卸载

```bash
# 暂时停用，之后用 enable 恢复
"$HOME/.lark-cli-memory/bin/memoryctl" disable

# 卸载工作地图命令、二进制、受管 Skill 和控制脚本
"$HOME/.lark-cli-memory/bin/memoryctl" uninstall
```

以上路径按默认源码目录给出。卸载会保留源码、共享 Skill、旧版 Skill 的归档和飞书登录配置。新开 Agent 会话即可刷新 Skill 列表。

## 从当前分支构建

源码开发时可以在当前分支直接构建和验证：

```bash
make build
./lark-cli memory --help
./lark-cli memory +get --memory-key work_map --as user --dry-run
```
