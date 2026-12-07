// seedmix browser collector (superplan D019). It only collects: the hashing
// and the decisions happen in the local backend (Go: CheckBrowserRequest,
// Pool.AddBrowserEvents, then Pool.Ready and Pool.Sum).
//
//   const done = await seedmix.collect(box, {
//     send: batch => fetch("/api/seedmix", {
//       method: "POST",
//       headers: { "Content-Type": "application/json", "X-Seedmix-Token": token },
//       body: JSON.stringify(batch),
//     }),
//     onProgress: p => bar.value = p,
//     signal: controller.signal,   // optional: controller.abort() cancels
//   });
//
// Events go to the backend in small batches while the user moves (every
// 250 ms): the backend times each batch on arrival, so the two seconds of
// movement are measured on its own clock too. Each batch is wiped once
// sent. When collect resolves, ask the backend for Ready(); on "too
// regular" or "not enough", call collect again: the new events go into the
// same Pool. A rejected promise means it was cancelled or a send failed.
(function (global) {
  "use strict";

  const MIN_EVENTS = 256;
  const MIN_SPAN_US = 3e6;   // the backend wants 2 s on its own clock; batching costs some
  const MIN_PATH = 2000;
  const MAX_STEP = 150;      // as the backend: one jump isn't a long path
  const SEND_EVERY_MS = 250;

  function wipe(events) {
    for (let i = 0; i < events.length; i++) events[i] = null;
    events.length = 0;
  }

  function collect(box, opts) {
    opts = opts || {};
    if (typeof opts.send !== "function") throw new Error("seedmix.collect needs opts.send");
    return new Promise(function (resolve, reject) {
      let batch = [];
      let count = 0, path = 0, firstT = null, lastT = 0, prev = null;
      let sending = Promise.resolve();
      let finished = false;
      let aborted = false;
      let timer = null;

      function progress() {
        const span = firstT === null ? 0 : lastT - firstT;
        return Math.max(0, Math.min(1, count / MIN_EVENTS, span / MIN_SPAN_US, path / MIN_PATH));
      }

      function flush() {
        if (!batch.length) return sending;
        const out = batch;
        batch = [];
        // Every batch is wiped whatever happens: sent, refused, cancelled,
        // or queued behind a send that failed.
        sending = sending.then(function () {
          if (aborted) { wipe(out); return; }
          const body = out.slice();
          wipe(out);
          return Promise.resolve()
            .then(function () { return opts.send(body); })
            .then(function (res) {
              if (res && res.ok === false) throw new Error("seedmix: the backend refused the events");
            })
            .finally(function () { wipe(body); });
        }, function (err) {
          wipe(out);
          throw err;
        });
        return sending;
      }

      function stop() {
        finished = true;
        clearInterval(timer);
        box.removeEventListener("pointermove", onMove);
        if (opts.signal) opts.signal.removeEventListener("abort", onAbort);
      }

      function fail(err) {
        if (finished) return;
        aborted = true;
        stop();
        wipe(batch);
        reject(err);
      }

      function onAbort() { fail(new Error("seedmix: cancelled")); }

      function add(e) {
        const r = box.getBoundingClientRect();
        const x = Math.round(e.clientX - r.left), y = Math.round(e.clientY - r.top);
        const t = Math.round((e.timeStamp || performance.now()) * 1000);
        if (prev) path += Math.min(MAX_STEP, Math.hypot(x - prev[0], y - prev[1]));
        if (firstT === null) firstT = t;
        lastT = t;
        prev = [x, y];
        batch.push([x, y, t]);
        count++;
      }

      function onMove(e) {
        if (finished) return;
        const list = e.getCoalescedEvents ? e.getCoalescedEvents() : [];
        if (list.length) list.forEach(add); else add(e);
        const p = progress();
        if (opts.onProgress) opts.onProgress(p);
        if (p >= 1) {
          stop();
          prev = null;
          flush().then(function () { resolve(true); }, function (err) { wipe(batch); reject(err); });
        }
      }

      if (opts.signal) {
        if (opts.signal.aborted) return onAbort();
        opts.signal.addEventListener("abort", onAbort);
      }
      timer = setInterval(function () { flush().catch(fail); }, SEND_EVERY_MS);
      box.style.touchAction = "none"; // touch moves the pointer, not the page
      box.addEventListener("pointermove", onMove);
    });
  }

  global.seedmix = { collect: collect, wipe: wipe };
})(typeof window !== "undefined" ? window : globalThis);
