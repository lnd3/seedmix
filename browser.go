package seedmix

import (
	_ "embed"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/url"
)

// CollectorJS is the browser collector (collector.js). A product's local
// web UI serves it and uses seedmix.collect(); the page posts the events
// to its own backend as they come, which feeds them to a Pool with
// AddBrowserEvents.
//
//go:embed collector.js
var CollectorJS []byte

// MaxBrowserBatch caps the events in one post, and MaxBrowserBody its
// size, so a page can't make the backend parse or hash without end.
const (
	MaxBrowserBatch = 20000
	MaxBrowserBody  = MaxBrowserBatch * 64
)

var errMalformed = errors.New("seedmix: malformed events")

// AddBrowserEvents adds the collector's events: a JSON array of
// [x, y, tMicros]. They arrive in several posts while the user moves; the
// Pool times each post on arrival, so one post of everything isn't enough.
// Check the request first with CheckBrowserRequest.
func (p *Pool) AddBrowserEvents(body []byte) error {
	if len(body) > MaxBrowserBody {
		return errors.New("seedmix: post too large")
	}
	var events [][]int64
	if err := json.Unmarshal(body, &events); err != nil {
		return errMalformed
	}
	defer func() {
		for _, e := range events {
			clear(e)
		}
	}()
	if len(events) > MaxBrowserBatch {
		return errors.New("seedmix: too many events in one post")
	}
	for _, e := range events {
		if len(e) != 3 {
			return errMalformed
		}
	}
	for _, e := range events {
		if err := p.AddPointer(e[0], e[1], e[2]); err != nil {
			return err
		}
	}
	return nil
}

// CheckBrowserRequest refuses a post of events that another web page could
// have made:
//   - it must be a POST of application/json, which a page on another site
//     can't send without the browser asking the server first;
//   - when the browser says where it came from (Sec-Fetch-Site, Origin),
//     that must be this same site.
//
// The product adds its own session check on top: a token the page got
// from the product, sent in a header, so no other local program or page
// can feed the Pool. Limit the body to MaxBrowserBody when reading it.
func CheckBrowserRequest(r *http.Request) error {
	if r.Method != http.MethodPost {
		return errors.New("seedmix: events must be POSTed")
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return errors.New("seedmix: events must be application/json")
	}
	if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" {
		return errors.New("seedmix: events from another site")
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		if err != nil || u.Host != r.Host {
			return errors.New("seedmix: events from another origin")
		}
	}
	return nil
}
