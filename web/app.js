const form = document.querySelector("#routeForm");
const mapInput = document.querySelector("#mapFile");
const fileName = document.querySelector("#fileName");
const fileDrop = document.querySelector("#fileDrop");
const stopIdsInput = document.querySelector("#stopIds");
const stopCount = document.querySelector("#stopCount");
const formError = document.querySelector("#formError");
const runButton = document.querySelector("#runButton");
const toast = document.querySelector("#toast");
const connectionStatus = document.querySelector("#connectionStatus");
const canvas = document.querySelector("#routeCanvas");
const canvasContext = canvas.getContext("2d");
let toastTimer;
let activeResult;

const demoData = {
  depot: "101",
  stops: "104, 102, 103, 105",
  result: {
    order: [101, 102, 103, 104, 105, 101],
    distanceMeters: 1624,
    algorithm: "Démo · 2-opt",
    points: [
      { id: 101, latitude: 48.8865, longitude: 2.3431 },
      { id: 102, latitude: 48.8872, longitude: 2.3460 },
      { id: 103, latitude: 48.8857, longitude: 2.3484 },
      { id: 104, latitude: 48.8838, longitude: 2.3468 },
      { id: 105, latitude: 48.8845, longitude: 2.3428 },
      { id: 101, latitude: 48.8865, longitude: 2.3431 },
    ],
  },
};

function parseIDs(value) {
  return value.split(/[\s,;]+/).map((part) => part.trim()).filter(Boolean);
}

function updateStopCount() {
  stopCount.textContent = String(parseIDs(stopIdsInput.value).length);
}

function setError(message) {
  formError.textContent = message;
  formError.hidden = !message;
}

function showToast(message) {
  toast.textContent = message;
  toast.classList.add("is-visible");
  window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => toast.classList.remove("is-visible"), 2800);
}

