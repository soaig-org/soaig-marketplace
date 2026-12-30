<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/soaig-org/.github/main/assets/soaig-logo-dark.svg">
    <img src="https://raw.githubusercontent.com/soaig-org/.github/main/assets/soaig-logo.svg" width="120" alt="Soaig">
  </picture>
</p>

# soaig-marketplace

The plugins of [Soaig](https://github.com/soaig-org/soaig-core), the minimalist API Gateway + APP Gateway + AI Gateway + WAF, so that a gateway only holds the ones it needs.

A workflow builds, signs and publishes the packages in the [releases](https://github.com/soaig-org/soaig-marketplace/releases):

- **Official plugins.** Their code is in [`plugins/`](plugins), each with its documentation. The few plugins that an API gateway cannot do without are in [soaig-core](https://github.com/soaig-org/soaig-core/tree/main/plugins), and in the image of the gateway.
- **Plugins of the community.** Their code stays in the repository of their author.

An installed plugin replaces the one of the image, and changes without a new version of Soaig.

To install a plugin, open the page Marketplace of the portal, as an administrator.

| File | Role |
| --- | --- |
| [`plugins.yaml`](plugins.yaml) | The plugins, official and community, each with its repository and its commits |
| [`marketplace.json`](marketplace.json) | The catalog that Soaig reads, with the packages |
| [`plugins.schema.json`](plugins.schema.json), [`marketplace.schema.json`](marketplace.schema.json) | JSON Schemas of the two |
| [`plugins/`](plugins) | Code of the official plugins |
| [`plugins/waf/source/`](plugins/waf/source), [`plugins/data-mapper/source/`](plugins/data-mapper/source) | Engines of the plugins `waf` and `data-mapper`, in Rust. They are compiled in the packages, without their source |
| [`plugins/compression/source/`](plugins/compression/source) | Library of gzip of the plugin `compression`, in Rust, compiled the same way |
| [`docs/format.md`](docs/format.md) | Format of the packages, and how they are signed |

## Add your plugin

The marketplace opens to the plugins of the community with Soaig 1.0. [The guide](CONTRIBUTING.md) describes each step, from [soaig-plugin-template](https://github.com/soaig-org/soaig-plugin-template) to the publication.

Soaig is not responsible for the code of the plugins of third parties. A plugin sees all the traffic of the gateway: install one only if you trust its author.

## Check a change

```bash
./test.sh           # the catalog: needs uv
tests/plugins.sh    # the plugins, on a running Soaig: needs Docker
```

## License

[Apache 2.0](LICENSE). Each plugin has its own license, named in the catalog.
