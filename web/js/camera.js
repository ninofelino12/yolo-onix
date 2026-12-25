const STORAGE_KEY = "yoloInventoryPhotos";
const MAX_STORED = 40;
const MAX_DIM = 1280;
const JPEG_QUALITY = 0.82;

const video = document.getElementById("video");
const overlay = document.getElementById("overlay");
const startBtn = document.getElementById("start-camera");
const captureBtn = document.getElementById("capture");
const fileInput = document.getElementById("file-input");
const tagRow = document.getElementById("tag-row");
const syncBtn = document.getElementById("sync-btn");
const localGrid = document.getElementById("local-grid");
const localEmpty = document.getElementById("local-empty");
const statusEl = document.getElementById("status");
const menuBtn = document.getElementById("menu-btn");
const drawer = document.getElementById("drawer");
const backdrop = document.getElementById("backdrop");
const modal = document.getElementById("modal");
const modalTitle = document.getElementById("modal-title");
const modalImg = document.getElementById("modal-img");
const modalOverlay = document.getElementById("modal-overlay");
const modalMeta = document.getElementById("modal-meta");
const modalObjects = document.getElementById("modal-objects");
const modalSync = document.getElementById("modal-sync");
const modalDelete = document.getElementById("modal-delete");
const modalClose = document.getElementById("modal-close");
const netStatus = document.getElementById("net-status");

let stream = null;
let photos = [];
let syncing = false;
let modalPhotoId = null;
let selectedTag = "photo";

function getUserId() {
  let id = null;
  try { id = localStorage.getItem("yoloUserId"); } catch (e) {}
  if (!id) {
    id = window.prompt("Masukkan ID pengguna (pertama kali):", "");
    if (!id || !id.trim()) id = "anonymous";
    else id = id.trim();
    try { localStorage.setItem("yoloUserId", id); } catch (e) {}
  }
  return id;
}

function getGps() {
  return new Promise((resolve, reject) => {
    if (!navigator.geolocation) { reject(new Error("no geo")); return; }
    navigator.geolocation.getCurrentPosition(
      (pos) => resolve(pos.coords.latitude + "," + pos.coords.longitude),
      (err) => reject(err),
      { enableHighAccuracy: true, timeout: 5000, maximumAge: 60000 }
    );
  });
}

/* ---------- live YOLO overlay ---------- */

const DETECT_WIDTH = 640;
const DETECT_INTERVAL = 700;
const detectCanvas = document.createElement("canvas");
let detectTimer = null;
let detecting = false;
let lastDetections = [];
let lastFrame = { w: 0, h: 0 };

function sizeOverlay() {
  const wrap = video.parentElement;
  const rect = wrap.getBoundingClientRect();
  const dpr = window.devicePixelRatio || 1;
  overlay.width = Math.max(1, Math.round(rect.width * dpr));
  overlay.height = Math.max(1, Math.round(rect.height * dpr));
  overlay.style.width = rect.width + "px";
  overlay.style.height = rect.height + "px";
  overlay.style.left = "0px";
  overlay.style.top = "0px";
  return { rect, dpr };
}

