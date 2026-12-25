const grid = document.getElementById("grid");
const statusEl = document.getElementById("status");
const detail = document.getElementById("detail");
const detailTitle = document.getElementById("detail-title");
const detailMeta = document.getElementById("detail-meta");
const detailImg = document.getElementById("detail-img");
const detailOverlay = document.getElementById("detail-overlay");
const detailObjects = document.getElementById("detail-objects");
const closeDetailBtn = document.getElementById("close-detail");
const deleteBtn = document.getElementById("delete-image");

let currentId = null;
let currentDetections = [];

async function loadAlbum() {
  setStatus(statusEl, "Memuat album...");
  try {
    const res = await fetch("/api/images");
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
    renderGrid(data.images || []);
    setStatus(statusEl, (data.images || []).length === 0 ? "Belum ada foto. Ambil foto di halaman Camera." : "");
  } catch (err) {
    setStatus(statusEl, "Gagal memuat album: " + err.message);
  }
}

function renderGrid(images) {
  grid.innerHTML = images.map((img) =>
    '<div class="thumb" data-id="' + img.id + '">' +
      '<img src="' + escapeHtml(img.image_url) + '" alt="Foto ' + img.id + '" loading="lazy">' +
      '<span class="badge">' + img.object_count + " objek</span>" +
      '<button type="button" class="thumb-del" data-del="' + img.id + '" aria-label="Hapus foto" title="Hapus">x</button>' +
    "</div>"
  ).join("");

  grid.querySelectorAll(".thumb").forEach((card) => {
    card.addEventListener("click", (e) => {
      if (e.target && e.target.classList && e.target.classList.contains("thumb-del")) return;
      openDetail(Number(card.dataset.id));
    });
  });

  grid.querySelectorAll(".thumb-del").forEach((btn) => {
    btn.addEventListener("click", async (e) => {
      e.stopPropagation();
      const id = Number(btn.dataset.del);
      if (!confirm("Hapus foto #" + id + " beserta hasil deteksinya?")) return;
      btn.disabled = true;
      try {
        const res = await fetch("/api/images/" + id, { method: "DELETE" });
        const data = await res.json();
        if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
        if (currentId === id) {
          detail.hidden = true;
          currentId = null;
          currentDetections = [];
        }
        await loadAlbum();
      } catch (err) {
        setStatus(statusEl, "Gagal menghapus foto: " + err.message);
      } finally {
        btn.disabled = false;
      }
    });
  });
}

async function openDetail(id) {
  setStatus(statusEl, "Memuat detail...");
  try {
    const res = await fetch("/api/images/" + id);
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));

    currentId = id;
    const img = data.image;
    const dets = data.detections || [];

    detailTitle.textContent = "Foto #" + img.id;
    detailMeta.textContent =
      img.width + "x" + img.height + " - tag: " + (img.tag || "photo") + " - " + dets.length + " objek - " +
      new Date(img.created_at).toLocaleString();
    currentDetections = dets;
    detailImg.src = img.image_url;
    detailImg.onload = () => drawBoxes(detailOverlay, detailImg, dets);

    if (dets.length === 0) {
      detailObjects.innerHTML = "<p>Tidak ada objek terdeteksi.</p>";
    } else {
      detailObjects.innerHTML = dets.map((d) =>
        '<figure class="object-card">' +
          '<img src="' + escapeHtml(d.crop_url) + '" alt="' + escapeHtml(d.label) + '">' +
          "<figcaption>" + escapeHtml(d.label) + " &middot; " +
            Math.round(d.confidence * 100) + "%<br>" +
            "<small>[" + d.x_min + "," + d.y_min + " - " + d.x_max + "," + d.y_max + "]</small>" +
          "</figcaption>" +
        "</figure>"
      ).join("");
    }

    detail.hidden = false;
    detail.scrollIntoView({ behavior: "smooth" });
    setStatus(statusEl, "");
  } catch (err) {
    setStatus(statusEl, "Gagal memuat detail: " + err.message);
  }
}

closeDetailBtn.addEventListener("click", () => {
  detail.hidden = true;
  currentId = null;
});

deleteBtn.addEventListener("click", async () => {
  if (!currentId) return;
  if (!confirm("Hapus foto #" + currentId + " beserta hasil deteksinya?")) return;
  deleteBtn.disabled = true;
  try {
    const res = await fetch("/api/images/" + currentId, { method: "DELETE" });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
    detail.hidden = true;
    currentId = null;
    currentDetections = [];
    await loadAlbum();
  } catch (err) {
    setStatus(statusEl, "Gagal menghapus foto: " + err.message);
  } finally {
    deleteBtn.disabled = false;
  }
});

window.addEventListener("resize", () => {
  if (!detail.hidden && detailImg.naturalWidth) {
    drawBoxes(detailOverlay, detailImg, currentDetections);
  }
});

loadAlbum();
