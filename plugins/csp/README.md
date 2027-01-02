# csp

Writes the Content Security Policy of a website, and shows what it blocks before you enforce it. The policy tells browsers where a page may load its scripts, styles and images from: a script that an attacker adds to a page then does not run.

```yaml
services:
  - name: shop
    host: shop.internal
    port: 8080

routes:
  - name: shop
    service: shop
    hosts: [shop.example.com]

plugins:
  - name: shop-policy
    plugin: csp
    route: shop
    config:
      mode: report
      policy:
        default-src: [self]
        img-src: [self, "data:", https://images.example.com]
        object-src: [none]
        base-uri: [self]
        frame-ancestors: [none]
```

Every option is in [`schema.json`](schema.json).

## Try a policy, then apply it

1. Start with the mode `report`. Nothing is blocked. Use the site for a few days, with its forms and its rare pages.
2. Read what the policy would block in the logs of the gateway:

   ```text
   csp: script-src-elem would block https://cdn.example.com on https://shop.example.com/cart
   ```

3. Add the sources that you know to the policy. What you do not know may be an attack, or a script that somebody forgot.
4. When the logs are quiet, change the mode to `block`. The reports go on: a page that changes later shows there.

## Write the policy

- The words have no quotes: `self`, `none`, `unsafe-inline`. The plugin adds them. You may also paste them with their quotes, as in `"'self'"`.
- A site is `https://cdn.example.com`, `cdn.example.com` or `*.example.com`. A name without a dot, such as `intranet`, needs its scheme: `http://intranet`.
- A scheme ends with a colon and goes between quotes in YAML: `"data:"`.
- To allow one script or one style written in a page, give its hash: `sha256-...`. The console of the browser shows it.

A wrong word is refused when you save, by the portal, the Admin API and `soaigctl`: an unknown directive, `unsafe-inlined`, `none` beside another source, or a word that means nothing in this directive.

`default-src` covers what loads, not `base-uri`, `form-action` nor `frame-ancestors`: give them too.

## The reports

Browsers send their reports to `/csp-reports`, after the path of the route: `/shop/csp-reports` for a route on `/shop`. The plugin answers them before the authentication, and the service never sees them. The route must accept the method `POST`, and not have `path_type: exact`.

| Where | What |
| --- | --- |
| Logs of the gateway | Each blocked source once an hour, with a page that asks for it. 100 lines an hour at most |
| Metric `soaig_csp_reports_total` | Every report, by `workspace`, `route`, `directive` and `disposition`, which is `report` or `enforce` |
| `http-log`, `fluent-bit` | The field `csp` of the request that brought the reports |

Only the scheme and the host of what is blocked are kept, and the address of the page without its query. The extensions of the browsers are left out.

Anybody can send a false report: check a source before you allow it.

## Limits

- One policy at a time: while a new one is tried in the mode `report`, the old one does not block. A policy that the service sends itself goes on.
- No nonce: a policy that needs one must come from the service, which writes the pages. A nonce in the configuration is refused, because it would be the same for every page.
- When the service sends a policy too, browsers apply both. `replace` removes the one of the service.
- A route with its own `csp` follows this one only, and not the one of its service.
- The directives `trusted-types`, `require-trusted-types-for` and `webrtc` are not there.
