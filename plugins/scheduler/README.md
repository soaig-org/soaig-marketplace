# scheduler

Closes an API at the hours that you choose for each day of the week: a back office at night, a partner at the weekend, a service during its weekly maintenance.

```yaml
plugins:
  - name: office-hours
    plugin: scheduler
    service: back-office
    config:
      timezone: Europe/Paris
      closed:
        - days: [saturday, sunday]
        - days: [monday, tuesday, wednesday, thursday, friday, saturday, sunday]
          from: "20:00"
          to: "08:00"
```

Here the back office is open from Monday to Friday, from 08:00 to 20:00. The night of Sunday is in the list so that Monday opens at 08:00, and not at midnight. Every option is in [`schema.json`](schema.json).

## The periods

- Without `from`, a period starts at midnight. Without `to`, it ends at the end of the day.
- When `to` is not after `from`, the period ends on the next day. `days` are the ones on which it starts.
- The API is closed at `from`, and open at `to`.
- Periods may overlap. To open a day, leave it out: there is no list of the hours when the API is open.
- A route with its own `scheduler` follows this one only, and not the one of its service.
- Put the hours between quotes.

## The clock

The hours are the ones that people read in `timezone`, summer time included: 08:00 stays 08:00 all year. In the night when the clock goes back, an hour comes twice, and a period that covers it applies twice.

The time comes from the clock of the server that runs the gateway, and the dates of summer time from the image of Soaig. A country that changes its rules needs a newer image.

## What the client gets

A 503 with the code `closed`, before the authentication, and the `message` that you write. `Retry-After` gives the seconds until the opening. Without any opening in the week, this header is not there.

The service does not receive the request, and the portal does not count this 503 as an error of the service.

## Limits

- A request that started before the closing goes on. A stream or a WebSocket connection stays open until its end.
- The same hours come back each week. For a public holiday, turn the route or the service off in the portal.
