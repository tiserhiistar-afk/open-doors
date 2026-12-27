"use strict";
// The doors. Each kind of service has a door of its own, so that a control
// panel never looks like a media player. All are drawn in a box of 110 x 176
// with the ground at the bottom.

const knob = (x, y, r = 3.2) => `<circle cx="${x}" cy="${y}" r="${r}" class="brass"/>`;
const frame = (inner, x = 17, y = 40, w = 76) => `<rect x="${x - 6}" y="${y - 6}" width="${w + 12}" height="${182 - y}" rx="3" class="stone"/>${inner}`;
const panel = (x, y, w, h) => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="2" class="panel"/>`;

const DOORS = {
  admin: `<path d="M8 176V81a47 47 0 0 1 94 0V176Z" class="stone"/><path d="M17 83a38 38 0 0 1 76 0Z" class="pane"/><path d="M55 45V83M28 56L55 83L82 56" class="bar"/><rect x="17" y="83" width="76" height="93" class="c1"/>
    <path d="M55 83V176" class="gap"/>${panel(23, 90, 25, 34)}${panel(62, 90, 25, 34)}${panel(23, 132, 25, 34)}${panel(62, 132, 25, 34)}${knob(50.5, 128)}${knob(59.5, 128)}<rect x="2" y="170" width="106" height="6" class="step"/>`,
  shell: frame(`<rect x="17" y="40" width="76" height="136" class="c2"/><rect x="33" y="54" width="44" height="26" rx="2" class="dark"/><path d="M42 54V80M51 54V80M60 54V80M69 54V80" class="bar"/>
    <path d="M17 96H93M17 146H93" class="gap"/><g class="rivet"><circle cx="23" cy="46" r="1.8"/><circle cx="87" cy="46" r="1.8"/><circle cx="23" cy="102" r="1.8"/><circle cx="87" cy="102" r="1.8"/><circle cx="23" cy="152" r="1.8"/><circle cx="87" cy="152" r="1.8"/><circle cx="23" cy="170" r="1.8"/><circle cx="87" cy="170" r="1.8"/></g>
    <rect x="72" y="108" width="7" height="28" rx="3" class="brass"/>`),
  files: frame(`<rect x="11" y="40" width="88" height="136" class="c3"/><path d="M11 60H99M11 72H99M11 84H99M11 96H99M11 108H99M11 120H99M11 132H99M11 144H99M11 156H99" class="slat"/><rect x="11" y="40" width="88" height="11" class="dark"/>
    <rect x="46" y="156" width="18" height="14" rx="2" class="brass"/><path d="M50 156v-4a5 5 0 0 1 10 0v4" class="bow"/>`, 11, 40, 88),
  db: frame(`<rect x="11" y="62" width="88" height="114" rx="4" class="c4"/><circle cx="55" cy="118" r="37" class="stone"/><circle cx="55" cy="118" r="31" class="c4"/><circle cx="55" cy="118" r="11" class="dark"/>
    <path d="M55 96V140M33 118H77M39.500 102.500L70.500 133.500M70.500 102.500L39.500 133.500" class="wheel"/><circle cx="55" cy="118" r="5" class="brass"/><path d="M99 84h5v14h-5M99 138h5v14h-5" class="step"/>`, 11, 62, 88),
  docker: `<rect x="5" y="46" width="100" height="130" class="c5"/><path d="M14 52V170M23 52V170M32 52V170M41 52V170M69 52V170M78 52V170M87 52V170M96 52V170" class="slat"/><path d="M55 46V176" class="gap"/><path d="M48 50V172M62 50V172" class="rod"/>
    <path d="M40 118h15M55 118h15" class="wheel"/><rect x="5" y="46" width="100" height="130" class="edge"/>`,
  media: `<path d="M4 38H106V54H4Z" class="dark"/><g class="lamp"><circle cx="13" cy="46" r="3"/><circle cx="27" cy="46" r="3"/><circle cx="41" cy="46" r="3"/><circle cx="55" cy="46" r="3"/><circle cx="69" cy="46" r="3"/><circle cx="83" cy="46" r="3"/><circle cx="97" cy="46" r="3"/></g>
    <rect x="11" y="54" width="88" height="122" class="stone"/><rect x="17" y="60" width="76" height="116" class="c6"/><path d="M55 60V176" class="gap"/><circle cx="36" cy="88" r="11" class="pane"/><circle cx="74" cy="88" r="11" class="pane"/><path d="M48 116V146M62 116V146" class="rod"/>`,
  vpn: `<path d="M5 176V88a50 50 0 0 1 100 0V176Z" class="stone"/><path d="M15 176V88a40 40 0 0 1 80 0V176Z" class="c7"/><path d="M26 176V92a29 29 0 0 1 58 0V176Z" class="deep"/><path d="M38 176V97a17 17 0 0 1 34 0V176Z" class="dark"/>
    <path d="M15 146H95" class="gate"/><circle cx="55" cy="146" r="9" class="brass"/><path d="M55 143v6" class="gap"/>`,
  web: `<path d="M9 40H101L107 60H3Z" class="c8"/><path d="M22 40L18 60M35 40L33 60M48 40L47.500 60M62 40L62.500 60M75 40L77 60M88 40L92 60" class="awning"/><rect x="11" y="60" width="88" height="116" class="stone"/><rect x="17" y="66" width="76" height="110" class="c8"/>
    <rect x="25" y="74" width="60" height="62" rx="2" class="pane"/><path d="M31 110L58 80M40 122L74 84" class="glint"/>${panel(25, 144, 60, 24)}${knob(80, 140)}`,
  helper: `<rect x="25" y="96" width="60" height="80" rx="3" class="stone"/><rect x="31" y="102" width="48" height="74" class="c9"/>${panel(37, 108, 36, 26)}<rect x="41" y="146" width="28" height="7" rx="2" class="dark"/>${knob(73, 142, 2.600)}<circle cx="94" cy="122" r="4" class="brass"/>`,
  share: frame(`<rect x="17" y="40" width="76" height="136" class="deep"/><path d="M17 78Q36 66 54 82V146Q36 158 17 148Z" class="c9"/><path d="M93 78Q74 66 56 82V146Q74 158 93 148Z" class="c9"/><path d="M24 92H47M24 102H47M24 112H47M24 122H47M24 132H47M63 92H86M63 102H86M63 112H86M63 122H86M63 132H86" class="slat"/>`),
  mail: frame(`<rect x="17" y="40" width="76" height="136" class="c1"/>${panel(27, 50, 56, 40)}<rect x="31" y="100" width="48" height="11" rx="2" class="brass"/><path d="M35 105.500H75" class="gap"/>${panel(27, 122, 56, 44)}<path d="M40 60h30v20h-30zM40 60l15 11l15-11" class="letter"/>${knob(86, 116)}`),
  unknown: frame(`<rect x="17" y="40" width="76" height="136" class="c10"/><text x="55" y="122" class="ask">?</text>${knob(85, 112)}`),
};
DOORS.box = DOORS.docker;

const SIGNS = {
  red: `<g transform="translate(92 34)"><circle r="14" class="sign1"/><rect x="-8.500" y="-2.800" width="17" height="5.600" rx="1" fill="#fff"/></g>`,
  amber: `<g transform="translate(92 34)"><path d="M0-15L15 11H-15Z" class="sign2"/><path d="M0-6V3" class="mark"/><circle cy="7" r="1.700" class="markdot"/></g>`,
};

// doorSvg draws one door with its number and, if needed, a warning sign.
function doorSvg(kind, port, level) {
  const s = String(port), w = 16 + s.length * 11;
  return `<svg viewBox="0 0 110 178" aria-hidden="true"><g>${DOORS[kind] || DOORS.unknown}</g><rect x="${55 - w / 2}" y="5" width="${w}" height="24" rx="4" class="plate"/><rect x="${55 - w / 2 + 2}" y="7" width="${w - 4}" height="20" rx="2.500" class="plate2"/><text x="55" y="22.500" class="number">${s}</text>${SIGNS[level] || ""}</svg>`;
}
