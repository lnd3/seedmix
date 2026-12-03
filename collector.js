// seedmix browser collector (superplan D019). It only collects: the hashing
// and the decisions happen in the local backend (Go: Pool.AddBrowserEvents,
// then Pool.Ready and Pool.Sum).
//
//   const events = await seedmix.collect(box, { onProgress: p => bar.value = p });
//   await fetch("/api/seedmix", { method: "POST", headers: { "Content-Type": "application/json" },
//                                 body: JSON.stringify(events) });
//   seedmix.wipe(events);
//
// The minimums match the Go side, so the backend's Ready() normally agrees;
// if it answers "too regular" or "not enough", call collect again and post
// the new events into the same Pool.
(function (global) {
  "use strict";

  const MIN_EVENTS = 256;
  const MIN_SPAN_US = 2e6;
  const MIN_PATH = 2000;

  function collect(box, opts) {
    opts = opts || {};
    return new Promise(function (resolve) {
      const events = [];
      let path = 0, firstT = null, lastT = 0, prev = null;

      function progress() {
        const span = firstT === null ? 0 : lastT - firstT;
        return Math.max(0, Math.min(1, events.length / MIN_EVENTS, span / MIN_SPAN_US, path / MIN_PATH));
      }

      function add(e) {
        const r = box.getBoundingClientRect();
        const x = Math.round(e.clientX - r.left), y = Math.round(e.clientY - r.top);
        const t = Math.round((e.timeStamp || performance.now()) * 1000);
        if (prev) path += Math.hypot(x - prev[0], y - prev[1]);
        if (firstT === null) firstT = t;
        lastT = t;
        prev = [x, y];
        events.push([x, y, t]);
      }

      function onMove(e) {
        const list = e.getCoalescedEvents ? e.getCoalescedEvents() : [];
        if (list.length) list.forEach(add); else add(e);
        const p = progress();
        if (opts.onProgress) opts.onProgress(p);
        if (p >= 1) {
          box.removeEventListener("pointermove", onMove);
          resolve(events);
        }
      }

      box.style.touchAction = "none"; // touch moves the pointer, not the page
      box.addEventListener("pointermove", onMove);
    });
  }

  function wipe(events) {
    for (let i = 0; i < events.length; i++) events[i] = null;
    events.length = 0;
  }

  global.seedmix = { collect: collect, wipe: wipe };
})(typeof window !== "undefined" ? window : globalThis);
