<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/soaig-org/.github/main/assets/soaig-logo-dark.svg">
    <img src="https://raw.githubusercontent.com/soaig-org/.github/main/assets/soaig-logo.svg" width="120" alt="Soaig">
  </picture>
</p>

# soaig-marketplace

The catalog of plugins of [Soaig](https://github.com/soaig-org/soaig-core), the minimalist API Gateway + APP Gateway + AI Gateway + WAF, so that a gateway only holds the ones it needs.

**In preparation.** The first official plugins need Soaig 0.6.0, which is not released yet. They are still in the image of the gateway too.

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
