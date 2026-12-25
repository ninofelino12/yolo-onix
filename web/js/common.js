// Shared helpers for the camera and album pages.

// Registrasi service worker (PWA).
if ("serviceWorker" in navigator) {
  window.addEventListener("load", () => {
    navigator.serviceWorker.register("/sw.js").catch(() => {});
  });
}

function drawBoxes(canvas, img, detections) {
  const rect = img.getBoundingClientRect();
  const dpr = window.devicePixelRatio || 1;
  canvas.width = Math.max(1, Math.round(rect.width * dpr));
  canvas.height = Math.max(1, Math.round(rect.height * dpr));
  canvas.style.width = rect.width + "px";
  canvas.style.height = rect.height + "px";
  canvas.style.left = img.offsetLeft + "px";
  canvas.style.top = img.offsetTop + "px";

  const ctx = canvas.getContext("2d");
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  if (!img.naturalWidth || !img.naturalHeight) return;

  const sx = canvas.width / img.naturalWidth;
  const sy = canvas.height / img.naturalHeight;

  detections.forEach((d) => {
    const x = d.x_min * sx;
    const y = d.y_min * sy;
    const w = (d.x_max - d.x_min) * sx;
    const h = (d.y_max - d.y_min) * sy;

    ctx.lineWidth = 2 * dpr;
    ctx.strokeStyle = "#22c55e";
    ctx.strokeRect(x, y, w, h);

    const label = d.label + " " + Math.round(d.confidence * 100) + "%";
    ctx.font = (12 * dpr) + "px sans-serif";
    const tw = ctx.measureText(label).width + 8 * dpr;
    const th = 16 * dpr;
    const ly = y - th < 0 ? y : y - th;
    ctx.fillStyle = "rgba(0,0,0,0.75)";
    ctx.fillRect(x, ly, tw, th);
    ctx.fillStyle = "#fff";
    ctx.fillText(label, x + 4 * dpr, ly + 12 * dpr);
  });
}

function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"
  }[ch]));
}

function setStatus(el, text) {
  if (el) el.textContent = text || "";
}
