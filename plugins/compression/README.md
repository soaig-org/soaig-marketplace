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
| A list of commits, GitHub | 114 KB | −83% | −82% | −82% |
| Every version of a package, npm | 453 KB | −90% | −91% | −88% |
| A list of issues, GitHub | 131 KB | −93% | −94% | −92% |

Here is what each level gives, and the processor time that each answer takes, on one core of a development machine (Intel Xeon at 2.1 GHz). The answer of 2 KB is an invented list of orders, the two others are lists of issues of GitHub, among the answers that compress the best:

| | 2 KB | 32 KB | 723 KB | Memory for each answer in progress |
| --- | --- | --- | --- | --- |
| `zstd`, `fast` | −76%, 0.022 ms | −91%, 0.043 ms | −94%, 0.54 ms | 0.3 MB |
| `zstd`, `balanced` | −76%, 0.025 ms | −91%, 0.048 ms | −94%, 0.56 ms | 0.5 MB |
| `zstd`, `small` | −77%, 0.032 ms | −92%, 0.23 ms | −95%, 2.4 ms | 2.8 MB |
| `br`, `fast` | −75%, 0.010 ms | −85%, 0.078 ms | −83%, 2.5 ms | 0.1 MB |
| `br`, `balanced` | −77%, 0.032 ms | −92%, 0.16 ms | −95%, 2.9 ms | 0.8 MB |
| `br`, `small` | −78%, 0.037 ms | −92%, 0.26 ms | −95%, 5.0 ms | 1.6 MB |
| `gzip`, `fast` | −75%, 0.023 ms | −89%, 0.053 ms | −92%, 1.4 ms | 0.3 MB |
| `gzip`, `balanced` | −76%, 0.027 ms | −91%, 0.089 ms | −93%, 2.1 ms | 0.3 MB |
| `gzip`, `small` | −76%, 0.030 ms | −91%, 0.16 ms | −94%, 4.2 ms | 0.3 MB |

This time only counts the compression, and changes with the processor and with the answers. In the gateway, count what surrounds it too. On the same machine, with a single worker, answers of 32 KB and the level `balanced`:

| | Answers per second | More time for each answer |
| --- | --- | --- |
| Without the plugin | 19,400 | |
| `zstd` | 5,600 | 0.13 ms |
| `gzip` | 4,100 | 0.19 ms |
| `br` | 2,400 | 0.36 ms |

Multiply this extra time by the number of compressed answers per second to know what you need: 1,000 answers per second with `zstd` take 0.13 core more.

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
