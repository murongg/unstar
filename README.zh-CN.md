# unstar

语言： [English](README.md) | 简体中文

`unstar` 是一个 GitHub Star 智能清理 CLI，用来安全管理线上的 GitHub stars。它会读取当前 GitHub 账号已经 star 的仓库，只有在你明确确认后才执行远程 star/unstar 操作。它不是本地 star 同步数据库，也不是离线分类管理工具。

## 功能

- 从 GitHub 读取当前账号的 starred repositories。
- 默认只把 archived、disabled 这类高置信仓库放进清理列表。
- stale/fork 属于扩展复核，需要显式使用 `--stale` 或 `--forked` 才会进入列表。
- 默认 dry-run，不会修改 GitHub stars。
- 扫描前展示本次 cleanup rules、过滤器、保护窗口、limit 和安全提示。
- 输出带颜色，候选列表保持紧凑，并在检查 GitHub 时展示进度反馈。
- `--interactive` 支持逐个选择要 unstar 的仓库。
- 清理前保护近期 star，默认 30 天，可用 `--protect-recent 60d` 调整。
- 支持按 language、topic、owner 过滤候选。
- 支持 `--limit` 只展示和处理排序后的前 N 个候选，方便先小批量试水。
- 每次成功 unstar 后写入恢复历史，可用 `restore` 重新 star 回来。
- token 和恢复历史保存在 `~/.unstar`。

## 安装

```bash
go install github.com/murongg/unstar@latest
```

本地开发构建：

```bash
make build
./bin/unstar --help
```

## GitHub Token

推荐使用 fine-grained personal access token，并开启：

- `Starring`: read/write

保存 token：

```bash
unstar auth login
unstar auth check
```

也可以临时使用环境变量：

```bash
GITHUB_TOKEN=github_pat_xxx unstar clean
```

环境变量优先级高于 `~/.unstar/token`。支持 `GITHUB_TOKEN` 和 `GH_TOKEN`。

常用 token 命令：

```bash
unstar auth status
unstar auth set <token>
unstar auth logout
```

## 安全工作流

先看候选，不修改 GitHub：

```bash
unstar clean
```

默认列表保持克制，只展示明显值得清理的 archived/disabled 仓库。想做更宽的复核时，再显式打开对应规则：

```bash
unstar clean --stale 2y --interactive
unstar clean --forked --interactive
```

交互式复核，推荐首次使用：

```bash
unstar clean --interactive
```

更精细地缩小范围：

```bash
unstar clean --topic cli --stale 1y
unstar clean --owner some-org --interactive
unstar clean --lang Go --protect-recent 60d
```

先看/处理排序后的前 20 个候选，适合 star 很多时分批清理：

```bash
unstar clean --limit 20
```

批量执行高置信候选：

```bash
unstar clean --suggest --apply --yes
```

如果确认要把显式选入的 stale/fork 这类 needs-review 候选也批量处理：

```bash
unstar clean --stale 2y --apply --yes --apply-review
```

## 恢复

查看清理历史：

```bash
unstar restore history
```

恢复最近一次清理：

```bash
unstar restore last --yes
```

恢复指定清理记录：

```bash
unstar restore run <id> --yes
```

清理历史保存在 `~/.unstar/clean-history.jsonl`。

## 数据文件

```text
~/.unstar/token
~/.unstar/clean-history.jsonl
```

`token` 使用 `0600` 权限写入。`clean-history.jsonl` 只保存恢复需要的仓库名、原因和时间。

## 安全默认值

- 没有 `--apply --yes` 或交互式确认，不会 unstar。
- `--apply --yes` 默认只处理高置信候选；要批量处理 needs-review 候选，需要额外加 `--apply-review`。
- stale/fork 默认不进入清理列表；显式使用 `--stale` 或 `--forked` 后才会进入 needs-review。
- 最近 star 的仓库默认保护 30 天。
- `--limit N` 会同时限制展示和实际处理的候选数量。
- 每次实际 unstar 都会保存恢复记录。
