# goctl

English | [简体中文](readme-cn.md) | [한국어](readme-ko.md)

Read document at https://go-zero.dev/docs/tutorials/cli/overview

## Preview API scaffolding

```sh
goctl api go --api user.api --dir . --dry-run
goctl api go --api user.api --dir . --dry-run --json
```

The preview lists scaffold paths relative to `--dir` in alphabetical order.
Each action is `create` for a missing file, `overwrite` for an existing routes
or types file that goctl regenerates, or `preserve` for a file goctl leaves alone.
An overwrite can produce identical content.

With `--json`, each entry in the `changes` array has a `file` and an `action`.
The flag requires `--dry-run`. Check the exit status before reading the preview.

The preview uses the selected naming style, type grouping and test options.
It skips module setup, custom template loading, backups and API formatting.
