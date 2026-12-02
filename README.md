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

## 安装与管理

在当前分支的源码目录构建后，可将二进制安装到专用入口，并让 `memoryctl` 同步工作地图 Skill：

```bash
mkdir -p "$HOME/.local/libexec/lark-memory-cli"
install -m 755 ./lark-cli "$HOME/.local/libexec/lark-memory-cli/lark-cli"
LARK_CLI_MEMORY_DIR="$PWD" bash scripts/memoryctl.sh enable
```

`memoryctl` 会在 `~/.local/bin` 创建 `lark-memory-cli`，并把 `memory-get` 同步到 `~/.agents/skills`。缺少 `lark-shared` 时会补装共享授权指引。旧 Memory Skill 会从可发现位置移动到相应技能目录的 `.disabled` 归档区，可以恢复。重开 Codex 会话以加载新的 Skill 清单。

```bash
LARK_CLI_MEMORY_DIR="$PWD" bash scripts/memoryctl.sh status --json
LARK_CLI_MEMORY_DIR="$PWD" bash scripts/memoryctl.sh refresh
LARK_CLI_MEMORY_DIR="$PWD" bash scripts/memoryctl.sh disable --skills-only
```

当前分支开发期间，使用上面的构建方式试用。常规 `lark-memory-cli --update` 从安装源码目录的 `origin/jhn_memory` 重建。该分支的改动合入后可随常规更新取得。如果首次用旧二进制升级后仍看到旧 Skill，运行新版本同步下来的 `memoryctl refresh`：

```bash
"$HOME/.lark-cli-memory/bin/memoryctl" refresh
```
