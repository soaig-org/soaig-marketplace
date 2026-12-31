# Format of the packages and of the catalog

This is the contract between the marketplace and Soaig. It is a draft, which `soaigctl` 0.5.0 reads.

## Package

A package is a `.tar.gz` archive with one folder, named after the plugin.

| File | Role |
| --- | --- |
| `plugin.yaml` | Name, version, priority, phases, scopes, and the versions of Soaig that it supports |
| `schema.json` | JSON Schema of its settings |
| `logo.svg` | Its drawing, that the portal shows |
| `handler.lua` | Its code, with the other Lua files next to it |
| `sbom.spdx.json` | Its SBOM, in SPDX. The publication writes it |
| Other files | A compiled program, rules or a database, when the plugin needs them |

`plugin.yaml` also presents the plugin. Soaig shows these fields from the version 0.12.0, and an older one ignores them.

| Field | Content |
| --- | --- |
| `summary` | What the plugin does, in one line of 160 characters at most |
| `description` | For whom it is, and what to know before using it: one paragraph of plain text, of 1000 characters at most |
| `issues` | Where to report a problem, an address that starts with `https://`. Optional |

`logo.svg` is an SVG image of 16 KiB at most. It holds everything that it draws: the portal shows it as an image, so its scripts do not run and it loads nothing. Draw it on a square, and look at it on a light and on a dark background. A new version needs the description and the logo to enter the catalog.

The archive holds regular files and folders only. Soaig refuses links, absolute paths and paths with `..`.

A plugin that needs a program has an executable file `engine`, which Soaig starts with a Unix socket as its argument, from the version 0.7.0. The texts of the licenses of what is linked in the program are in the package.

The SBOM names the plugin, its commit and its license, then what the package brings: the crates of its program, its libraries, its rules or its database, with their versions. It does not list the C library nor the standard library that are linked in a program in Rust. It is under the signature of the package, and the release has a copy to download, `<name>-<version>-<platform>.spdx.json`. The versions published before it existed do not have one.

What a scanner does not find in the files goes in a file `*.cdx.json` of the package, in CycloneDX: the build reads it.

A plugin without compiled code has one package, for the platform `any`. Otherwise it has one for each architecture, `linux/amd64` and `linux/arm64`. The image of the gateway is an Alpine Linux: programs are linked with musl, or static.

## Catalog

There are two files, because people and Soaig do not need the same things.

| File | Who writes it | Content |
| --- | --- | --- |
| [`plugins.yaml`](../plugins.yaml) | The authors, with a pull request | Repository and license of each plugin, commit of each version |
| [`marketplace.json`](../marketplace.json) | The publication | The same, with what `plugin.yaml` and `logo.svg` say of the plugin, and the packages |

Soaig only reads the second one. Their schemas, [`plugins.schema.json`](../plugins.schema.json) and [`marketplace.schema.json`](../marketplace.schema.json), describe each field.

The official plugins and those of the community have the same format. The owner of `repository` tells them apart: `soaig-org` for the official ones. Whatever shows or installs another one displays this warning:

> This plugin comes from a third party. Soaig is not responsible for its code, which sees all the traffic of the gateway. Install it only if you trust its author.

- `commit` is the source of a version. A tag can move, a commit cannot. When a plugin moves to another repository, its older versions name the one of their commit in their own `repository`.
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

The marketplace has two keys, one for the official plugins and one for those of the community. A gateway trusts the first one only, until its operator adds the second one.
