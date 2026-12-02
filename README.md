# lark-memory-cli · 工作地图专用版

`lark-memory-cli` 通过 `memory +get --memory-key work_map` 读取当前用户的工作地图。根图列出项目与工作流，子图提供详细进展、职责和资料引用。

```bash
# 读根图
lark-memory-cli memory +get --memory-key work_map --as user

# 将占位符替换为根图里的 node_id
lark-memory-cli memory +get --memory-key work_map --as user --sub-key '<根图中的 node_id>'
```

根图和子图使用服务端默认变体，默认走 PPE 泳道 `ppe_memory_build_283`。可通过 `LARKSUITE_CLI_MEMORY_TT_ENV` 覆盖泳道。完整的调用和返回约定见 [工作地图使用指南](./MEMORY_SHORTCUTS.md)。

## 新用户安装

需要 Git、curl、Bash 和 Go 1.23+。发布仓库为 `arnold9672/cli`，分支为 `codex/work-map-only`。以下命令使用默认安装目录：

```bash
bash -o pipefail -c 'curl -fsSL https://raw.githubusercontent.com/arnold9672/cli/codex/work-map-only/scripts/install-work-map.sh | bash'
export PATH="$HOME/.local/bin:$PATH"
```

首次使用飞书 CLI 时，先配置应用，再授权工作地图所需的 `memory:hub`。已有应用配置时可以直接登录，已有有效授权时可以直接读取：

```bash
lark-memory-cli config init
lark-memory-cli auth login --scope "memory:hub"
```

## 已安装用户卸载重装

先下载发布分支的新版卸载器。旧通用版用户也可以使用这条命令，包括本地控制脚本尚未提供 `uninstall` 的版本：

```bash
work_map_ctl="$(mktemp /tmp/work-map-ctl.XXXXXX)" &&
curl -fsSL \
  https://raw.githubusercontent.com/arnold9672/cli/codex/work-map-only/scripts/memoryctl.sh \
  -o "$work_map_ctl" &&
bash "$work_map_ctl" uninstall
```

卸载会删除命令入口、二进制、受管 Skill 和控制脚本。源码目录、共享 Skill、旧 Skill 归档和飞书登录配置会保留。接着重新安装：

```bash
bash -o pipefail -c 'curl -fsSL https://raw.githubusercontent.com/arnold9672/cli/codex/work-map-only/scripts/install-work-map.sh | bash'
export PATH="$HOME/.local/bin:$PATH"
```

安装器复用源码目录并切换到工作地图分支，安装工作地图专用的 `memory-get` Skill，归档旧版遗留入口。已有有效登录态会继续复用，需要重新授权时执行 `lark-memory-cli auth login --scope "memory:hub"`。

上述卸载命令使用默认源码目录 `~/.lark-cli-memory` 和安装前缀 `~/.local`，也会读取源码目录中记录的前缀。自定义安装请设置对应的 `LARK_CLI_MEMORY_DIR` 和 `LARK_CLI_PREFIX` 后再执行。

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

## 升级

```bash
lark-memory-cli update --check --json
lark-memory-cli --update
```

两条命令都使用安装时记录的源码目录和分支，从该目录的 `origin` 获取更新。旧安装缺少记录时使用其源码当前分支。首次从旧通用版迁移时按上面的卸载重装流程操作。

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
