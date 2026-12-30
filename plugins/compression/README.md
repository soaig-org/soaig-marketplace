# compression

Compresses the answers on their way to the clients, with Zstandard, Brotli or gzip. A text answer becomes smaller, and arrives sooner on a slow network: 2 to 15 times in the measurements below, depending on its content.

This plugin is not in the image of the gateway, which stays small for those who do not need it. An administrator installs it from the page Marketplace of the portal. Its package brings the libraries: Brotli and Zstandard, and for gzip [zlib-rs](https://github.com/trifectatechfoundation/zlib-rs), faster than the zlib of the image. A gateway whose volume `/var/lib/soaig` is mounted with `noexec` cannot load them, and refuses a configuration that uses this plugin.

```yaml
plugins:
  - name: catalog-compression
    plugin: compression
    service: catalog
```

The client says in `Accept-Encoding` what it can read. Among these encodings, the gateway takes the one that the client prefers, then the first one of your list. To choose yourself:

```yaml
    config:
      encodings: [br, gzip]
      level: small
```

Every option is in [`schema.json`](schema.json).

## Which encoding, which level

The gain mostly depends on the content: the more an answer repeats the same texts, the more it compresses. Here is the part of the size that disappears at the level `balanced`, on real answers of public services:

| | Size | `zstd` | `br` | `gzip` |
| --- | --- | --- | --- | --- |
| A version of a package, npm | 3.7 KB | −49% | −51% | −51% |
| A package, PyPI | 10 KB | −62% | −64% | −63% |
| A repository, GitHub | 7.3 KB | −76% | −77% | −77% |
| An HTML page, the home of soaig.org | 119 KB | −81% | −83% | −81% |
| A list of commits, GitHub | 114 KB | −83% | −82% | −81% |
| Every version of a package, npm | 453 KB | −90% | −91% | −88% |
| A list of issues, GitHub | 131 KB | −93% | −94% | −92% |

Here is what each level gives on a JSON answer of 32 KB, taken from the public API of GitHub, with a gateway limited to one core of an Apple M5 Pro. The memory was measured on a Linux server:

| Encoding | Level | Size removed | Answers per second | More processor time for each answer | Memory for each answer in progress |
| --- | --- | --- | --- | --- | --- |
| Without the plugin | | | 49,100 | | |
| `zstd` | `fast` | −86% | 16,200 | 0.04 ms | 0.3 MB |
| `zstd` | `balanced` | −87% | 16,100 | 0.04 ms | 0.5 MB |
| `zstd` | `small` | −87% | 7,600 | 0.11 ms | 2.8 MB |
| `gzip` | `fast` | −85% | 11,500 | 0.07 ms | 0.3 MB |
| `gzip` | `balanced` | −86% | 9,900 | 0.08 ms | 0.3 MB |
| `gzip` | `small` | −87% | 8,200 | 0.10 ms | 0.3 MB |
| `br` | `fast` | −82% | 11,100 | 0.07 ms | 0.1 MB |
| `br` | `balanced` | −87% | 7,500 | 0.11 ms | 0.8 MB |
| `br` | `small` | −87% | 5,700 | 0.16 ms | 1.6 MB |

The time grows with the answer. For an HTML page of 119 KB at the level `balanced`, count 0.13 ms with `zstd`, 0.32 ms with `gzip` and 0.50 ms with `br`.

These numbers change with the processor and with the answers. Multiply the extra time by the number of compressed answers per second to know what you need: 1,000 answers of 32 KB per second with `zstd` at the level `balanced` take 0.04 core more.

This time is taken from the other requests. On a fast network between your own services, leave the plugin out.

## What is compressed

The answers 200 to 203 whose type is in `types`: by default JSON, XML, HTML, CSS, JavaScript, CSV and plain text. These ones go through unchanged:

- an answer that the service already compressed. To let the gateway do it instead, remove `Accept-Encoding` from the requests with [`request-transformer`](https://github.com/soaig-org/soaig-core/tree/main/plugins/request-transformer): the plugin still knows what the client accepts;
- an answer smaller than `min_bytes`, 1024 by default;
- a part of an answer (206), an error, an answer to `HEAD`;
- an answer with `Cache-Control: no-transform`, or with a digest of its bytes (`Content-Digest`, `Digest`, `Content-MD5`);
- a call of gRPC, which has its own compression.

A stream of events is not in `types` by default. Add `text/event-stream` to compress it: each event still leaves at once. Each open stream then keeps the memory of the table above. When the service sends an answer without its length, its parts leave at once too, and the result is about 5% larger.

## What changes for the client

- `Content-Encoding` names the encoding, and `Content-Length` disappears.
- `Vary: Accept-Encoding` tells the caches that another client may receive something else.
- `ETag` becomes weak, with `W/` in front. A client that sends it back in `If-None-Match` still gets a 304 when the service compares it as HTTP asks.

## Secrets and compression

The size of a compressed answer can reveal a secret that it holds, even over HTTPS, when the same answer repeats a text of the request: another site makes the browser of a user send many requests, and watches the sizes. This is the attack [BREACH](https://www.breachattack.com/).

It needs a browser that adds the rights of its user by itself. So the plugin does not compress the answers to the requests with a cookie or with `Authorization: Basic`. The clients with a key or a token are not concerned.

A website whose visitors all have cookies then gains nothing. When no answer holds both a secret and a text of the request, turn on `with_cookies`. If your users are known by the certificate of their browser or by their address, the plugin cannot see it: put it only on the routes without secret.

## With the other plugins

This plugin comes last. The others see the answer as the service wrote it, and [`response-cache`](../response-cache) keeps it that way: each client then receives the encoding that it accepts, compressed again each time. Do not give this plugin a higher priority than the ones that read the answers.