// drawLiveBoxes menggambar kotak YOLO di atas video. Video memakai
// object-fit: cover, jadi posisi kotak disesuaikan dengan skala itu.
function drawLiveBoxes() {
  const { rect, dpr } = sizeOverlay();
  const ctx = overlay.getContext("2d");
  ctx.clearRect(0, 0, overlay.width, overlay.height);
  if (!lastDetections.length || !lastFrame.w || !lastFrame.h) return;

  const scale = Math.max(rect.width / lastFrame.w, rect.height / lastFrame.h);
  const offX = ((rect.width - lastFrame.w * scale) / 2) * dpr;
  const offY = ((rect.height - lastFrame.h * scale) / 2) * dpr;
  const s = scale * dpr;

  lastDetections.forEach((d) => {
    const x = offX + d.x_min * s;
    const y = offY + d.y_min * s;
    const w = (d.x_max - d.x_min) * s;
    const h = (d.y_max - d.y_min) * s;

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

function stopDetectLoop() {
  if (detectTimer) {
    clearInterval(detectTimer);
    detectTimer = null;
  }
  lastDetections = [];
  lastFrame = { w: 0, h: 0 };
  const ctx = overlay.getContext("2d");
  ctx.clearRect(0, 0, overlay.width, overlay.height);
}

function startDetectLoop() {
  stopDetectLoop();
  sizeOverlay();
  detectTimer = setInterval(detectFrame, DETECT_INTERVAL);
  detectFrame();
}

async function detectFrame() {
  if (detecting || !stream || !video.videoWidth) return;
  detecting = true;
  try {
    const scale = Math.min(1, DETECT_WIDTH / video.videoWidth);
    const w = Math.max(1, Math.round(video.videoWidth * scale));
    const h = Math.max(1, Math.round(video.videoHeight * scale));
    detectCanvas.width = w;
    detectCanvas.height = h;
    detectCanvas.getContext("2d").drawImage(video, 0, 0, w, h);
    const blob = await new Promise((res) => detectCanvas.toBlob(res, "image/jpeg", 0.7));
    if (!blob || !stream) return;
    const form = new FormData();
    form.append("image", blob, "frame.jpg");
    const res = await fetch("/api/detect", { method: "POST", body: form });
    if (!res.ok) return;
    const data = await res.json();
    lastDetections = data.detections || [];
    lastFrame = { w: data.width || w, h: data.height || h };
    drawLiveBoxes();
  } catch (e) {
    // Abaikan frame yang gagal; coba lagi di interval berikutnya.
  } finally {
    detecting = false;
  }
}

/* ---------- localStorage ---------- */

function loadPhotos() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    photos = raw ? JSON.parse(raw) : [];
    if (!Array.isArray(photos)) photos = [];
    photos.forEach((p) => { if (!p.tag) p.tag = "photo"; });
  } catch (e) {
    photos = [];
  }
}

function savePhotos() {
  for (let attempt = 0; attempt < 5; attempt++) {
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(photos));
      return true;
    } catch (e) {
      // Quota penuh: buang foto tersinkron paling lama, lalu coba lagi.
      const idx = photos.map((p) => p.status).lastIndexOf("synced");
      if (idx === -1) break;
      photos.splice(idx, 1);
    }
  }
  setStatus(statusEl, "Penyimpanan lokal penuh. Hapus beberapa foto.");
  return false;
}

function addPhoto(dataUrl, width, height) {
  const photo = {
    localId: Date.now().toString(36) + Math.random().toString(36).slice(2, 6),
    dataUrl,
    width,
    height,
    tag: "photo",
    createdAt: new Date().toISOString(),
    status: "pending",
    serverId: null,
    objectCount: null,
  };
  photos.unshift(photo);
  // Batasi jumlah foto lokal: buang yang sudah tersinkron dari yang paling lama.
  while (photos.length > MAX_STORED) {
    const idx = photos.map((p) => p.status).lastIndexOf("synced");
    if (idx === -1) {
      photos.pop();
    } else {
      photos.splice(idx, 1);
    }
  }
  savePhotos();
  renderGrid();
  return photo;
}

/* ---------- camera ---------- */

function stopStream() {
  if (stream) {
    stream.getTracks().forEach((t) => t.stop());
    stream = null;
  }
  video.srcObject = null;
  captureBtn.disabled = true;
  startBtn.hidden = false;
  stopDetectLoop();
}

async function startCamera() {
  if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
    setStatus(statusEl, "Kamera tidak tersedia. Pakai tombol galeri.");
    return;
  }
  try {
    stream = await navigator.mediaDevices.getUserMedia({
      video: { facingMode: { ideal: "environment" } },
      audio: false,
    });
    video.srcObject = stream;
    await video.play();
    captureBtn.disabled = false;
    startBtn.hidden = true;
    setStatus(statusEl, "");
    if (navigator.onLine) startDetectLoop();
  } catch (err) {
    setStatus(statusEl, "Tidak dapat mengakses kamera: " + err.message);
  }
}

startBtn.addEventListener("click", startCamera);

captureBtn.addEventListener("click", () => {
  const w = video.videoWidth;
  const h = video.videoHeight;
  if (!w || !h) return;
  const canvas = document.createElement("canvas");
  canvas.width = w;
  canvas.height = h;
  canvas.getContext("2d").drawImage(video, 0, 0, w, h);
  canvas.toBlob((blob) => {
    if (blob) handlePickedImage(blob, "camera");
  }, "image/jpeg", 0.92);
});

fileInput.addEventListener("change", () => {
  const file = fileInput.files && fileInput.files[0];
  if (file) handlePickedImage(file, "gallery");
  fileInput.value = "";
});

if (tagRow) {
  tagRow.querySelectorAll(".tag-chip").forEach((btn) => {
    btn.addEventListener("click", () => {
      selectedTag = btn.dataset.tag || "photo";
      tagRow.querySelectorAll(".tag-chip").forEach((b) => b.classList.toggle("active", b === btn));
    });
  });
}

