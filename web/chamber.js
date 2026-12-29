import { follow, press, news, wants, plural, set } from "./house.js";
import { draw } from "./members.js";

const $ = (id) => document.getElementById(id);
const sides = { 1: "left", 3: "left", 4: "left", 2: "right", 5: "right" };
const seats = {};
let view, complaint, written = "";
const preview = document.cookie.includes("preview=1"); // one computer playing all devices

function furnish(v) {
  for (let s = 1; s <= v.seats; s++) {
    const el = document.createElement("div");
    el.className = "seat";
    el.innerHTML = `<div class="says"></div>${draw(s)}<div class="plate"><span></span><b></b></div>`;
    el.title = `${v.members[s].name}. ${v.members[s].creed}`;
    $(sides[s]).append(el);
    if (preview) {
      const plug = document.createElement("button");
      plug.className = "plug";
      plug.addEventListener("click", () => fetch(`/preview/${s}/${el.classList.contains("away") ? "on" : "off"}`, { method: "POST", headers: { "X-Switch": "1" } }));
      el.append(plug);
    }
    seats[s] = { el, plug: el.querySelector(".plug"), says: el.querySelector(".says"), name: el.querySelector("span"), vote: el.querySelector("b") };
  }
}

function render(v) {
  if (!v) { set($("news"), news(null)); $("lamp").disabled = true; return; }
  view = v;
  if (!seats[1]) furnish(v);
  const m = v.state.motion, shown = m ?? v.state.last;
  document.body.classList.toggle("lit", v.state.lamp);
  document.body.classList.toggle("night", v.night);
  document.body.classList.toggle("debating", Boolean(m));
  document.body.classList.toggle("sitting", Boolean(v.speaker));
  set($("motion"), m ? wants(m.on) : `The lamp is ${v.state.lamp ? "on" : "off"}.`);
  set($("news"), complaint ?? news(v));
  $("time").style.transform = `scaleX(${m ? v.leftMs / v.debateMs : 0})`;
  $("lamp").disabled = !v.speaker;
  set($("hint"), !v.speaker ? "" : m ? "Pull again to sign the petition" : `Pull the cord to ask for ${v.state.lamp ? "darkness" : "light"}`);

  const words = v.minutes.filter((r) => r.kind === "speech" && r.motion === m?.id);
  const speaking = v.leftMs > 0 ? words.at(-1)?.seat : 0;
  for (let s = 1; s <= v.seats; s++) {
    const { el, plug, says, name, vote } = seats[s], here = v.phase !== "sitting" || s in v.present;
    const speech = shown?.speeches[s] ?? "", ballot = shown?.votes[s] ?? "";
    el.classList.toggle("away", !here);
    el.classList.toggle("chair", s === v.speaker);
    el.classList.toggle("now", s === speaking);
    el.dataset.vote = here ? ballot : "";
    if (speech) set(says, speech);
    says.classList.toggle("on", Boolean(speech) && here);
    set(name, v.members[s].short);
    if (plug) set(plug, here ? "Unplug" : "Plug in");
    set(vote, here ? { aye: "Aye", no: "No", abstain: "Abstains" }[ballot] ?? "" : "Absent");
  }
  minutes(v);
  set($("device"), v.me
    ? `This screen is ${v.members[v.me].name}, device ${v.id}, running ${v.version}. ${plural(v.state.motions, "motion")} so far, ${v.state.passed} carried.`
    : `Device ${v.id}, running ${v.version}, has no seat yet.`);
}

function minutes(v) {
  const list = $("minutes"), stamp = JSON.stringify(v.minutes);
  if (stamp === written) return;
  written = stamp;
  list.replaceChildren(...[...v.minutes].reverse().filter((r) => r.kind !== "speech").map((r) => {
    const li = document.createElement("li"), t = document.createElement("time"), who = v.members[r.seat]?.name;
    t.textContent = new Date(r.at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
    li.className = r.kind;
    li.append(t, {
      speaker: () => `${who} takes the chair.`,
      motion: () => `Motion ${r.motion}: ${wants(r.on)}`,
      petition: () => `${plural(r.count, "signature")} added.`,
      vote: () => `${who} ${{ aye: "votes aye", no: "votes no", abstain: "abstains" }[r.vote]}.`,
      act: () => `Motion ${r.motion} ${r.on ? "carried" : "thrown out"}, ${r.text}.`,
    }[r.kind]());
    return li;
  }));
}

$("lamp").addEventListener("click", async () => {
  $("lamp").classList.add("pulled");
  setTimeout(() => $("lamp").classList.remove("pulled"), 140);
  complaint = await press();
  if (complaint) { set($("news"), complaint); setTimeout(() => { complaint = null; if (view) set($("news"), news(view)); }, 4000); }
});
follow(render);
