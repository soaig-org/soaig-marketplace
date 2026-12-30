# Add a plugin to the marketplace

**Not open yet.** The marketplace opens to the plugins of the community with Soaig 1.0, once the interface of the plugins is stable. This guide describes how it will work, so that you can prepare your plugin and say what is missing. Until then, we do not merge a pull request that adds a plugin.

Your plugin stays in your repository, and you stay its owner. The marketplace only holds a few lines about it, in [`plugins.yaml`](plugins.yaml).

## 1. Write the plugin

1. Create a public repository from [soaig-plugin-template](https://github.com/soaig-org/soaig-plugin-template): click **Use this template**. A fork works too.
2. Write the plugin, with a check in `test.sh` for each of its behaviors. A plugin holds its own tests, in its repository. The ones in the folder `spec` of the plugin never enter its package.
3. Fill in `plugin/plugin.yaml`: the name, the version, the author, the summary, the description, the category, and the versions of Soaig that it supports. `issues` is the address where people report a problem. The marketplace reads them there.
4. Draw `plugin/logo.svg`, which the portal shows. [The format](docs/format.md) says what it accepts.
5. Add a license that allows everyone to use and share the plugin.
6. Push, and wait until the CI of your repository is green.

Choose a name that no other plugin has. It never changes afterwards.

## 2. Ask to add it

1. In the repository of your plugin, run `tools/propose.sh`. It says what is missing, or prints the lines to add.
2. Fork this repository and add these lines at the end of `plugins.yaml`:

   ```yaml
   plugins:
     - name: hello
       repository: https://github.com/you/soaig-plugin-hello
       path: plugin
       license: Apache-2.0
       versions:
         - version: 0.1.0
           commit: "3f1c0de5b7a94e2286d0c1f8a97b3e5d4c6f7081"
   ```

   Without the script, `git rev-parse HEAD` gives the commit. Keep the quotes: without them, YAML reads some commits as numbers.
3. Run `./test.sh`, which needs [uv](https://docs.astral.sh/uv/).
4. Open a pull request, with one plugin and a title such as `feat: add hello 0.1.0`. Its form asks for what the review needs.

The commit is what we review and what people install. A tag or a branch can move, a commit cannot: if you change your repository, nothing changes for anyone until a new pull request.

## 3. The checks

| Check | Today |
| --- | --- |
| `plugins.yaml` follows [its schema](plugins.schema.json) | Runs on each pull request |
| The name is free, and the name and the version are the ones of `plugin.yaml` | Runs on each pull request |
| The package builds from the commit | Runs on each pull request |
| The tests of the plugin pass | To build before the opening |
| The license is in the repository, and is the one that you declare | To build before the opening |

## 4. The review

A maintainer then reads the code. A plugin runs inside the gateway and sees all the traffic, so we refuse one that:

- sends data to a server that its documentation does not name, or that its settings do not choose
- downloads code, or hides what it does
- uses the internal modules of the gateway instead of the SDK, `require "soaig"`
- blocks a request while it waits, or lets a request pass when a protection fails, without saying so
- holds a compiled program: only Lua at first, because we must be able to read what runs
- does the same thing as another plugin under a name that looks like it

The review lowers the risk, it does not remove it. Every plugin of the community is shown with this warning:

> This plugin comes from a third party. Soaig is not responsible for its code, which sees all the traffic of the gateway. Install it only if you trust its author.

## 5. The publication

Once the pull request is merged, the marketplace builds the package itself from the commit, signs it, and adds it to [`marketplace.json`](marketplace.json) with its SHA-256. You have no package to send and no hash to compute. [The format](docs/format.md) has the details.

The portal shows your plugin as **Community**, and the official ones as **Official**. The administrator of a gateway has to accept the plugins of the community before installing one.

## Publish a new version

Change the version in `plugin.yaml` and in `handler.lua`, then open a pull request that adds the new version above the others, with its commit. The review reads what changed since the last one. Nobody is updated without asking for it.

A published version never changes and never leaves the list.

## Report a problem

- **A bug**: open an issue at the address that the plugin gives, `issues`, or in its repository.
- **A security issue**: tell its author in private, then us, with [a private report](https://github.com/soaig-org/soaig-marketplace/security/advisories/new). Never open a public issue.

A dangerous version gets `withdrawn`, with the reason: Soaig then refuses to install it. An author can ask for it too, with a pull request.