async function handlePickedImage(blob, mode) {
  mode = mode || "gallery";
  try {
    const gps = await getGps().catch(() => null);
    const compressed = await compressImage(blob);
    const photo = addPhoto(compressed.dataUrl, compressed.width, compressed.height);
    photo.mode = mode;
    photo.tag = selectedTag || "photo";
    photo.gps = gps;
    photo.userId = getUserId();
    savePhotos();
    renderGrid();
    setStatus(statusEl, "Foto disimpan di penyimpanan lokal. Tekan Sync untuk kirim ke database.");
  } catch (err) {
    setStatus(statusEl, "Gagal menyimpan foto: " + err.message);
  }
}

// compressImage mengecilkan foto agar muat di localStorage.
function compressImage(blob) {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(blob);
    const img = new Image();
    img.onload = () => {
      URL.revokeObjectURL(url);
      const scale = Math.min(1, MAX_DIM / Math.max(img.naturalWidth, img.naturalHeight));
      const w = Math.max(1, Math.round(img.naturalWidth * scale));
      const h = Math.max(1, Math.round(img.naturalHeight * scale));
      const canvas = document.createElement("canvas");
      canvas.width = w;
      canvas.height = h;
      canvas.getContext("2d").drawImage(img, 0, 0, w, h);
      resolve({ dataUrl: canvas.toDataURL("image/jpeg", JPEG_QUALITY), width: w, height: h });
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error("gambar tidak dapat dibaca"));
    };
    img.src = url;
  });
}

/* ---------- grid ---------- */

function renderGrid() {
  localEmpty.hidden = photos.length > 0;
  localGrid.innerHTML = photos.map((p) => {
    const synced = p.status === "synced";
    const badge = synced
      ? '<span class="badge badge-ok">' + (p.objectCount ?? 0) + " objek</span>"
      : '<span class="badge badge-wait">Belum sync</span>';
    return (
      '<button type="button" class="thumb" data-id="' + p.localId + '">' +
        '<img src="' + p.dataUrl + '" alt="Foto lokal" loading="lazy">' +
        badge +
      "</button>"
    );
  }).join("");

  localGrid.querySelectorAll(".thumb").forEach((btn) => {
    btn.addEventListener("click", () => openModal(btn.dataset.id));
  });
}

/* ---------- sync ---------- */

function dataUrlToBlob(dataUrl) {
  const [head, body] = dataUrl.split(",");
  const mime = head.match(/data:([^;]+)/)[1];
  const bin = atob(body);
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return new Blob([bytes], { type: mime });
}

async function uploadPhoto(photo) {
  const blob = dataUrlToBlob(photo.dataUrl);
  const form = new FormData();
  form.append("image", blob, "photo.jpg");
  form.append("user_id", photo.userId || getUserId());
  if (photo.gps) form.append("gps", photo.gps);
  form.append("mode", photo.mode || "gallery");
  form.append("tag", photo.tag || "photo");
  form.append("taken_at", photo.createdAt);
  const res = await fetch("/api/images", { method: "POST", body: form });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
  return data;
}

async function syncAll() {
  if (syncing) return;
  if (!navigator.onLine) {
    setStatus(statusEl, "Offline: tidak dapat sync ke database. Coba lagi saat online.");
    return;
  }
  const pending = photos.filter((p) => p.status === "pending");
  if (pending.length === 0) {
    setStatus(statusEl, "Semua foto sudah tersinkron.");
    return;
  }
  syncing = true;
  syncBtn.disabled = true;
  let done = 0;
  let objects = 0;
  try {
    for (const photo of photos.filter((p) => p.status === "pending")) {
      setStatus(statusEl, "Sync " + (done + 1) + "/" + pending.length + "...");
      const data = await uploadPhoto(photo);
      photo.status = "synced";
      photo.serverId = data.image.id;
      photo.objectCount = (data.detections || []).length;
      photo.detections = data.detections || [];
      objects += photo.objectCount;
      done++;
      savePhotos();
      renderGrid();
    }
    setStatus(statusEl, done + " foto tersinkron ke database. " + objects + " objek terdeteksi.");
  } catch (err) {
    setStatus(statusEl, "Sync gagal (" + done + "/" + pending.length + "): " + err.message);
  } finally {
    syncing = false;
    syncBtn.disabled = false;
  }
}

syncBtn.addEventListener("click", syncAll);
function updateNetStatus() {
  if (!netStatus) return;
  const online = navigator.onLine;
  netStatus.textContent = online ? "Online" : "Offline";
  netStatus.classList.toggle("online", online);
  netStatus.classList.toggle("offline", !online);
}

