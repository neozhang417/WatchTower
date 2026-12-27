// Begin when the answer is submitted. Call rendered() after committing the
// first content to the DOM. Two frames allow a paint between callbacks.
// Only the duration leaves this helper. The caller owns correlation and I/O.
export function beginWait(onVisible) {
  const start = performance.now();
  let frame = 0;
  let done = document.hidden;
  function cancel() {
    done = true;
    cancelAnimationFrame(frame);
    document.removeEventListener("visibilitychange", cancel);
  }
  if (!done) document.addEventListener("visibilitychange", cancel);
  function rendered() {
    if (done || frame) return;
    frame = requestAnimationFrame(() => {
      if (done) return;
      frame = requestAnimationFrame(() => {
        if (done) return;
        cancel();
        if (!document.hidden) onVisible(performance.now() - start);
      });
    });
  }
  return { rendered, cancel };
}
