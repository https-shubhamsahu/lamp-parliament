// The members, drawn on a 120 by 120 square. `wig` says where the Speaker's wig sits.
const eyes = (x1, x2, y, r = 7) => `<g class="eyes"><circle cx="${x1}" cy="${y}" r="${r}" fill="#fff"/><circle cx="${x2}" cy="${y}" r="${r}" fill="#fff"/><circle cx="${x1 + 1}" cy="${y + 1}" r="${r * 0.48}" fill="#17211b"/><circle cx="${x2 + 1}" cy="${y + 1}" r="${r * 0.48}" fill="#17211b"/></g>`;
const line = (d, w = 3, c = "#17211b") => `<path d="${d}" fill="none" stroke="${c}" stroke-width="${w}" stroke-linecap="round" stroke-linejoin="round"/>`;

export const drawings = {
  1: { // moth
    wig: [60, 40, 0.86],
    art: `<g class="flap"><path d="M56 62C34 30 6 34 5 58c-1 20 16 27 28 25-10 8-10 25 4 29 13 3 20-14 21-30z" fill="#c99a66"/>
      <path d="M50 64C36 48 20 46 17 58c-2 11 8 16 18 14z" fill="#e4c190"/><circle cx="29" cy="60" r="6" fill="#6b3f2a"/><circle cx="29" cy="60" r="2.4" fill="#f3dcae"/></g>
      <g class="flap other"><path d="M64 62C86 30 114 34 115 58c1 20-16 27-28 25 10 8 10 25-4 29-13 3-20-14-21-30z" fill="#c99a66"/>
      <path d="M70 64c14-16 30-18 33-6 2 11-8 16-18 14z" fill="#e4c190"/><circle cx="91" cy="60" r="6" fill="#6b3f2a"/><circle cx="91" cy="60" r="2.4" fill="#f3dcae"/></g>
      ${line("M54 36C50 20 42 14 34 13M66 36c4-16 12-22 20-23", 3, "#8a5a3a")}
      ${line("M47 22l-6 3M43 17l-5 5M73 22l6 3M77 17l5 5", 2.4, "#8a5a3a")}
      <path d="M60 34c14 0 18 12 16 24-1 8 3 14 0 28-2 12-10 22-16 22s-14-10-16-22c-3-14 1-20 0-28-2-12 2-24 16-24z" fill="#8a5a3a"/>
      ${line("M46 78c8 5 20 5 28 0M47 90c8 5 18 5 26 0", 3, "#6b3f2a")}${eyes(52, 69, 50, 8.5)}${line("M56 64c3 3 6 3 9 0", 2.6)}`,
  },
  2: { // electricity bill
    wig: [60, 26, 0.95],
    art: `<path d="M30 14h60v84l-7.5 8-7.5-8-7.5 8-7.5-8-7.5 8-7.5-8-7.5 8-7.5-8z" fill="#f4f7ee"/><path d="M30 14h60v13H30z" fill="#9b2d2a"/>
      ${line("M38 74h30M38 82h22", 3, "#a9b5a4")}${line("M74 74h8M74 82h8", 3, "#9b2d2a")}
      ${eyes(49, 71, 46, 7.5)}${line("M40 36l14 4M80 36l-14 4", 3.4)}${line("M52 62c5-4 11-4 16 0", 3)}
      <circle cx="71" cy="46" r="10.5" fill="none" stroke="#d9a441" stroke-width="3"/>${line("M81 50c4 8 3 16 1 24", 1.8, "#d9a441")}
      ${line("M30 70c-10 2-12 12-4 16M90 70c10 2 12 12 4 16", 4, "#f4f7ee")}`,
  },
  3: { // rulebook
    wig: [59, 24, 1],
    art: `<path d="M26 18h62a6 6 0 0 1 6 6v78H32a8 8 0 0 1-8-8V20z" fill="#27466b"/><path d="M32 92h62v10H32a5 5 0 0 1 0-10z" fill="#f4f7ee"/>${line("M36 97h56", 1.6, "#a9b5a4")}
      <path d="M32 18v74" stroke="#1a3150" stroke-width="4"/><path d="M76 92v22l-5-5-5 5V92z" fill="#9b2d2a"/>
      ${eyes(51, 75, 48, 7)}<rect x="40.5" y="38" width="21" height="19" rx="4" fill="none" stroke="#d9a441" stroke-width="3"/><rect x="64.5" y="38" width="21" height="19" rx="4" fill="none" stroke="#d9a441" stroke-width="3"/>
      ${line("M61.5 46h3", 3, "#d9a441")}${line("M54 71h18", 3.2, "#f4f7ee")}`,
  },
  4: { // pillow
    wig: [58, 36, 1],
    art: `<path d="M14 42c-6-10 4-14 12-9 20 5 48 5 68 0 8-5 18-1 12 9-4 16-4 32 0 48 6 10-4 14-12 9-20-5-48-5-68 0-8 5-18 1-12-9 4-16 4-32 0-48z" fill="#b9c9de"/>
      ${line("M24 42c3 3 5 5 6 9M96 42c-3 3-5 5-6 9M24 90c3-3 5-5 6-9M96 90c-3-3-5-5-6-9", 2.6, "#8ea3bf")}
      <g class="shut">${line("M42 62c3 4 10 4 13 0M66 62c3 4 10 4 13 0", 3.2)}</g><g class="open">${eyes(48, 73, 60, 7)}<path d="M40 52h17v7H40zM65 52h17v7H65z" fill="#b9c9de"/></g>
      <ellipse cx="61" cy="77" rx="5" ry="4" fill="#51688a"/><g class="cap"><path d="M34 38C42 16 74 8 92 22c8 6 10 14 8 22-6-10-12-13-18-11z" fill="#9b2d2a"/><path d="M31 40c14-7 36-9 53-5" stroke="#f4f7ee" stroke-width="8" stroke-linecap="round" fill="none"/><circle cx="101" cy="46" r="6.5" fill="#f4f7ee"/></g>`,
  },
  5: { // mule
    wig: [60, 34, 0.92],
    art: `<path d="M40 40C26 26 22 6 30 4c9-1 18 16 22 32zM80 40C94 26 98 6 90 4c-9-1-18 16-22 32z" fill="#6f665f"/><path d="M41 34C33 24 29 12 32 11c5 0 11 11 15 22zM79 34c8-10 12-22 9-23-5 0-11 11-15 22z" fill="#c8a79a"/>
      <path d="M60 28c18 0 24 12 23 28-1 12-4 18-4 30 0 14-8 24-19 24s-19-10-19-24c0-12-3-18-4-30-1-16 5-28 23-28z" fill="#857b73"/>
      <path d="M60 78c13 0 20 8 19 17-1 10-9 16-19 16s-18-6-19-16c-1-9 6-17 19-17z" fill="#d8cdc2"/><circle cx="52" cy="90" r="2.6" fill="#17211b"/><circle cx="68" cy="90" r="2.6" fill="#17211b"/>${line("M50 102c6-4 14-4 20 0", 3)}
      ${eyes(48, 72, 56, 7)}${line("M38 45l17 6M82 45l-17 6", 4)}<path d="M54 30c0-8 3-13 6-15 3 2 6 7 6 15z" fill="#3b342f"/>`,
  },
};

const curl = (x, y) => `<circle cx="${x}" cy="${y}" r="7.5" fill="#eef0ea"/><circle cx="${x}" cy="${y}" r="3.2" fill="none" stroke="#b9c0b4" stroke-width="1.8"/>`;
const wig = `<g>${[-30, 30].map((x) => [4, 17, 30, 43].map((y) => curl(x, y)).join("")).join("")}<path d="M-32 6C-32-22 32-22 32 6 20-6-20-6-32 6z" fill="#eef0ea"/>${line("M-20-8C-10-14 10-14 20-8M0-15v8", 1.8, "#b9c0b4")}</g>`;

export function draw(seat) {
  const { art, wig: [x, y, k] } = drawings[seat];
  return `<svg viewBox="-4 -4 128 122" aria-hidden="true"><g class="who">${art}<g class="wig" transform="translate(${x} ${y}) scale(${k})">${wig}</g></g></svg>`;
}
