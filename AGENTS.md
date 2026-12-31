# Soaig marketplace, instructions for coding agents

The plugins of [Soaig](https://github.com/soaig-org/soaig-core) that are not in the image of the gateway, and the catalog of all of them. A plugin runs inside the gateway and sees all the traffic: what this repository lists is trusted by every installation.

## Structure

| File | Role |
| --- | --- |
| `plugins/<name>/` | Official plugins: `README.md`, `plugin.yaml`, `schema.json`, `logo.svg`, `handler.lua`, and its tests in `spec/` |
| `plugins/waf/source/` | `soaig-waf`, engine of the plugin `waf`, in Rust: zentinel-modsec and the OWASP rules. `reference/` compares it with Coraza |
| `plugins/data-mapper/source/` | `soaig-mapper`, engine of the plugin `data-mapper`, in Rust: filters of jq, on jaq |
| `plugins/compression/source/` | Library of gzip of the plugin `compression`: zlib-rs, in Rust, with the interface of zlib |
| `docker/` | `packages.Dockerfile` makes the folders of the plugins that have a program, a library or a database. The one that tests an engine is in its folder |
| `licenses/` | `collect.sh` puts the texts in the packages, `check.sh` refuses a license that is not in `allowed.txt` |
| `plugins.yaml` | The plugins and their versions, official and community. People write it |
| `marketplace.json` | The catalog that Soaig reads: packages and signatures. The publication writes it |
| `plugins.schema.json`, `marketplace.schema.json` | JSON Schemas of the two |
| `CONTRIBUTING.md` | How to add a plugin, and what the review refuses |
| `docs/format.md` | Contract with soaig-core: packages, catalog and signature |
| `keys/official.pub` | Public key of the official plugins. The gateways trust it |
| `tools/catalog.py` | Packs, signs and checks the versions of `plugins.yaml` |
| `tools/core.sh` | Commit of soaig-core on which the plugins are tested |
| `tests/` | Catalogs that the schemas must accept or refuse, test of `catalog.py`, `manifests_spec.lua`: the files of a plugin agree, `stack.sh`: starts Soaig with the packages, `stack/`: what the tests in Go of the plugins share |

## Commands

```bash
./test.sh                 # needs uv
tests/catalog.sh          # needs uv, openssl, docker and soaigctl
tests/sbom.sh             # needs docker and jq
tests/plugins.sh          # every test of the plugins, needs docker, curl and openssl
tests/plugins.sh lua      # or waf, mapper, stack
```

## Rules of this repository

- A plugin only uses the SDK, `require "soaig"`, documented in [its source](https://github.com/soaig-org/soaig-core/blob/main/dataplane/soaig/init.lua). It never calls the internal modules of the gateway.
- On the path of a request, nothing blocks, and what `prepare` can compute once is not computed again.
- Name, version, priority and phases are the same in `handler.lua` and `plugin.yaml`. A change of a plugin that must reach the users has a new version, in both.
- The code of a version is on `main` before `plugins.yaml` names its commit: two pull requests.
- A plugin holds all its own tests, in `spec/`, which never enters its package: `*_spec.lua` for its code, `integration_test.go` for the plugin on a running Soaig, and `stack.sh` for what must stop a part of it. Only what several plugins share goes in `tests/`.
- Coverage stays above 99% for Lua and 97% for Rust. Never lower a threshold, disable a linter or skip a test to pass.
- A published version never changes. A fix is a new version, and a dangerous one gets `withdrawn`.
- The format changes in `docs/format.md`, in the schemas and in soaig-core together.
- What runs the code of a plugin, `catalog.py compile`, never runs next to the private key.
- The private key only lives in the environment `release`. See `docs/publishing.md`.
- A rule of a schema has a catalog in `tests/refused/` that breaks it.

## Rules of every Soaig repository

- **Commits** follow [Conventional Commits](https://www.conventionalcommits.org/): `type: subject` or `type(scope): subject`, 72 characters at most. Types: feat, fix, docs, test, refactor, perf, build, ci, chore. One subject for each commit.
- **Branches**: `main` only changes through a pull request whose checks pass. Never force push to it.
- **One issue for each branch**: open an issue in the repository first, or take an open one, then name the branch `type/issue-description`, with the types of the commits, in lowercase: `feat/123-short-description`. A name given by a tool, such as `claude/…`, is not one: create the right branch before the first push. The pull request says `Closes #123`. A change in several repositories has an issue and a branch in each.
- **Hooks**: run `lefthook install` once. Do not bypass them with `--no-verify`.
- **Clean code**: small functions with one purpose, names that explain, no dead code. A comment says why, not what.
- **Tests** come with the code, and a bug fix comes with a test that fails without it.
- **Original work**: never start from the code, the schemas or the documentation of a competing product. Start from the need, from a standard or from the documentation of the tools that we use. A table or an algorithm that comes from a standard names it in a comment.
- **Minimalism**: prefer less code, and add a dependency only when there is no reasonable way without it.
- **Security**: never commit a secret, not even for tests. Certificates and development tokens are generated on the machine, and [gitleaks](https://github.com/gitleaks/gitleaks) checks every commit. GitHub Actions are pinned by commit SHA, with the smallest permissions.
- **Documentation** is in simple English, changes with the code, and never announces what does not exist or a number that was not measured.
- **License**: Apache 2.0. Do not add code under an incompatible one.
