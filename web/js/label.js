const statusEl = document.getElementById("status");
const imageSelect = document.getElementById("image-select");
const canvas = document.getElementById("label-canvas");
const ctx = canvas.getContext("2d");
const boxList = document.getElementById("box-list");
const boxCount = document.getElementById("box-count");
const autoBtn = document.getElementById("auto-detect");
const clearBtn = document.getElementById("clear-boxes");
const saveBtn = document.getElementById("save-labels");

const classes = [];
let images = [];
let currentImage = null;
let imgEl = new Image();
let boxes = []; // {class_id,x_min,y_min,x_max,y_max}
let selected = -1;
let interaction = null; // {type, start:{x,y}, index, orig}
let preview = null;

async function loadClasses() {
  try {
    const res = await fetch("/api/classes");
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
    (data.classes || []).forEach((c) => classes.push(c));
  } catch (err) {
    setStatus(statusEl, "Gagal memuat kelas: " + err.message);
  }
}

async function loadImages() {
  try {
    const res = await fetch("/api/images");
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
    images = data.images || [];
    imageSelect.innerHTML = images.map((img) =>
      '<option value="' + img.id + '">#' + img.id + ' ' + img.width + 'x' + img.height + '</option>'
    ).join("");
    if (images.length) {
      await selectImage(Number(images[0].id));
    } else {
      setStatus(statusEl, "Belum ada foto. Ambil foto di halaman Camera.");
    }
  } catch (err) {
    setStatus(statusEl, "Gagal memuat album: " + err.message);
  }
}

async function selectImage(id) {
  const imgData = images.find((i) => Number(i.id) === Number(id));
  if (!imgData) return;
  currentImage = imgData;
  imageSelect.value = String(id);
  boxes = [];
  selected = -1;
  try {
    const res = await fetch("/api/images/" + id);
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
    const dets = data.detections || [];
    boxes = dets.map((d) => ({
      class_id: d.class_id,
      x_min: d.x_min,
      y_min: d.y_min,
      x_max: d.x_max,
      y_max: d.y_max,
    }));
  } catch (err) {
    setStatus(statusEl, "Gagal memuat detail: " + err.message);
  }
  imgEl = new Image();
  imgEl.onload = () => {
    canvas.width = imgEl.naturalWidth || 1;
    canvas.height = imgEl.naturalHeight || 1;
    render();
  };
  imgEl.src = imgData.image_url;
  renderBoxList();
}

function render() {
  if (!canvas.width) return;
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  if (imgEl.naturalWidth) ctx.drawImage(imgEl, 0, 0);
  boxes.forEach((b, i) => {
    const sel = i === selected;
    ctx.strokeStyle = sel ? "#ef4444" : "#22c55e";
    ctx.lineWidth = sel ? 3 : 2;
    ctx.strokeRect(b.x_min, b.y_min, b.x_max - b.x_min, b.y_max - b.y_min);
    const name = (classes[b.class_id] && classes[b.class_id].name) || String(b.class_id);
    ctx.font = "14px sans-serif";
    const tw = ctx.measureText(name).width + 8;
    ctx.fillStyle = "rgba(0,0,0,0.75)";
    ctx.fillRect(b.x_min, Math.max(0, b.y_min - 16), tw, 16);
    ctx.fillStyle = "#fff";
    ctx.fillText(name, b.x_min + 4, Math.max(12, b.y_min - 4));
    if (sel) drawHandles(b);
  });
  if (preview) {
    ctx.strokeStyle = "#3b82f6";
    ctx.lineWidth = 2;
    ctx.setLineDash([6, 4]);
    ctx.strokeRect(preview.x_min, preview.y_min, preview.x_max - preview.x_min, preview.y_max - preview.y_min);
    ctx.setLineDash([]);
  }
  boxCount.textContent = String(boxes.length);
  renderBoxList();
}

function drawHandles(b) {
  const hs = 8;
  const pts = handlePoints(b);
  ctx.fillStyle = "#ef4444";
  pts.forEach((p) => ctx.fillRect(p.x - hs / 2, p.y - hs / 2, hs, hs));
}

