package page

import (
	"context"
	"io"
	"math"
	mrand "math/rand" // test data only: simulated movement
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The local page's endpoints: a browser-like client moving for 3 s gets a
// key; requests another site or program could make are refused.
func TestCollectMouse(t *testing.T) {
	pr, pw := io.Pipe()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	type result struct {
		ok  bool
		err error
	}
	res := make(chan result, 1)
	go func() {
		in, err := Collect(ctx, pw, "a test key")
		res <- result{in != nil, err}
		pw.Close()
	}()
	buf := make([]byte, 4096)
	n, _ := pr.Read(buf)
	go io.Copy(io.Discard, pr)
	m := regexp.MustCompile(`http://127\.0\.0\.1:(\d+)(/[0-9a-f]+/)`).FindStringSubmatch(string(buf[:n]))
	if m == nil {
		t.Fatalf("no URL in %q", buf[:n])
	}
	base := "http://127.0.0.1:" + m[1] + m[2]

	page := get(t, base)
	tok := regexp.MustCompile(`const TOKEN = "([0-9a-f]{32})"`).FindStringSubmatch(page)
	if tok == nil || !strings.Contains(page, "seedmix.collect") {
		t.Fatal("page lacks the token or the collector")
	}
	post := func(path, body string, hdr ...string) int {
		req, _ := http.NewRequest("POST", base+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Seedmix-Token", tok[1])
		for i := 0; i+1 < len(hdr); i += 2 {
			if hdr[i] == "Host" {
				req.Host = hdr[i+1]
			} else {
				req.Header.Set(hdr[i], hdr[i+1])
			}
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for name, hdr := range map[string][]string{
		"a wrong token":   {"X-Seedmix-Token", strings.Repeat("0", 32)},
		"another site":    {"Origin", "https://evil.example", "Sec-Fetch-Site", "cross-site"},
		"a rebound name":  {"Host", "evil.example:" + m[1]},
		"no content type": {"Content-Type", "text/plain"},
	} {
		if code := post("events", "[[1,2,3]]", hdr...); code != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", name, code)
		}
	}

	// A wandering hand, posted every 250 ms for about 3 s.
	r := mrand.New(mrand.NewSource(1))
	x, y, h := 400.0, 300.0, 0.0
	var i int
	for round := 0; round < 13; round++ {
		var sb strings.Builder
		sb.WriteString("[")
		for k := 0; k < 31; k++ {
			h += r.NormFloat64() * 0.3
			x, y = x+6*math.Cos(h), y+6*math.Sin(h)
			if k > 0 {
				sb.WriteString(",")
			}
			sb.WriteString("[" + strconv.Itoa(int(x)) + "," + strconv.Itoa(int(y)) + "," + strconv.Itoa(i*8000) + "]")
			i++
		}
		sb.WriteString("]")
		if code := post("events", sb.String()); code != 200 {
			t.Fatalf("events: %d", code)
		}
		time.Sleep(250 * time.Millisecond)
	}
	if code := post("done", "{}"); code != 200 {
		t.Fatalf("done: %d", code)
	}
	if got := <-res; !got.ok || got.err != nil {
		t.Fatalf("Collect: %v", got.err)
	}
}

func get(t *testing.T, url string) string {
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}
