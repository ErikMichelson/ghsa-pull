// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

// Package reporting sends privacy-preserving error reports when configured.
package reporting

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/ErikMichelson/ghsa-pull/internal/version"
	"github.com/getsentry/sentry-go"
)

// DSN is populated at build time. An empty value disables reporting.
var DSN string

// Reporter owns an optional, independent Sentry client.
type Reporter struct {
	client *sentry.Client
}

// New creates a new error reporter instance based on build-time DSN
func New() *Reporter {
	if DSN == "" || os.Getenv("DO_NOT_TRACK") == "1" {
		return &Reporter{}
	}
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:         DSN,
		Release:     version.Version,
		Environment: "production",
		DataCollection: &sentry.DataCollection{
			UserInfo:   sentry.Set(false),
			Cookies:    &sentry.KeyValueCollectionBehavior{Mode: sentry.CollectionOff},
			HTTPBodies: []sentry.BodyType{},
			HTTPHeaders: &sentry.HeaderCollectionConfig{
				Request:  &sentry.KeyValueCollectionBehavior{Mode: sentry.CollectionOff},
				Response: &sentry.KeyValueCollectionBehavior{Mode: sentry.CollectionOff},
			},
			QueryParams: &sentry.KeyValueCollectionBehavior{Mode: sentry.CollectionOff},
		},
		EnableTracing:        false,
		DisableClientReports: true,
		Integrations:         func([]sentry.Integration) []sentry.Integration { return nil },
		BeforeSend: func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
			if os.Getenv("DO_NOT_TRACK") == "1" {
				return nil
			}
			// The SDK adds the local hostname even with PII collection off, therefore we override the event
			return &sentry.Event{
				EventID: event.EventID, Timestamp: event.Timestamp,
				Level: event.Level, Platform: event.Platform, Release: event.Release,
				Environment: event.Environment, Sdk: event.Sdk, Exception: event.Exception,
			}
		},
	})
	if err != nil {
		return &Reporter{}
	}
	return &Reporter{client: client}
}

// Error reports a failure without including error text, which may contain
// credentials, private repository names, or local file paths.
func (r *Reporter) Error(err error) {
	message := "CLI execution failed"
	var pathErr *os.PathError
	var urlErr *url.Error
	switch {
	case errors.As(err, &urlErr):
		message = "Network request failed"
	case errors.As(err, &pathErr):
		message = "Filesystem operation failed"
	}
	r.capture("Error", message, nil)
}

// Panic reports a panic without including its potentially sensitive value.
// Call this from a deferred function after recover, then re-panic.
func (r *Reporter) Panic() {
	if r.client == nil || os.Getenv("DO_NOT_TRACK") == "1" {
		return
	}
	stack := sentry.NewStacktrace()
	if stack != nil {
		for i := range stack.Frames {
			frame := &stack.Frames[i]
			frame.Filename = filepath.Base(frame.Filename)
			frame.AbsPath = ""
			frame.PreContext = nil
			frame.ContextLine = ""
			frame.PostContext = nil
			frame.Vars = nil
		}
	}
	r.capture("Panic", "CLI panicked", stack)
}

func (r *Reporter) capture(kind, message string, stack *sentry.Stacktrace) {
	if r.client == nil || os.Getenv("DO_NOT_TRACK") == "1" {
		return
	}
	event := sentry.NewEvent()
	event.Level = sentry.LevelError
	event.Exception = []sentry.Exception{{Type: kind, Value: message, Stacktrace: stack}}
	r.client.CaptureEvent(event, nil, nil)
}

// Flush waits briefly for pending reports before the process exits.
func (r *Reporter) Flush() {
	if r.client != nil && os.Getenv("DO_NOT_TRACK") != "1" {
		r.client.Flush(2 * time.Second)
	}
}