function handlePoints(b) {
  const cx = (b.x_min + b.x_max) / 2;
  const cy = (b.y_min + b.y_max) / 2;
  return [
    { name: "nw", x: b.x_min, y: b.y_min },
    { name: "n", x: cx, y: b.y_min },
    { name: "ne", x: b.x_max, y: b.y_min },
    { name: "e", x: b.x_max, y: cy },
    { name: "se", x: b.x_max, y: b.y_max },
    { name: "s", x: cx, y: b.y_max },
    { name: "sw", x: b.x_min, y: b.y_max },
    { name: "w", x: b.x_min, y: cy },
  ];
}

function toImgCoords(e) {
  const rect = canvas.getBoundingClientRect();
  const x = (e.clientX - rect.left) * (canvas.width / rect.width);
  const y = (e.clientY - rect.top) * (canvas.height / rect.height);
  return { x: Math.round(x), y: Math.round(y) };
}

function hitHandle(b, x, y) {
  const hs = 10;
  const pts = handlePoints(b);
  for (const p of pts) {
    if (Math.abs(p.x - x) <= hs && Math.abs(p.y - y) <= hs) return p.name;
  }
  return null;
}

function findBox(x, y) {
  for (let i = boxes.length - 1; i >= 0; i--) {
    const b = boxes[i];
    if (x >= b.x_min && x <= b.x_max && y >= b.y_min && y <= b.y_max) return i;
  }
  return -1;
}

function clamp(v, lo, hi) {
  return Math.max(lo, Math.min(hi, v));
}

canvas.addEventListener("mousedown", (e) => {
  if (!currentImage) return;
  const { x, y } = toImgCoords(e);
  if (selected >= 0) {
    const hname = hitHandle(boxes[selected], x, y);
    if (hname) {
      interaction = { type: "resize", index: selected, handle: hname, start: { x, y }, orig: { ...boxes[selected] } };
      return;
    }
  }
  const idx = findBox(x, y);
  if (idx >= 0) {
    selected = idx;
    interaction = { type: "move", index: idx, start: { x, y }, orig: { ...boxes[idx] } };
    render();
    return;
  }
  selected = -1;
  interaction = { type: "draw", start: { x, y } };
  preview = { x_min: x, y_min: y, x_max: x, y_max: y };
  render();
});

window.addEventListener("mousemove", (e) => {
  if (!interaction) return;
  const { x, y } = toImgCoords(e);
  const w = currentImage.width;
  const h = currentImage.height;
  if (interaction.type === "draw") {
    const x1 = Math.min(interaction.start.x, x);
    const y1 = Math.min(interaction.start.y, y);
    const x2 = Math.max(interaction.start.x, x);
    const y2 = Math.max(interaction.start.y, y);
    preview = { x_min: x1, y_min: y1, x_max: x2, y_max: y2 };
    render();
  } else if (interaction.type === "move") {
    const b = boxes[interaction.index];
    const dx = x - interaction.start.x;
    const dy = y - interaction.start.y;
    const bw = interaction.orig.x_max - interaction.orig.x_min;
    const bh = interaction.orig.y_max - interaction.orig.y_min;
    let nx1 = interaction.orig.x_min + dx;
    let ny1 = interaction.orig.y_min + dy;
    nx1 = clamp(nx1, 0, w - bw);
    ny1 = clamp(ny1, 0, h - bh);
    b.x_min = nx1;
    b.y_min = ny1;
    b.x_max = nx1 + bw;
    b.y_max = ny1 + bh;
    render();
  } else if (interaction.type === "resize") {
    const b = boxes[interaction.index];
    const orig = interaction.orig;
    let { x_min, y_min, x_max, y_max } = orig;
    const handle = interaction.handle;
    if (handle.includes("w")) x_min = clamp(x, 0, x_max - 5);
    if (handle.includes("e")) x_max = clamp(x, x_min + 5, w);
    if (handle.includes("n")) y_min = clamp(y, 0, y_max - 5);
    if (handle.includes("s")) y_max = clamp(y, y_min + 5, h);
    b.x_min = x_min; b.y_min = y_min; b.x_max = x_max; b.y_max = y_max;
    render();
  }
});

