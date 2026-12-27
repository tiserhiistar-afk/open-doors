"use strict";
// A small QR code writer: bytes, error correction M, versions 1 to 6 (up to
// 106 characters). Enough for the address of a door.

const QR = (() => {
  // per version: [data codewords per block, number of blocks, correction codewords per block]
  const SIZES = [null, [16, 1, 10], [28, 1, 16], [44, 1, 26], [32, 2, 18], [43, 2, 24], [27, 4, 16]];
  const EXP = [], LOG = [];
  for (let i = 0, x = 1; i < 255; i++) { EXP[i] = x; LOG[x] = i; x = x << 1 ^ (x > 127 ? 0x11d : 0); }
  const mul = (a, b) => (a && b ? EXP[(LOG[a] + LOG[b]) % 255] : 0);

  function correction(data, n) {
    let g = [1];
    for (let i = 0; i < n; i++) { const h = [...g, 0]; for (let j = 0; j < g.length; j++) h[j + 1] ^= mul(g[j], EXP[i]); g = h; }
    const r = [...data, ...Array(n).fill(0)];
    for (let i = 0; i < data.length; i++) { const f = r[i]; if (f) for (let j = 0; j < g.length; j++) r[i + j] ^= mul(g[j], f); }
    return r.slice(data.length);
  }

  function words(text) {
    const b = [...new TextEncoder().encode(text)], v = SIZES.findIndex((s) => s && s[0] * s[1] >= b.length + 2);
    if (v < 0) throw new Error("too long");
    const [size, blocks, fix] = SIZES[v], bits = [0, 1, 0, 0];
    const put = (x, n) => { for (let i = n - 1; i >= 0; i--) bits.push(x >> i & 1); };
    put(b.length, 8); b.forEach((x) => put(x, 8));
    for (let i = 0; i < 4 && bits.length < size * blocks * 8; i++) bits.push(0);
    while (bits.length % 8) bits.push(0);
    const d = [];
    for (let i = 0; i < bits.length; i += 8) d.push(parseInt(bits.slice(i, i + 8).join(""), 2));
    for (let i = 0; d.length < size * blocks; i++) d.push(i % 2 ? 0x11 : 0xec);
    const parts = Array.from({ length: blocks }, (_, i) => d.slice(i * size, (i + 1) * size)), fixes = parts.map((p) => correction(p, fix)), out = [];
    for (let i = 0; i < size; i++) for (const p of parts) out.push(p[i]);
    for (let i = 0; i < fix; i++) for (const p of fixes) out.push(p[i]);
    return { v, out };
  }

  const MASKS = [(r, c) => (r + c) % 2, (r) => r % 2, (r, c) => c % 3, (r, c) => (r + c) % 3, (r, c) => ((r >> 1) + Math.floor(c / 3)) % 2, (r, c) => r * c % 2 + r * c % 3, (r, c) => (r * c % 2 + r * c % 3) % 2, (r, c) => ((r + c) % 2 + r * c % 3) % 2];

  function draw(text) {
    const { v, out } = words(text), n = 17 + 4 * v, m = Array.from({ length: n }, () => Array(n).fill(null)), fixed = m.map((r) => r.map(() => false));
    const set = (r, c, x) => { if (r >= 0 && c >= 0 && r < n && c < n) { m[r][c] = x; fixed[r][c] = true; } };
    for (const [r0, c0] of [[0, 0], [0, n - 7], [n - 7, 0]]) for (let r = -1; r < 8; r++) for (let c = -1; c < 8; c++) {
      const e = Math.max(Math.abs(r - 3), Math.abs(c - 3)); set(r0 + r, c0 + c, +(e !== 2 && e !== 4));
    }
    if (v > 1) for (let r = -2; r < 3; r++) for (let c = -2; c < 3; c++) set(n - 7 + r, n - 7 + c, +(Math.max(Math.abs(r), Math.abs(c)) !== 1));
    for (let i = 8; i < n - 8; i++) { set(6, i, +(i % 2 === 0)); set(i, 6, +(i % 2 === 0)); }
    const format = (mask, x) => {
      let d = mask, e = d << 10; // correction level M is 00
      for (let i = 4; i >= 0; i--) if (e >> (i + 10) & 1) e ^= 0x537 << i;
      e = (d << 10 | e) ^ 0x5412;
      const bit = (i) => (x ? e >> i & 1 : 0);
      for (let i = 0; i < 6; i++) { set(i, 8, bit(i)); set(8, 5 - i, bit(9 + i)); }
      set(7, 8, bit(6)); set(8, 8, bit(7)); set(8, 7, bit(8));
      for (let i = 0; i < 8; i++) set(8, n - 1 - i, bit(i));
      for (let i = 0; i < 7; i++) set(n - 7 + i, 8, bit(8 + i));
      set(n - 8, 8, 1);
    };
    format(0, false);
    let k = 0;
    for (let c = n - 1, up = true; c > 0; c -= 2, up = !up) {
      if (c === 6) c--;
      for (let i = 0; i < n; i++) for (const cc of [c, c - 1]) {
        const r = up ? n - 1 - i : i;
        if (!fixed[r][cc]) { m[r][cc] = k < out.length * 8 ? out[k >> 3] >> (7 - (k & 7)) & 1 : 0; k++; }
      }
    }
    const flip = (mask) => { for (let r = 0; r < n; r++) for (let c = 0; c < n; c++) if (!fixed[r][c] && MASKS[mask](r, c) === 0) m[r][c] ^= 1; };
    let best = [Infinity, 0];
    for (let mask = 0; mask < 8; mask++) { flip(mask); format(mask, true); const p = penalty(m, n); if (p < best[0]) best = [p, mask]; flip(mask); }
    flip(best[1]); format(best[1], true);
    return m;
  }

  function penalty(m, n) {
    let p = 0, dark = 0;
    const line = (get) => {
      let run = 0, last = -1, h = "";
      for (let i = 0; i < n; i++) { const x = get(i); h += x; if (x === last) { run++; if (run === 5) p += 3; else if (run > 5) p++; } else { run = 1; last = x; } }
      for (const s of ["10111010000", "00001011101"]) for (let i = h.indexOf(s); i >= 0; i = h.indexOf(s, i + 1)) p += 40;
    };
    for (let i = 0; i < n; i++) { line((j) => m[i][j]); line((j) => m[j][i]); }
    for (let r = 0; r < n; r++) for (let c = 0; c < n; c++) { dark += m[r][c]; if (r && c && m[r][c] === m[r - 1][c] && m[r][c] === m[r][c - 1] && m[r][c] === m[r - 1][c - 1]) p += 3; }
    return p + Math.floor(Math.abs(dark / n / n * 20 - 10)) * 10;
  }

  // svg draws the code with the quiet border that cameras need.
  function svg(text) {
    const m = draw(text), n = m.length;
    let d = "";
    for (let r = 0; r < n; r++) for (let c = 0; c < n; c++) if (m[r][c]) d += `M${c + 4} ${r + 4}h1v1h-1z`;
    return `<svg viewBox="0 0 ${n + 8} ${n + 8}" shape-rendering="crispEdges" role="img"><rect width="100%" height="100%" fill="#fff"/><path d="${d}" fill="#000"/></svg>`;
  }
  return { draw, svg };
})();

if (typeof module !== "undefined") module.exports = QR;