function formatDistance(meters) {
  return (meters / 1000).toLocaleString("fr-FR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

function drawRoute(points) {
  const width = canvas.clientWidth || 900;
  const height = 154;
  const ratio = window.devicePixelRatio || 1;
  canvas.width = width * ratio;
  canvas.height = height * ratio;
  canvasContext.setTransform(ratio, 0, 0, ratio, 0, 0);
  canvasContext.clearRect(0, 0, width, height);
  if (!points?.length) return;

  const usableWidth = Math.max(width - 76, 80);
  const usableHeight = 94;
  const positions = points.map((point, index) => {
    const spread = points.length < 3 ? 0 : Math.sin(index * 1.72) * usableHeight * 0.28;
    return {
      x: 38 + (points.length === 1 ? usableWidth / 2 : (index / (points.length - 1)) * usableWidth),
      y: height / 2 + spread,
    };
  });

  canvasContext.save();
  canvasContext.strokeStyle = "#d8cbb8";
  canvasContext.lineWidth = 1;
  canvasContext.setLineDash([2, 5]);
  for (let lane = 0; lane < 4; lane += 1) {
    canvasContext.beginPath();
    canvasContext.moveTo(0, 22 + lane * 34);
    canvasContext.lineTo(width, 22 + lane * 34);
    canvasContext.stroke();
  }
  canvasContext.restore();

  canvasContext.beginPath();
  positions.forEach((point, index) => {
    if (index === 0) canvasContext.moveTo(point.x, point.y);
    else {
      const previous = positions[index - 1];
      const middleX = (previous.x + point.x) / 2;
      canvasContext.quadraticCurveTo(middleX, previous.y, point.x, point.y);
    }
  });
  canvasContext.strokeStyle = "#d63854";
  canvasContext.lineWidth = 3;
  canvasContext.lineCap = "round";
  canvasContext.stroke();

  positions.forEach((point, index) => {
    const isDepot = index === 0 || index === positions.length - 1;
    canvasContext.beginPath();
    canvasContext.arc(point.x, point.y, isDepot ? 11 : 9, 0, Math.PI * 2);
    canvasContext.fillStyle = isDepot ? "#d63854" : "#fffaf1";
    canvasContext.fill();
    canvasContext.lineWidth = 2;
    canvasContext.strokeStyle = isDepot ? "#ad233d" : "#292521";
    canvasContext.stroke();
    canvasContext.fillStyle = isDepot ? "#fffaf1" : "#292521";
    canvasContext.font = "700 9px DM Sans, sans-serif";
    canvasContext.textAlign = "center";
    canvasContext.textBaseline = "middle";
    canvasContext.fillText(isDepot ? "D" : String(index), point.x, point.y + 0.5);
  });
}

function renderResult(result) {
  activeResult = result;
  const order = result.order || [];
  const uniqueStops = order.slice(1, -1);
  const pointsById = new Map((result.points || []).map((point) => [String(point.id), point]));
  const list = document.querySelector("#stopList");
  list.replaceChildren();
  order.forEach((id, index) => {
    const isDepot = index === 0 || index === order.length - 1;
    if (isDepot && index === order.length - 1) return;
    const point = pointsById.get(String(id));
    const item = document.createElement("li");
    item.className = `stop-item${isDepot ? " is-depot" : ""}`;
    const marker = document.createElement("span");
    marker.className = "stop-marker";
    marker.textContent = isDepot ? "D" : String(index);
    const name = document.createElement("span");
    name.className = "stop-name";
    const strong = document.createElement("strong");
    strong.textContent = isDepot ? `Dépôt · ${id}` : `Livraison ${index} · ${id}`;
    const kind = document.createElement("span");
    kind.textContent = isDepot ? "DÉPART / RETOUR" : "ARRÊT";
    name.append(strong, kind);
    const meta = document.createElement("span");
    meta.className = "stop-meta";
    meta.textContent = point ? `${point.latitude.toFixed(4)}° · ${point.longitude.toFixed(4)}°` : "—";
    item.append(marker, name, meta);
    list.append(item);
  });

  const distance = formatDistance(result.distanceMeters || 0);
  document.querySelector("#distanceValue").textContent = distance;
  document.querySelector("#deliveryValue").textContent = String(uniqueStops.length);
  document.querySelector("#depotValue").textContent = String(order[0] ?? "—");
  document.querySelector("#algorithmTag").innerHTML = `<span class="tag-star">✳</span> ${escapeHTML(result.algorithm || "TOURNÉE")}`;
  document.querySelector("#routeCount").textContent = `${Math.max(order.length - 1, 0)} ÉTAPES`;
  document.querySelector("#routeValidity").textContent = "Circuit fermé · chaque point visité une fois";
  document.querySelector("#routeFootDistance").textContent = `${distance} km`;
  document.querySelector("#resultsTitle").textContent = "Votre tournée";
  drawRoute(order.map((id) => pointsById.get(String(id))).filter(Boolean));
}

function escapeHTML(value) {
  return String(value).replace(/[&<>"']/g, (character) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  })[character]);
}

async function loadDemo() {
  document.querySelector("#depotId").value = demoData.depot;
  stopIdsInput.value = demoData.stops;
  updateStopCount();
  try {
    const response = await fetch("/demo.osm");
    if (!response.ok) throw new Error("démo locale indisponible");
    const blob = await response.blob();
    const demoFile = new File([blob], "montmartre-demo.osm", { type: "application/xml" });
    const transfer = new DataTransfer();
    transfer.items.add(demoFile);
    mapInput.files = transfer.files;
    fileName.textContent = demoFile.name;
    showToast("Réseau démo chargé. Calcule la tournée pour lancer Go.");
  } catch {
    mapInput.value = "";
    fileName.textContent = "Déposer un fichier .osm";
    showToast("Mode aperçu : le réseau démo n’a pas été trouvé.");
  }
  renderResult(demoData.result);
  document.querySelector("#algorithmTag").innerHTML = '<span class="tag-star">✳</span> APERÇU';
  document.querySelector("#resultsTitle").textContent = "Exemple de tournée";
}

async function checkConnection() {
  try {
    const response = await fetch("/api/status");
    if (!response.ok) throw new Error("API indisponible");
    connectionStatus.classList.add("is-online");
    connectionStatus.lastElementChild.textContent = "Go connecté";
  } catch {
    connectionStatus.classList.remove("is-online");
    connectionStatus.lastElementChild.textContent = "Aperçu interface";
  }
}

mapInput.addEventListener("change", () => {
  fileName.textContent = mapInput.files[0]?.name || "Déposer un fichier .osm";
  setError("");
});
stopIdsInput.addEventListener("input", updateStopCount);

for (const eventName of ["dragenter", "dragover"]) {
  fileDrop.addEventListener(eventName, (event) => {
    event.preventDefault();
    fileDrop.classList.add("is-dragging");
  });
}
for (const eventName of ["dragleave", "drop"]) {
  fileDrop.addEventListener(eventName, (event) => {
    event.preventDefault();
    fileDrop.classList.remove("is-dragging");
    if (event.dataTransfer?.files.length) {
      mapInput.files = event.dataTransfer.files;
      fileName.textContent = mapInput.files[0].name;
    }
  });
}

document.querySelector("#loadDemoButton").addEventListener("click", loadDemo);
form.addEventListener("submit", async (event) => {
  event.preventDefault();
  setError("");
  const file = mapInput.files[0];
  const depot = document.querySelector("#depotId").value.trim();
  const stops = parseIDs(stopIdsInput.value);
  if (!file) return setError("Choisis un fichier .osm ou charge le réseau de démo.");
  if (!/^-?\d+$/.test(depot)) return setError("L’identifiant du dépôt doit être un entier OSM.");
  if (!stops.length) return setError("Ajoute au moins un point de livraison.");
  if (stops.some((stop) => !/^-?\d+$/.test(stop))) return setError("Chaque livraison doit être un identifiant OSM entier.");
  if (new Set([depot, ...stops]).size !== stops.length + 1) return setError("Le dépôt et les points de livraison doivent être uniques.");

  const body = new FormData(form);
  body.set("map", file);
  body.set("stops", stops.join(","));
  runButton.disabled = true;
  runButton.querySelector(".button-label").textContent = "CALCUL EN COURS…";
  try {
    const response = await fetch("/api/optimize", { method: "POST", body });
    let result;
    try {
      result = await response.json();
    } catch {
      throw new Error("API Go indisponible. Lance le serveur Go pour calculer la carte.");
    }
    if (!response.ok) throw new Error(result.error || "Le calcul a échoué.");
    renderResult(result);
    showToast("Tournée calculée à partir du réseau OSM.");
  } catch (error) {
    setError(error.message === "Failed to fetch" ? "API Go indisponible. Lance le serveur Go pour calculer la carte." : error.message);
  } finally {
    runButton.disabled = false;
    runButton.querySelector(".button-label").textContent = "CALCULER LA TOURNÉE";
  }
});

window.addEventListener("resize", () => {
  if (!activeResult) return;
  const pointsById = new Map((activeResult.points || []).map((point) => [String(point.id), point]));
  drawRoute((activeResult.order || []).map((id) => pointsById.get(String(id))).filter(Boolean));
});

document.querySelector("#todayStamp").textContent = new Intl.DateTimeFormat("fr-FR", { day: "2-digit", month: "short", year: "numeric" }).format(new Date()).replace(/\./g, "").toUpperCase();
checkConnection();
loadDemo();