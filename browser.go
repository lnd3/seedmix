package seedmix

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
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

// TokenHeader carries the session token the page got from the product.
const TokenHeader = "X-Seedmix-Token"

// NewBrowserToken makes a session token for one collection: put it in the
// page, have the page send it in TokenHeader, and pass it to
// CheckBrowserRequest.
func NewBrowserToken() string {
	var b [16]byte
	rand.Read(b[:]) // a session token, not key material
	return hex.EncodeToString(b[:])
}

// CheckBrowserRequest refuses a post of events that anyone but the
// product's own page could have made:
//   - it must be a POST of application/json, which a page on another site
//     can't send without the browser asking the server first;
//   - when the browser says where it came from (Sec-Fetch-Site, Origin),
//     that must be this same site;
//   - the Host must be one of hosts, or this machine (localhost,
//     127.0.0.1, ::1) when none are given. Otherwise a site could point its
//     own name at 127.0.0.1 (DNS rebinding), be "same origin", read the
//     page and its token, and fill the Pool with events it knows;
//   - TokenHeader must carry token.
//
// Limit the body to MaxBrowserBody when reading it.
func CheckBrowserRequest(r *http.Request, token string, hosts ...string) error {
	if r.Method != http.MethodPost {
		return errors.New("seedmix: events must be POSTed")
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return errors.New("seedmix: events must be application/json")
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(r.Host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if len(hosts) == 0 {
		hosts = []string{"localhost", "127.0.0.1", "::1"}
	}
	if !slices.Contains(hosts, strings.ToLower(host)) {
		return errors.New("seedmix: events for another host")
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
	if token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get(TokenHeader)), []byte(token)) != 1 {
		return errors.New("seedmix: missing or wrong session token")
	}
	return nil
}
