// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

package reporting

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/getsentry/sentry-go"
)

func TestReporting(t *testing.T) {
	requests := make(chan string, 5)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request: %v", err)
		}
		requests <- r.URL.Path + "\n" + string(body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	oldDSN := DSN
	t.Cleanup(func() { DSN = oldDSN })
	dsn := strings.Replace(server.URL, "http://", "http://public@", 1) + "/42"
	t.Setenv("SENTRY_DSN", dsn)
	t.Setenv("DO_NOT_TRACK", "")

	// A runtime DSN must not enable a locally built binary.
	DSN = ""
	disabled := New()
	disabled.Error(errors.New("sensitive input"))
	disabled.Flush()
	if disabled.client != nil {
		t.Fatal("runtime DSN enabled reporting")
	}

	DSN = dsn
	t.Setenv("DO_NOT_TRACK", "1")
	if New().client != nil {
		t.Fatal("DO_NOT_TRACK did not disable initialization")
	}

	t.Setenv("DO_NOT_TRACK", "")
	reporter := New()
	if reporter.client == nil {
		t.Fatal("configured reporter is disabled")
	}
	collection := reporter.client.GetDataCollection()
	if !collection.UserInfo.IsSet || collection.UserInfo.Value ||
		collection.Cookies.Mode != sentry.CollectionOff ||
		collection.HTTPHeaders.Request.Mode != sentry.CollectionOff ||
		collection.HTTPHeaders.Response.Mode != sentry.CollectionOff ||
		collection.QueryParams.Mode != sentry.CollectionOff ||
		collection.HTTPBodies == nil || len(collection.HTTPBodies) != 0 {
		t.Fatalf("unexpected data collection settings: %+v", collection)
	}
	t.Setenv("DO_NOT_TRACK", "1")
	reporter.Error(errors.New("sensitive input"))
	t.Setenv("DO_NOT_TRACK", "")
	reporter.Flush()
	select {
	case body := <-requests:
		t.Fatalf("disabled reporter sent: %s", body)
	default:
	}

	reporter.Error(errors.New("sensitive input"))
	reporter.Panic()
	reporter.Flush()
	for _, kind := range []string{"Error", "Panic"} {
		select {
		case body := <-requests:
			parts := strings.Split(body, "\n")
			if len(parts) < 4 || parts[0] != "/api/42/envelope/" {
				t.Fatalf("unexpected Sentry request: %s", body)
			}
			var item map[string]any
			if err := json.Unmarshal([]byte(parts[2]), &item); err != nil || item["type"] != "event" {
				t.Fatalf("unexpected envelope item: %s", body)
			}
			var event map[string]any
			if err := json.Unmarshal([]byte(parts[3]), &event); err != nil {
				t.Fatalf("invalid event: %v", err)
			}
			for _, field := range []string{"server_name", "user", "request", "breadcrumbs", "contexts", "extra", "modules"} {
				if _, ok := event[field]; ok {
					t.Errorf("event contains %s: %s", field, body)
				}
			}
			if hostname, _ := os.Hostname(); hostname != "" && strings.Contains(parts[3], hostname) {
				t.Errorf("event contains hostname: %s", body)
			}
			if strings.Contains(parts[3], "sensitive input") {
				t.Errorf("event contains error text: %s", body)
			}
			if !strings.Contains(parts[3], `"type":"`+kind+`"`) {
				t.Errorf("missing %s exception: %s", kind, body)
			}
			if kind == "Panic" && (!strings.Contains(parts[3], `"stacktrace"`) || strings.Contains(parts[3], `"abs_path"`)) {
				t.Errorf("panic stack missing or includes absolute paths: %s", body)
			}
		default:
			t.Fatalf("missing %s report", kind)
		}
	}
	select {
	case body := <-requests:
		t.Fatalf("unexpected extra request: %s", body)
	default:
	}
}
