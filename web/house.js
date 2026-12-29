// The link to the House, shared by all three screens.
export function follow(render) {
  let source, silent;
  const lost = () => render(null);
  const open = () => {
    source?.close();
    source = new EventSource("/api/events");
    source.onmessage = (e) => { clearTimeout(silent); render(JSON.parse(e.data)); };
    source.onerror = () => {
      clearTimeout(silent);
      silent = setTimeout(lost, 1500);
      if (source.readyState === EventSource.CLOSED) setTimeout(open, 2000);
    };
  };
  open();
}

export async function press() {
  try {
    const r = await fetch("/api/press", { method: "POST", headers: { "X-Switch": "1" } });
    const body = await r.json();
    return r.ok ? null : body.error;
  } catch {
    return "This device is not answering. Check its power and network.";
  }
}

export const wants = (on) => (on ? "That the lamp be lit." : "That the lamp be put out.");
export const plural = (n, one, many = one + "s") => `${n} ${n === 1 ? one : many}`;

// One sentence on what is going on, the same on every screen.
export function news(v) {
  if (!v) return "Lost touch with the House. Trying again.";
  if (v.phase === "gathering") return `Waiting for members: ${v.heard} of ${v.seats} are here.`;
  const m = v.state.motion, here = Object.keys(v.present ?? {}).length;
  if (!v.speaker) {
    return here < v.quorum
      ? `No quorum. ${plural(here, "member is", "members are")} here and ${v.quorum} are needed, so the lamp stays ${v.state.lamp ? "on" : "off"}.`
      : "The House is choosing a Speaker.";
  }
  if (v.unread > 5) return `Reading ${v.unread} missed minutes.`;
  if (m) {
    const left = Math.ceil(v.leftMs / 1000);
    return left > 0 ? `${plural(m.signatures, "signature")}. The House votes in ${plural(left, "second")}.` : "The House is voting.";
  }
  const last = v.state.last;
  if (!last) return "The House is sitting and has nothing to do.";
  const score = `${last.ayes} to ${last.noes}`;
  if (last.passed) return `Carried, ${score}. The lamp is ${last.on ? "on" : "off"}.`;
  return last.ayes === last.noes
    ? `A tie, ${score}, so nothing changes. The lamp is ${v.state.lamp ? "on" : "off"}.`
    : `Thrown out, ${score}. The lamp stays ${v.state.lamp ? "on" : "off"}.`;
}

export function set(el, text) { if (el.textContent !== text) el.textContent = text; }
