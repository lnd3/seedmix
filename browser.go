package seedmix

import (
	_ "embed"
	"encoding/json"
	"errors"
)

// CollectorJS is the browser collector (collector.js). A product's local
// web UI serves it and uses seedmix.collect(); the page posts the events
// to its own backend, which feeds them to a Pool with AddBrowserEvents.
//
//go:embed collector.js
var CollectorJS []byte

// MaxBrowserBatch caps one post, so a page can't make the backend hash
// without end.
const MaxBrowserBatch = 20000

// AddBrowserEvents adds the collector's events: a JSON array of
// [x, y, tMicros]. They may arrive in several posts.
func (p *Pool) AddBrowserEvents(body []byte) error {
	var events [][3]int64
	if err := json.Unmarshal(body, &events); err != nil {
		return errors.New("seedmix: malformed events")
	}
	if len(events) > MaxBrowserBatch {
		return errors.New("seedmix: too many events in one post")
	}
	for i, e := range events {
		p.AddPointer(e[0], e[1], e[2])
		events[i] = [3]int64{}
	}
	return nil
}
