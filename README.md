# unstar

Languages: English | [Simplified Chinese](README.zh-CN.md)

`unstar` is a GitHub Star cleanup CLI for safely managing your online stars.
It reads the repositories currently starred by your GitHub account and only
performs remote star/unstar operations after explicit confirmation. It is not a
local star sync database or an offline category manager.

## Features

- Reads your current starred repositories from GitHub.
- Keeps the default cleanup list strict: only high-confidence archived or disabled repositories are shown.
- Treats stale repositories and forks as broader review candidates; they appear only when you explicitly use `--stale` or `--forked`.
- Runs in dry-run mode by default and does not modify GitHub stars.
- Shows cleanup rules, filters, the recent-star protection window, limits, and safety hints before scanning.
- Uses colorized summaries, compact candidate lists, and progress feedback while checking GitHub.
- Supports interactive review with `--interactive` so you can choose repositories one by one.
- Protects recently starred repositories for 30 days by default; customize it with `--protect-recent 60d`.
- Filters candidates by language, topic, and owner.
- Supports `--limit` to review and process candidates in small batches.
- Saves restore history after successful unstar operations so repositories can be starred again later.
- Stores the token and restore history under `~/.unstar`.

## Install

```bash
go install github.com/murongg/unstar@latest
```

For local development:

```bash
make build
./bin/unstar --help
```

## GitHub Token

Use a fine-grained personal access token with:

- `Starring`: read/write

Save the token once:

```bash
unstar auth login
unstar auth check
```

You can also use an environment variable for a temporary token:

```bash
GITHUB_TOKEN=github_pat_xxx unstar clean
```

Environment variables take precedence over `~/.unstar/token`. Both
`GITHUB_TOKEN` and `GH_TOKEN` are supported.

Useful token commands:

```bash
unstar auth status
unstar auth set <token>
unstar auth logout
```

## Safe Workflow

Start with a dry run:

```bash
unstar clean
```

The default list stays intentionally conservative and only shows repositories
that are obviously worth cleaning up, such as archived or disabled repositories.
For broader review, explicitly enable the rule you want:

```bash
unstar clean --stale 2y --interactive
unstar clean --forked --interactive
```

Interactive review is recommended for first-time use:

```bash
unstar clean --interactive
```

Narrow the review scope:

```bash
unstar clean --topic cli --stale 1y
unstar clean --owner some-org --interactive
unstar clean --lang Go --protect-recent 60d
```

Review the first 20 sorted candidates, useful when you have many stars:

```bash
unstar clean --limit 20
```

Batch-apply high-confidence candidates:

```bash
unstar clean --suggest --apply --yes
```

If you are sure you also want to batch-apply explicit needs-review candidates
such as stale repositories or forks:

```bash
unstar clean --stale 2y --apply --yes --apply-review
```

## Restore

Show cleanup history:

```bash
unstar restore history
```

Restore the most recent cleanup run:

```bash
unstar restore last --yes
```

Restore a specific cleanup run:

```bash
unstar restore run <id> --yes
```

Cleanup history is stored at `~/.unstar/clean-history.jsonl`.

## Data Files

```text
~/.unstar/token
~/.unstar/clean-history.jsonl
```

`token` is written with `0600` permissions. `clean-history.jsonl` stores only
the repository names, cleanup reasons, and timestamps needed for restore.

## Safety Defaults

- Nothing is unstarred unless you use `--apply --yes` or confirm through interactive review.
- `--apply --yes` only applies high-confidence candidates unless `--apply-review` is also set.
- Stale repositories and forks are not included by default; they require `--stale` or `--forked`.
- Recently starred repositories are protected for 30 days by default.
- `--limit N` limits both the displayed candidates and the candidates that can be processed.
- Every successful unstar operation is saved to restore history.
