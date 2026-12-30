<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/soaig-org/.github/main/assets/soaig-logo-dark.svg">
    <img src="https://raw.githubusercontent.com/soaig-org/.github/main/assets/soaig-logo.svg" width="120" alt="Soaig">
  </picture>
</p>

# soaig-marketplace

The catalog of plugins of [Soaig](https://github.com/soaig-org/soaig-core), the minimalist API Gateway + APP Gateway + AI Gateway + WAF, so that a gateway only holds the ones it needs.

This repository holds no code of a plugin. It lists the plugins, and a workflow builds, signs and publishes their packages in the [releases](https://github.com/soaig-org/soaig-marketplace/releases):

- **Official plugins.** Their code is in [`plugins/`](https://github.com/soaig-org/soaig-core/tree/main/plugins) of soaig-core, with the gateway that they are tested with. They are in the image of the gateway too. A plugin that you install here replaces the one of the image, and changes without a new version of Soaig.
- **Plugins of the community.** Their code stays in the repository of their author.

To install a plugin, open the page Marketplace of the portal, as an administrator.

| File | Role |
| --- | --- |
| [`plugins.yaml`](plugins.yaml) | The plugins, official and community, each with its repository and its commits |
| [`marketplace.json`](marketplace.json) | The catalog that Soaig reads, with the packages |
| [`plugins.schema.json`](plugins.schema.json), [`marketplace.schema.json`](marketplace.schema.json) | JSON Schemas of the two |
| [`docs/format.md`](docs/format.md) | Format of the packages, and how they are signed |

## Add your plugin

The marketplace opens to the plugins of the community with Soaig 1.0. [The guide](CONTRIBUTING.md) describes each step, from [soaig-plugin-template](https://github.com/soaig-org/soaig-plugin-template) to the publication.

Soaig is not responsible for the code of the plugins of third parties. A plugin sees all the traffic of the gateway: install one only if you trust its author.

## Check a change

[uv](https://docs.astral.sh/uv/) is the only requirement.

```bash
./test.sh
```

## License

[Apache 2.0](LICENSE). Each plugin has its own license, named in the catalog.
