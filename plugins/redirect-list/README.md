# redirect-list

Sends former addresses to their new ones, from one list. For a website that moved, or whose pages changed their names.

```yaml
plugins:
  - name: former-pages
    plugin: redirect-list
    route: website
    config:
      status: 301
      redirects:
        - { from: /old-page, to: /new-page }
        - { from: /shop, to: "https://shop.example.com/" }
        - { from: /summer-sale, to: /sales, status: 302 }
        - { from: /closed-forum, status: 410 }
```

Every option is in [`schema.json`](schema.json).

## The status

`status` is the one of the whole list, `302` by default. A redirect may have its own.

| Status | Meaning |
| --- | --- |
| `301`, `308` | The page moved for good. Browsers remember it for a long time: try with `302` first |
| `302`, `307` | The page is elsewhere for now |
| `303` | Read the result there, with `GET` |
| `410` | The page is gone for good. It has no `to` |

With `307` and `308`, the client keeps its method and its body.

## Which addresses

- `from` is a whole path, from the root of the website, even when the route has its own path. It is not the start of one.
- `/page` and `/page/` are two addresses, and so are `/Page` and `/page`.
- An address with accents may be written as it reads, `/café`, or encoded, `/caf%C3%A9`. Both match, whatever the client sends.
- An address that is not in the list goes on to the service.
- The route must accept the former addresses. Those that no route accepts get a `404` before the plugin.
- The query of the client is added to the new address, unless `to` has its own.
- The plugin answers before the authentication: a key is not checked.

A redirect to the same path is ignored: it would never end. The plugin does not see longer loops, such as `/a` to `/b` and `/b` to `/a`, nor a whole address in `to` that leads back to `from`.

## Long lists

A list holds 5000 addresses at most. Write a long one in a file for `soaigctl`, or in the page Configuration of the portal, rather than row by row in the form. Its length does not slow the requests: the gateway looks for an address in a table.

To send every address to another scheme, host or port, use [`redirect`](https://github.com/soaig-org/soaig-core/tree/main/plugins/redirect).
