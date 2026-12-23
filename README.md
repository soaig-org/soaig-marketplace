<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/soaig-org/.github/main/assets/soaig-logo-dark.svg">
    <img src="https://raw.githubusercontent.com/soaig-org/.github/main/assets/soaig-logo.svg" width="120" alt="Soaig">
  </picture>
</p>

# soaig-marketplace

The catalog of plugins of [Soaig](https://github.com/soaig-org/soaig-core), so that a gateway only holds the ones it needs.

**In preparation.** The catalog is empty, and no version of Soaig reads it yet. Today, the official plugins are in the image of the gateway.

| File | Role |
| --- | --- |
| [`marketplace.json`](marketplace.json) | The catalog |
| [`marketplace.schema.json`](marketplace.schema.json) | JSON Schema of the catalog |
| [`docs/format.md`](docs/format.md) | Format of the packages, and how they are signed |

To write a plugin, start from [soaig-plugin-template](https://github.com/soaig-org/soaig-plugin-template).

## Check a change

[uv](https://docs.astral.sh/uv/) is the only requirement.

```bash
./test.sh
```

## License

[Apache 2.0](LICENSE). Each plugin has its own license, named in the catalog.
