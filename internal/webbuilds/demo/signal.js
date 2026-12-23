"use strict";
const el = (id) => document.getElementById(id);
const dialog = document.querySelector("dialog");
const board = document.querySelector("canvas"),
  ctx = board.getContext("2d");
const slot = "signal-catch-v1";
let x = 0,
  target = 280;
let state = { game: "signal-catch", version: 1, turns: 0, streak: 0, best: 0 };
let persistent = true;
function decode(text) {
  const v = JSON.parse(text);
  if (
    v?.game !== state.game ||
    v.version !== 1 ||
    ![v.turns, v.streak, v.best].every(
      (n) => Number.isSafeInteger(n) && n >= 0 && n < 1e12,
    ) ||
    v.streak > v.best ||
    v.best > v.turns
  )
    throw Error("Invalid save");
  return {
    game: v.game,
    version: v.version,
    turns: v.turns,
    streak: v.streak,
    best: v.best,
  };
}
function storageFailure() {
  persistent = false;
  el("storage").textContent =
    "Local save unavailable. Export your progress before leaving.";
}
try {
  const raw = localStorage.getItem(slot);
  if (raw !== null) state = decode(raw);
} catch {
  storageFailure();
}
function show() {
  document.querySelector("[role=status]").textContent =
    "Streak " +
    state.streak +
    " · Best " +
    state.best +
    " · Turns " +
    state.turns;
  el("summary").textContent =
    "Best streak " + state.best + " in " + state.turns + " turns";
  el("size").textContent =
    JSON.stringify(state).length +
    " bytes · " +
    (persistent ? "Browser storage" : "Memory only");
  try {
    const when = localStorage.getItem(slot + ".export");
    el("last").textContent = when
      ? "Last export requested " + new Date(when).toLocaleString()
      : "No export recorded";
    el("undo").hidden =
      !persistent || !localStorage.getItem(slot + ".previous");
  } catch {
    el("undo").hidden = true;
  }
}
function persist() {
  if (persistent) {
    try {
      localStorage.setItem(slot, JSON.stringify(state));
    } catch {
      storageFailure();
    }
  }
  show();
}
function draw(t) {
  x = 280 + 240 * Math.sin(t / 680);
  ctx.clearRect(0, 0, 560, 300);
  ctx.fillStyle = "#3f386d";
  ctx.fillRect(24, 148, 512, 4);
  ctx.fillStyle = "#52deb3";
  ctx.fillRect(target - 40, 94, 80, 112);
  ctx.fillStyle = "#ffcf73";
  ctx.beginPath();
  ctx.arc(x, 150, 16, 0, Math.PI * 2);
  ctx.fill();
  requestAnimationFrame(draw);
}
function hit() {
  if (dialog.open) return;
  state.turns++;
  state.streak = Math.abs(x - target) <= 40 ? state.streak + 1 : 0;
  state.best = Math.max(state.streak, state.best);
  target = 100 + Math.random() * 360;
  persist();
}
function restore(text) {
  const next = decode(text);
  if (!persistent) {
    el("notice").textContent = "Enable browser storage before importing.";
    return;
  }
  if (
    !confirm(
      "Replace current progress with " +
        next.turns +
        " turns and a best streak of " +
        next.best +
        "? The current save becomes the previous save.",
    )
  )
    return;
  try {
    localStorage.setItem(slot + ".previous", JSON.stringify(state));
    localStorage.setItem(slot, JSON.stringify(next));
  } catch {
    el("notice").textContent = "Could not store the save. Progress unchanged.";
    return;
  }
  state = next;
  show();
  el("notice").textContent = "Save restored.";
}
el("manage").onclick = () => {
  show();
  dialog.showModal();
};
el("back").onclick = () => dialog.close();
el("export").onclick = () => {
  const link = document.createElement("a");
  link.download = "signal-catch.json";
  link.href = URL.createObjectURL(
    new Blob([JSON.stringify(state)], { type: "application/json" }),
  );
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 30000);
  try {
    localStorage.setItem(slot + ".export", new Date().toISOString());
  } catch {
    storageFailure();
  }
  el("notice").textContent = "Check your downloads for the exported file.";
  show();
};
el("import").onchange = async (e) => {
  const file = e.target.files[0];
  e.target.value = "";
  if (!file) return;
  try {
    if (file.size > 4096) throw Error();
    restore(await file.text());
  } catch {
    el("notice").textContent = "Invalid Signal Catch save. Progress unchanged.";
  }
};
el("undo").onclick = () => {
  try {
    restore(localStorage.getItem(slot + ".previous"));
  } catch {
    el("notice").textContent = "Previous save unavailable.";
  }
};
board.onclick = hit;
el("catch").onclick = hit;
document.onkeydown = (e) => {
  if (e.code === "Space" && !dialog.open && e.target === document.body) {
    e.preventDefault();
    if (!e.repeat) hit();
  }
};
show();
requestAnimationFrame(draw);
if (location.hash === "#manage-saves") dialog.showModal();