window.addEventListener("mouseup", () => {
  if (!interaction) return;
  if (interaction.type === "draw" && preview) {
    if (preview.x_max - preview.x_min > 5 && preview.y_max - preview.y_min > 5) {
      boxes.push({
        class_id: 0,
        x_min: preview.x_min,
        y_min: preview.y_min,
        x_max: preview.x_max,
        y_max: preview.y_max,
      });
      selected = boxes.length - 1;
    }
    preview = null;
  }
  interaction = null;
  render();
});

function renderBoxList() {
  boxList.innerHTML = boxes.map((b, i) => {
    const opts = classes.map((c) =>
      '<option value="' + c.id + '"' + (c.id === b.class_id ? ' selected' : '') + '>' + escapeHtml(c.name) + '</option>'
    ).join("");
    return '<div class="box-item' + (i === selected ? ' selected' : '') + '" data-i="' + i + '">' +
      '<div class="box-row">' +
        '<select data-cls="' + i + '">' + opts + '</select>' +
        '<button type="button" data-del="' + i + '" class="secondary danger small-del">x</button>' +
      '</div>' +
      '<small>[' + b.x_min + ',' + b.y_min + ' - ' + b.x_max + ',' + b.y_max + ']</small>' +
    '</div>';
  }).join("");

  boxList.querySelectorAll("select[data-cls]").forEach((sel) => {
    sel.addEventListener("change", (e) => {
      const i = Number(sel.dataset.cls);
      boxes[i].class_id = Number(e.target.value);
      render();
    });
  });
  boxList.querySelectorAll("button[data-del]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const i = Number(btn.dataset.del);
      boxes.splice(i, 1);
      if (selected === i) selected = -1;
      else if (selected > i) selected--;
      render();
    });
  });
  boxList.querySelectorAll(".box-item").forEach((el) => {
    el.addEventListener("click", (e) => {
      if (e.target.tagName === "SELECT" || e.target.tagName === "BUTTON") return;
      selected = Number(el.dataset.i);
      render();
    });
  });
}

imageSelect.addEventListener("change", () => selectImage(Number(imageSelect.value)));

autoBtn.addEventListener("click", async () => {
  if (!currentImage) return;
  autoBtn.disabled = true;
  setStatus(statusEl, "Menjalankan deteksi...");
  try {
    const res = await fetch(currentImage.image_url);
    const blob = await res.blob();
    const fd = new FormData();
    fd.append("image", blob, "image.jpg");
    const r = await fetch("/api/detect", { method: "POST", body: fd });
    const data = await r.json();
    if (!r.ok) throw new Error(data.error || ("HTTP " + r.status));
    boxes = (data.detections || []).map((d) => {
      let cid = 0;
      const idx = classes.findIndex((c) => c.name === d.label);
      if (idx >= 0) cid = idx;
      return {
        class_id: cid,
        x_min: d.x_min,
        y_min: d.y_min,
        x_max: d.x_max,
        y_max: d.y_max,
      };
    });
    selected = boxes.length ? boxes.length - 1 : -1;
    setStatus(statusEl, "Deteksi selesai: " + boxes.length + " box.");
    render();
  } catch (err) {
    setStatus(statusEl, "Gagal deteksi: " + err.message);
  } finally {
    autoBtn.disabled = false;
  }
});

clearBtn.addEventListener("click", () => {
  if (!confirm("Hapus semua box?")) return;
  boxes = [];
  selected = -1;
  render();
});

saveBtn.addEventListener("click", async () => {
  if (!currentImage) return;
  saveBtn.disabled = true;
  setStatus(statusEl, "Menyimpan label...");
  try {
    const payload = {
      labels: boxes.map((b) => ({
        class_id: b.class_id,
        label: (classes[b.class_id] && classes[b.class_id].name) || "",
        x_min: b.x_min,
        y_min: b.y_min,
        x_max: b.x_max,
        y_max: b.y_max,
      })),
    };
    const r = await fetch("/api/images/" + currentImage.id + "/labels", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    const data = await r.json();
    if (!r.ok) throw new Error(data.error || ("HTTP " + r.status));
    setStatus(statusEl, "Label tersimpan: " + (data.detections || []).length + " box.");
    // refresh image list counts
    await loadImages();
  } catch (err) {
    setStatus(statusEl, "Gagal menyimpan: " + err.message);
  } finally {
    saveBtn.disabled = false;
  }
});

(async function init() {
  await loadClasses();
  await loadImages();
})();
