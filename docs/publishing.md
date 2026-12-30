# Publish a plugin

For the maintainers.

1. Merge the pull request that adds a version to `plugins.yaml`. The workflow **Publish** starts. It compiles the plugins that have a `build`, for each platform and without the key, then waits for an approval.
2. Approve it. It packs the new versions from their commits, signs them with their SBOM, and creates one release for each, named after the plugin and the version.
3. Each release also holds `marketplace.json`, the catalog with the new versions. Open a pull request that puts it in place of the one of this repository. Soaig sees the new versions once it is merged.

A version marked `withdrawn` has no package to build: run `tools/catalog.py build` with any key, and open a pull request with the `marketplace.json` that it writes.

## The key

The gateways trust the plugins that the official key signed. Whoever holds its private part can run code in all of them.

- The private key is the secret `MARKETPLACE_KEY` of the environment `release`, which only runs from `main` and with an approval. A copy stays offline, in the password manager of the owner of the project. It is never in a repository, in a message or in a log.
- The public key is `keys/official.pub`.

To create them, on a machine with OpenSSL 3:

```bash
openssl genpkey -algorithm ed25519 -out marketplace.key
openssl pkey -in marketplace.key -pubout -out official.pub
```
