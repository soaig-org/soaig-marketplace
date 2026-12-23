# Format of the packages and of the catalog

This is the contract between the marketplace and Soaig. It is a draft: no version of Soaig reads it yet.

## Package

A package is a `.tar.gz` archive with one folder, named after the plugin.

| File | Role |
| --- | --- |
| `plugin.yaml` | Name, version, priority, phases, scopes, and the versions of Soaig that it supports |
| `schema.json` | JSON Schema of its settings |
| `handler.lua` | Its code, with the other Lua files next to it |
| Other files | A compiled program, rules or a database, when the plugin needs them |

The archive holds regular files and folders only. Soaig refuses links, absolute paths and paths with `..`.

A plugin without compiled code has one package, for the platform `any`. Otherwise it has one for each architecture, `linux/amd64` and `linux/arm64`. The image of the gateway is an Alpine Linux: programs are linked with musl, or static.

## Catalog

[`marketplace.json`](../marketplace.json) lists the plugins and their versions. [`marketplace.schema.json`](../marketplace.schema.json) describes each field.

- `commit` is the source of a version. A tag can move, a commit cannot.
- `sha256` is what is installed. The commit is not enough: a compiled program is not in Git, and GitHub can compress an archive of the source in another way.
- `withdrawn` marks a version that nobody should use any more. It stays in the list, with the reason.
- A published version never changes. A fix is a new version.

## Signature

`signature` is an Ed25519 signature, in base64, of these five lines. Each ends with a line feed.

```text
soaig-plugin/v1
<name>
<version>
<platform>
<sha256>
```

It ties the content to a name, a version and a platform: nobody can present one plugin as another, or an old version as a new one.

The control plane checks the signature, and each gateway checks it again. A plugin runs inside the gateway and sees all the traffic, so a stolen control plane must not be enough to run code there.
