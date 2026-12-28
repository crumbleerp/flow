package graphql

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	g "github.com/ccbrown/api-fu/graphql"
	"github.com/crumbleerp/flow/event"
	"github.com/crumbleerp/flow/internal/engine"
)

func stream(w http.ResponseWriter, r *http.Request, req *g.Request, app *engine.App) {
	if !acceptsStream(r.Header.Values("Accept")) {
		reject(w, 406, "subscriptions require Accept: text/event-stream")
		return
	}
	value, errs := g.Subscribe(req)
	if len(errs) > 0 {
		respond(w, 400, g.Response{Errors: errs})
		return
	}
	opts, ok := value.(event.Options)
	if !ok {
		reject(w, 400, "expected an events subscription")
		return
	}
	next := make(chan event.Event)
	sub, err := app.Subscribe(r.Context(), opts, func(ctx context.Context, e event.Event) error {
		select {
		case next <- e:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	if err != nil {
		reject(w, 400, public(err).Error())
		return
	}
	defer sub.Close()
	done := make(chan error, 1)
	go func() { done <- sub.Wait() }()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	control := http.NewResponseController(w)
	send := func(frame string) error {
		_ = control.SetWriteDeadline(time.Now().Add(15 * time.Second))
		defer control.SetWriteDeadline(time.Time{})
		if _, err := fmt.Fprint(w, frame); err != nil {
			return err
		}
		return control.Flush()
	}
	if send(": ready\n\n") != nil {
		return
	}
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if send(": keepalive\n\n") != nil {
				return
			}
		case err := <-done:
			if err != nil {
				data, _ := json.Marshal(g.Response{Errors: []*g.Error{{Message: public(err).Error()}}})
				if send("event: next\ndata: "+string(data)+"\n\n") != nil {
					return
				}
			}
			_ = send("event: complete\ndata: {}\n\n")
			return
		case e := <-next:
			req.InitialValue = envelope(e)
			data, err := json.Marshal(g.Execute(req))
			if err != nil || send("event: next\ndata: "+string(data)+"\n\n") != nil {
				return
			}
		}
	}
}

func acceptsStream(headers []string) bool {
	for _, header := range headers {
		for part := range strings.SplitSeq(header, ",") {
			media, params, err := mime.ParseMediaType(part)
			if err != nil || media != "text/event-stream" {
				continue
			}
			q, ok := params["q"]
			if !ok {
				return true
			}
			if weight, err := strconv.ParseFloat(q, 64); err == nil && weight > 0 && weight <= 1 {
				return true
			}
		}
	}
	return false
}
