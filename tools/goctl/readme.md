# goctl

English | [简体中文](readme-cn.md) | [한국어](readme-ko.md)

Read document at https://go-zero.dev/docs/tutorials/cli/overview

## Validate an API from a script

```sh
goctl api validate --api demo.api --json
```

Read stdout even if validation fails. The command exits with status 0 and
prints `{"valid":true,"diagnostics":[]}` for a valid specification.
An invalid specification exits with status 1 and produces a report like this:

```json
{
  "valid": false,
  "diagnostics": [
    {
      "code": "undefined_type",
      "file": "/project/demo.api",
      "line": 3,
      "column": 21,
      "message": "type Missing not defined"
    }
  ]
}
```

Use `code` to classify errors (`input`, `syntax`, `duplicate_declaration`,
`duplicate_route`, `undefined_type`, `missing_service`, or `validation`).
A `duplicate_route` means two handlers use the same HTTP method and path after
goctl applies server prefixes. The default parser reports the source file,
including imported files, and one-based line and column numbers when available.
Columns count Unicode code points. The legacy parser can return a general
validation message without a location.

## Report generated Go files

```sh
goctl api go --api demo.api --dir service --json
```

This runs generation and prints one JSON object on stdout. For example,
adding an endpoint to an existing service can produce a report like this.

```json
{
  "success": true,
  "created": ["internal/handler/listhandler.go", "internal/logic/listlogic.go"],
  "regenerated": ["internal/handler/routes.go", "internal/types/types.go"],
  "preserved": ["demo.go", "etc/demo-api.yaml", "internal/config/config.go", "internal/svc/servicecontext.go"]
}
```

Paths are sorted within each list and relative to `--dir`. Use `created` to
find new logic files. `regenerated` lists existing files goctl rewrote, even
when their contents stayed identical. `preserved` lists scaffold files goctl
left untouched. The lists exclude module setup, API formatting and backups.

On a generation error, goctl exits with status 1 and reports `success: false`,
an `error` message and any completed file operations. Earlier writes remain
on disk.
