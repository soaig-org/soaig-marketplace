# cloudflare

For an API or a site behind [Cloudflare](https://www.cloudflare.com/). It refuses what does not come from Cloudflare, and finds who the visitor is.

```yaml
plugins:
  - name: behind-cloudflare
    plugin: cloudflare
```

Without `route` nor `service`, it runs on every route of the workspace. Every option is in [`schema.json`](schema.json).

## What it does

- **Only Cloudflare passes.** A request from another address gets a 403: nobody goes around the protections of Cloudflare by calling your server directly.
- **The visitor has their own address.** `CF-Connecting-IP` gives it. The plugins that run next see it, such as [`ban`](../ban), [`waf`](../waf), [`ip-restriction`](https://github.com/soaig-org/soaig-core/tree/main/plugins/ip-restriction) and [`rate-limiting`](https://github.com/soaig-org/soaig-core/tree/main/plugins/rate-limiting). So do the logs, and your service in `X-Real-IP`.
- **The visitor has a country.** `CF-IPCountry` gives it to the logs and to the page Security of the portal.
- **The logs hold `cf_ray`**, the number of the request at Cloudflare, to find it on both sides.

Your service receives the headers of Cloudflare as they came, and can believe them: `CF-IPCountry`, or the city and the region when you add them in Cloudflare.

## Filter by country

Add [`geoip`](../geoip), 0.4.0 or later, to the same route. It uses the country that Cloudflare found, and its own database only when Cloudflare does not know. It also fills the map of the page Fleet.

```yaml
plugins:
  - name: behind-cloudflare
    plugin: cloudflare
  - name: countries
    plugin: geoip
    config:
      allow: [FR, BE, CH]
```

Cloudflare sends the country when *IP geolocation* is on, in the settings *Network* of the domain.

## Call without Cloudflare

Your monitoring or your offices may call the gateway directly. List them in `never`:

```yaml
config:
  never: [192.0.2.7, 10.0.0.0/8]
```

They keep their own address, and the headers of Cloudflare that they send are removed.

## The addresses of Cloudflare

The plugin holds [the list that Cloudflare publishes](https://www.cloudflare.com/ips/), which last changed in September 2023. The gateway calls nobody to read it. If Cloudflare changes it, install the new version of the plugin, or write the whole list in `ranges`.

## Limits

- **These addresses are shared by all the customers of Cloudflare.** Someone who knows the address of your server can call it from a program in their own account, a Worker, and even choose `CF-Connecting-IP`. To prove that a request comes from your account, turn on [Authenticated Origin Pulls](https://developers.cloudflare.com/ssl/origin-configuration/authenticated-origin-pull/) with a certificate of your own, and ask for it in the workspace. Or open no port, with [Cloudflare Tunnel](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/), and put the address of its connector in `ranges`.
- A request that no route accepts gets a 404 before the plugins, from any address. A firewall in front of the gateway also refuses these ones.
- In the mode *Flexible* of Cloudflare, which calls your server in HTTP, the gateway sees `http`. Prefer *Full (strict)*, or put the addresses of Cloudflare in `SOAIG_TRUSTED_PROXIES`.
- When a rule of Cloudflare removes the addresses of the visitors, all of them have the one of Cloudflare.
