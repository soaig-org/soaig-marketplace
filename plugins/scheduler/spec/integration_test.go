package spec

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // the zones that Go knows, to compare with those of the gateway

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

// Each route is in another time zone. One closes around the present hour of its zone, and
// the other opens then.
func TestScheduler(t *testing.T) {
	zones := []string{"UTC", "Europe/Paris", "America/New_York", "Asia/Kolkata", "Africa/Casablanca", "Pacific/Chatham"}
	var file strings.Builder
	file.WriteString("services: [{name: echo, host: echo, port: 8080}]\nroutes:\n")
	for i := range zones {
		fmt.Fprintf(&file, "  - {name: closed-%d, service: echo, hosts: [HOST], paths: [/closed/%d]}\n", i, i)
		fmt.Fprintf(&file, "  - {name: open-%d, service: echo, hosts: [HOST], paths: [/open/%d]}\n", i, i)
	}
	file.WriteString("plugins:\n")
	ends := make([]time.Time, len(zones))
	for i, zone := range zones {
		location, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().In(location).Truncate(time.Minute)
		start := now.Add(-time.Hour)
		ends[i] = now.Add(time.Hour)
		plugin := "  - {name: %s-%d, plugin: scheduler, route: %s-%d, config: {timezone: %s, closed: [{days: [%s], from: \"%s\", to: \"%s\"}]}}\n"
		fmt.Fprintf(&file, plugin, "closed", i, "closed", i, zone, day(start), start.Format("15:04"), ends[i].Format("15:04"))
		fmt.Fprintf(&file, plugin, "open", i, "open", i, zone, day(ends[i]), ends[i].Format("15:04"), ends[i].Add(time.Hour).Format("15:04"))
	}
	host := stack.Workspace(t, file.String())
	for i, zone := range zones {
		response, body := stack.Send(t, host, "GET", fmt.Sprintf("/closed/%d", i), "", nil)
		if response.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, `"closed"`) {
			t.Errorf("%s: got %s %s in a period", zone, response.Status, body)
		}
		wait, _ := strconv.Atoi(response.Header.Get("Retry-After"))
		if gap := time.Until(ends[i]) - time.Duration(wait)*time.Second; gap.Abs() > 5*time.Second {
			t.Errorf("%s: Retry-After is %d, %s away from the opening", zone, wait, gap)
		}
		if response, body = stack.Send(t, host, "GET", fmt.Sprintf("/open/%d", i), "", nil); response.StatusCode != http.StatusOK {
			t.Errorf("%s: got %s %s out of a period", zone, response.Status, body)
		}
	}
}

func day(date time.Time) string { return strings.ToLower(date.Weekday().String()) }

func TestRefusedSettings(t *testing.T) {
	stack.Refuses(t, "scheduler", map[string]string{
		`"config":{"closed":[{"days":["monday"]}]}`:                                "timezone",
		`"config":{"timezone":"Mars/Olympus","closed":[{"days":["monday"]}]}`:      "config.timezone",
		`"config":{"timezone":"UTC","closed":[{"days":["monday"],"from":"8:00"}]}`: "config.closed",
		`"config":{"timezone":"UTC","closed":[{"days":["monday"],"to":"25:00"}]}`:  "config.closed",
		`"config":{"timezone":"UTC","closed":[]}`:                                  "config.closed",
	})
}
