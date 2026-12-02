# lark-memory-cli · 工作地图专用版

`lark-memory-cli` 通过 `memory +get --memory-key work_map` 读取当前用户的工作地图。根图列出项目与工作流，子图提供详细进展、职责和资料引用。

```bash
# 读根图
lark-memory-cli memory +get --memory-key work_map --as user

# 用根图里的 node_id 读子图
lark-memory-cli memory +get --memory-key work_map --as user --sub-key projects/map-protocol
```

根图和子图使用服务端默认变体，默认走 PPE 泳道 `ppe_memory_build_283`。可通过 `LARKSUITE_CLI_MEMORY_TT_ENV` 覆盖泳道。完整的调用和返回约定见 [工作地图使用指南](./MEMORY_SHORTCUTS.md)。

## 从当前分支构建和验证

需要 Git 和 Go 1.23+。

```bash
make build
./lark-cli memory --help
./lark-cli memory +get --memory-key work_map --as user --dry-run
```

CLI 默认复用已有飞书配置和用户登录态。需要授权时执行：

```bash
./lark-cli auth login --scope "memory:hub"
```

## 安装与迁移

工作地图的发布分支为 `codex/work-map-only`。首次安装和从通用版迁移使用同一条命令（需要 Git 和 Go 1.23+）：

```bash
bash -o pipefail -c 'curl -fsSL https://raw.githubusercontent.com/arnold9672/cli/codex/work-map-only/scripts/install-work-map.sh | bash'
export PATH="$HOME/.local/bin:$PATH"
lark-memory-cli memory --help
```

安装器复用现有飞书登录态，并安装工作地图的 `memory-get` Skill。原通用版的受管 Skill 会移入归档目录。重开 Agent 会话后生效。

## 升级

```bash
lark-memory-cli update --check --json
lark-memory-cli --update
```

两条命令都使用安装时记录的源码目录和分支，从该目录的 `origin` 获取更新。旧安装缺少记录时使用其源码当前分支。首次从旧通用版迁移时请执行上面的安装命令。

如果以后从另一个发布分支安装，在安装时设置 `LARK_CLI_MEMORY_BRANCH`。新仓库可指定 `LARK_CLI_MEMORY_REPO` 和独立的 `LARK_CLI_MEMORY_DIR`。同一个默认安装位置代表一个版本；并行发行的产品需要各自的命令入口和 Skill 名。

## 停用和卸载

```bash
# 暂时停用，之后用 enable 恢复
"$HOME/.lark-cli-memory/bin/memoryctl" disable

# 卸载工作地图命令、二进制、受管 Skill 和控制脚本
"$HOME/.lark-cli-memory/bin/memoryctl" uninstall
```

以上路径按默认源码目录给出。卸载会保留源码、共享 Skill、旧版 Skill 的归档和飞书登录配置。新开 Agent 会话即可刷新 Skill 列表。
