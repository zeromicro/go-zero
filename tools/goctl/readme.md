# goctl

English | [简体中文](readme-cn.md) | [한국어](readme-ko.md)

Read document at https://go-zero.dev/docs/tutorials/cli/overview

## Check API formatting

```sh
goctl api format --dir ./api --check
```

The check recursively lists each `.api` file that formatting would change,
one path per line on stdout. It leaves files untouched and reports errors on
stderr. Exit status is 0 when all files are formatted and 1 when any file
needs formatting or an error occurs. Use `--check` with `--dir` only.
Omit `--check` to apply the changes.

## Find the Go files for a route

```sh
goctl api inspect --api demo.api
goctl api inspect --api demo.api --style go_zero --json
```

Inspection reads the specification and its imports without generating code
or formatting files. The table shows HTTP methods, paths with server prefixes
applied, and expected Go handler and logic files. Use the same `--style` as
`goctl api go` (default `gozero`). Paths are relative to the generation
directory. Inspection does not check whether the files exist.

The JSON report sorts routes by path and then method. Each route includes
the absolute path of its declaring API file in `source.file` and the one-based
line of the HTTP method in `source.line`, including routes from imported files.
For example, a route
in the `accounts` group with prefix `/v1` can produce this result.

```json
{
  "service": "demo-api",
  "routes": [
    {
      "source": {"file": "/project/demo.api", "line": 15},
      "method": "GET",
      "path": "/v1/users/:id",
      "group": "accounts",
      "handler": "GetUserHandler",
      "request": "Request",
      "response": "Reply",
      "middleware": ["Trace"],
      "jwt": "Auth",
      "handlerFile": "internal/handler/accounts/get_user_handler.go",
      "logicFile": "internal/logic/accounts/get_user_logic.go"
    }
  ]
}
```

When comparing two versions, match routes by method and path. An unchanged
route can still lose a JWT requirement. For example, removing `jwt: Auth`
from its `@server` block removes `"jwt": "Auth"` from the route's JSON.
`jwt` and `jwtTransition` name configuration sections. The report includes
`"signature": true` when request signing is enabled. These fields are omitted
when inactive. Custom middleware can also enforce authentication.

Routes in an `@server` group with `sse: true` include `"sse": true` for
server-sent events. Other routes omit the field. When this setting changes,
review the handler and logic files that regeneration preserves.

If inspection fails, the command exits with status 1 and `--json` prints an
`error` message. Use `goctl api validate --json` for source diagnostics.

## Compare request and response fields

```sh
goctl api inspect --api demo.api --json --types
```

`--types` adds a `types` object to the JSON report. Each named struct appears
once, including imported and unused declarations. For example, a route with
response type `Account` can refer to a shared `Profile` through its owner.

```json
{
  "types": {
    "Account": [{"name": "Owner", "type": "Profile", "json": "owner"}],
    "Profile": [{"name": "Id", "type": "int64", "json": "id,optional"}]
  }
}
```

Compare fields by name between snapshots. A change to `Profile.Id` from
`int64` to `int32`, or from `id,optional` to `accountId,optional`, is visible
even when the route still returns `Account`. Follow references from each
route's `request` and `response` to identify affected routes.

The `json` value includes tag options when present. Named references retain
their declared type, such as `[]Profile` or `*Profile`. Anonymous structs
include a nested `fields` list. Inspection reports declarations and leaves
compatibility decisions to the caller.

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

## Check generated Go files

```sh
goctl api go --api demo.api --dir service --check
```

Run this in an existing Go module to find changes that still need generation.
For example, changing a route path in a valid, formatted API can leave
`internal/handler/routes.go` out of date.

The check lists missing files and compares existing routes and types byte
for byte with what goctl would generate. It skips the contents of files
that generation preserves, including your business logic. It leaves the
project and API file untouched and does not look for obsolete files.

Paths on stdout are sorted and relative to `--dir`. Exit status is 0 when
the files match and 1 for differences or errors. Errors go to stderr.

Use the same goctl version, local templates (`--home`), `--style`,
`--type-group` and `--test` settings as generation. Version headers count
as differences. The check requires an existing output directory and does
not accept `--remote` or `--json`.

### Verify a response change

Suppose `GET /user` changes from `Reply` to `DetailedReply`, which adds a
required `count` field. If the API still declares both types, the generated
routes and types can stay identical. `--check` can pass even before
regeneration while the endpoint still returns the old response.

1. Run `goctl api inspect --api demo.api --json` before and after the edit.
   Compare the route's `response` and locate its `handlerFile` and `logicFile`.
2. Add a handler test that checks the JSON body. For a fixture with three
   items, decode the response and check that `count` equals 3.
   Confirm the test fails on the old code.
3. Regenerate if needed. Review the preserved handler and logic either way.
   Here, update the logic method to return `*types.DetailedReply` and set
   `Count`. Rerun `--check` and `go test -count=1 ./service/...`.

If the route switches to server-sent events, also check that each event ends
with a blank line and the handler flushes the response.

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