window.addEventListener("online", () => {
  updateNetStatus();
  if (stream && video.videoWidth) startDetectLoop();
  if (photos.some((p) => p.status === "pending")) syncAll();
});
window.addEventListener("offline", () => {
  updateNetStatus();
  stopDetectLoop();
  setStatus(statusEl, "Offline: foto tetap disimpan di penyimpanan lokal.");
});

/* ---------- modal ---------- */

async function openModal(localId) {
  const photo = photos.find((p) => p.localId === localId);
  if (!photo) return;
  modalPhotoId = localId;
  modal.hidden = false;
  modalTitle.textContent = photo.status === "synced" ? "Foto Tersinkron" : "Foto Lokal";
  modalOverlay.width = 1;
  modalOverlay.height = 1;
  modalImg.src = photo.dataUrl;
  modalObjects.innerHTML = "";
  modalSync.hidden = photo.status !== "pending";
  modalMeta.textContent =
    photo.width + "x" + photo.height + " - tag: " + (photo.tag || "photo") + " - " + new Date(photo.createdAt).toLocaleString() +
    (photo.status === "synced" ? " - tersimpan di database #" + photo.serverId : " - belum tersinkron");

  if (photo.status === "synced") {
    let dets = photo.detections;
    if (!dets) {
      try {
        const res = await fetch("/api/images/" + photo.serverId);
        const data = await res.json();
        if (res.ok) {
          dets = data.detections || [];
          photo.detections = dets;
          savePhotos();
        }
      } catch (e) {
        // Abaikan: tampilkan foto tanpa kotak.
      }
    }
    dets = dets || [];
    modalImg.onload = () => drawBoxes(modalOverlay, modalImg, dets);
    if (modalImg.complete) drawBoxes(modalOverlay, modalImg, dets);
    modalObjects.innerHTML = dets.map((d) =>
      '<figure class="object-card">' +
        '<img src="' + escapeHtml(d.crop_url || ("/api/objects/" + d.id + "/image")) + '" alt="' + escapeHtml(d.label) + '">' +
        "<figcaption>" + escapeHtml(d.label) + " &middot; " + Math.round(d.confidence * 100) + "%</figcaption>" +
      "</figure>"
    ).join("");
  } else {
    modalImg.onload = null;
  }
}

function closeModal() {
  modal.hidden = true;
  modalPhotoId = null;
}

modalClose.addEventListener("click", closeModal);
modal.addEventListener("click", (e) => {
  if (e.target === modal) closeModal();
});

modalSync.addEventListener("click", async () => {
  const photo = photos.find((p) => p.localId === modalPhotoId);
  if (!photo || photo.status !== "pending") return;
  modalSync.disabled = true;
  setStatus(statusEl, "Sync foto...");
  try {
    const data = await uploadPhoto(photo);
    photo.status = "synced";
    photo.serverId = data.image.id;
    photo.objectCount = (data.detections || []).length;
    photo.detections = data.detections || [];
    savePhotos();
    renderGrid();
    setStatus(statusEl, "Foto tersinkron ke database. " + photo.objectCount + " objek terdeteksi.");
    await openModal(photo.localId);
  } catch (err) {
    setStatus(statusEl, "Sync gagal: " + err.message);
  } finally {
    modalSync.disabled = false;
  }
});

modalDelete.addEventListener("click", () => {
  const idx = photos.findIndex((p) => p.localId === modalPhotoId);
  if (idx === -1) return;
  photos.splice(idx, 1);
  savePhotos();
  renderGrid();
  closeModal();
  setStatus(statusEl, "Foto dihapus dari penyimpanan lokal.");
});

/* ---------- hamburger menu ---------- */

function setDrawer(open) {
  drawer.classList.toggle("open", open);
  drawer.setAttribute("aria-hidden", String(!open));
  menuBtn.setAttribute("aria-expanded", String(open));
  backdrop.hidden = !open;
}

menuBtn.addEventListener("click", () => setDrawer(!drawer.classList.contains("open")));
backdrop.addEventListener("click", () => setDrawer(false));
drawer.querySelectorAll("a").forEach((a) => a.addEventListener("click", () => setDrawer(false)));

window.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    setDrawer(false);
    closeModal();
  }
});

window.addEventListener("pagehide", stopStream);
window.addEventListener("resize", () => {
  if (stream && video.videoWidth) drawLiveBoxes();
});

/* ---------- init ---------- */

loadPhotos();
renderGrid();
updateNetStatus();
getUserId();
if (photos.some((p) => p.status === "pending")) {
  setStatus(statusEl, "Ada foto lokal yang belum tersinkron. Tekan Sync ke Database.");
}
startCamera();
