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
`undefined_type`, `missing_service`, or `validation`). The default parser
reports the source file, including imported files, and one-based line and
column numbers when available. Columns count Unicode code points. The legacy
parser can return a general validation message without a location.
