// The demo's made-up files, drawn or composed here: real ones, that open once downloaded.

/** Sums of waves, the same on every visit. */
const wave = (x: number, seed: number) => Math.sin(x * 3 + seed) * 0.5 + Math.sin(x * 7 + seed * 2.3) * 0.3 + Math.sin(x * 17 + seed * 5.1) * 0.12;

const skies = [
  ["#1d2b53", "#f2a65a", "#0e1a2b"],
  ["#4a90c2", "#d9ecf5", "#27503f"],
  ["#5b3a6e", "#f7c59f", "#241a33"],
  ["#7fb7d6", "#fdf3dc", "#3b6b4a"],
  ["#23395b", "#b9d6f2", "#13233a"],
  ["#c9594b", "#ffd9a0", "#33202b"],
];

/** A picture of w by h pixels, as draw paints it. */
function picture(w: number, h: number, draw: (c: CanvasRenderingContext2D) => void): Promise<ArrayBuffer> {
  const canvas = Object.assign(document.createElement("canvas"), { width: w, height: h });
  draw(canvas.getContext("2d")!);
  return new Promise((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b.arrayBuffer()) : reject(new Error("no picture"))), "image/jpeg", 0.92));
}

/** A landscape: a sky, a sun and hills one behind the other, with a photo's grain. */
export const landscape = (seed: number, w = 2400, h = 1600) => picture(w, h, (c) => {
  const [top, low, ground] = skies[seed % skies.length];
  const sky = c.createLinearGradient(0, 0, 0, h * 0.7);
  sky.addColorStop(0, top);
  sky.addColorStop(1, low);
  c.fillStyle = sky;
  c.fillRect(0, 0, w, h);
  c.fillStyle = "#fff6dc";
  c.beginPath();
  c.arc(w * (0.2 + ((seed * 0.23) % 0.6)), h * 0.42, 60, 0, 7);
  c.fill();
  for (let i = 0; i < 5; i++) {
    c.fillStyle = ground;
    c.globalAlpha = 0.3 + i * 0.17;
    c.beginPath();
    c.moveTo(0, h);
    for (let x = 0; x <= w; x += 6) c.lineTo(x, h * (0.5 + i * 0.1) + (wave((x / w) * (1 + i * 0.4), seed * 3 + i) * h) / (9 + i * 2));
    c.lineTo(w, h);
    c.fill();
  }
  const grain = Object.assign(document.createElement("canvas"), { width: 256, height: 256 });
  const g = grain.getContext("2d")!;
  const dots = g.createImageData(256, 256);
  for (let i = 0; i < dots.data.length; i += 4) dots.data.set([0, 0, 0, Math.random() * 40], i);
  g.putImageData(dots, 0, 0);
  c.globalAlpha = 1;
  c.fillStyle = c.createPattern(grain, "repeat")!;
  c.fillRect(0, 0, w, h);
});

/** A house's ground floor: its walls, and the name of each room. */
export const floor = (rooms: string[]) => picture(2400, 1600, (c) => {
  c.fillStyle = "#fff";
  c.fillRect(0, 0, 2400, 1600);
  c.strokeStyle = "#dbe7ef";
  for (let i = 0; i < 2400; i += 50) c.strokeRect(i, -1, 50, 1602);
  for (let i = 0; i < 1600; i += 50) c.strokeRect(-1, i, 2402, 50);
  c.strokeStyle = "#16324a";
  c.lineWidth = 22;
  c.strokeRect(200, 200, 2000, 1200);
  c.lineWidth = 12;
  const at = [[200, 200, 1100, 700], [1300, 200, 900, 500], [1300, 700, 900, 700], [200, 900, 600, 500], [800, 900, 500, 500]];
  c.font = "48px sans-serif";
  c.textAlign = "center";
  at.forEach(([x, y, w, h], i) => {
    c.strokeRect(x, y, w, h);
    c.fillStyle = "#16324a";
    c.fillText(rooms[i], x + w / 2, y + h / 2);
    c.fillText(`${((w * h) / 40_000).toFixed(1)} m²`, x + w / 2, y + h / 2 + 64);
    c.fillStyle = "#fff";
    c.fillRect(x + w / 2 - 70, y + h - 14, 140, 28); // a door
  });
});

/** A slow tune of four chords, 16-bit mono. */
export function tune(seconds: number, shift: number): ArrayBuffer {
  const rate = 44_100;
  const n = seconds * rate;
  const file = new DataView(new ArrayBuffer(44 + n * 2));
  const text = (at: number, s: string) => [...s].forEach((ch, i) => file.setUint8(at + i, ch.charCodeAt(0)));
  text(0, "RIFF");
  file.setUint32(4, 36 + n * 2, true);
  text(8, "WAVEfmt ");
  file.setUint32(16, 16, true);
  file.setUint16(20, 1, true);
  file.setUint16(22, 1, true);
  file.setUint32(24, rate, true);
  file.setUint32(28, rate * 2, true);
  file.setUint16(32, 2, true);
  file.setUint16(34, 16, true);
  text(36, "data");
  file.setUint32(40, n * 2, true);
  const chords = [[0, 4, 7], [-3, 0, 4], [5, 9, 12], [-5, -1, 2]].map((notes) => notes.map((k) => (2 * Math.PI * 220 * 2 ** ((k + shift) / 12)) / rate));
  const round = 8 * rate; // composed once, then repeated
  for (let i = 0; i < Math.min(n, round); i++) {
    const beat = (i / rate) % 2;
    let v = 0;
    for (const f of chords[Math.floor(i / rate / 2) % 4]) v += Math.sin(i * f) + Math.sin(i * f * 2) * 0.3;
    file.setInt16(44 + i * 2, v * 5500 * Math.min(1, beat * 5) * Math.min(1, (2 - beat) * 3), true);
  }
  const bytes = new Uint8Array(file.buffer);
  for (let at = round; at < n; at += round) bytes.copyWithin(44 + at * 2, 44, 44 + Math.min(round, n - at) * 2);
  return file.buffer;
}

export const text = (s: string) => new TextEncoder().encode(s).buffer;

/** A PDF of one A4 page: a title, lines of text and a picture 3 by 2, of w pixels. */
export function pdf(title: string, lines: string[], image: ArrayBuffer, w = 2400): ArrayBuffer {
  const latin = (s: string) => Uint8Array.from(s, (ch) => (ch.charCodeAt(0) < 256 ? ch.charCodeAt(0) : 63));
  const escape = (s: string) => s.replace(/[\\()]/g, "\\$&");
  const write = (s: string, y: number, size: number) => `BT /F1 ${size} Tf 56 ${y} Td (${escape(s)}) Tj ET\n`;
  const page = write(title, 770, 24) + lines.map((l, i) => write(l, 735 - i * 20, 12)).join("") + "q 483 0 0 322 56 340 cm /P Do Q\n";
  const parts: Uint8Array[] = [];
  const offsets: number[] = [];
  let size = 0;
  const add = (part: string | Uint8Array) => {
    const bytes = typeof part === "string" ? latin(part) : part;
    parts.push(bytes);
    size += bytes.length;
  };
  const object = (head: string, stream?: Uint8Array) => {
    offsets.push(size);
    add(`${offsets.length} 0 obj\n${head}\n`);
    if (stream) {
      add("stream\n");
      add(stream);
      add("\nendstream\n");
    }
    add("endobj\n");
  };
  add("%PDF-1.4\n");
  object("<< /Type /Catalog /Pages 2 0 R >>");
  object("<< /Type /Pages /Kids [3 0 R] /Count 1 >>");
  object(`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 5 0 R /Resources << /Font << /F1 4 0 R >> /XObject << /P 6 0 R >> >> >>`);
  object("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>");
  const content = latin(page);
  object(`<< /Length ${content.length} >>`, content);
  object(`<< /Type /XObject /Subtype /Image /Width ${w} /Height ${(w * 2) / 3} /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length ${image.byteLength} >>`, new Uint8Array(image));
  const table = size;
  add(`xref\n0 ${offsets.length + 1}\n0000000000 65535 f \n${offsets.map((o) => `${String(o).padStart(10, "0")} 00000 n \n`).join("")}`);
  add(`trailer\n<< /Size ${offsets.length + 1} /Root 1 0 R >>\nstartxref\n${table}\n%%EOF\n`);
  const out = new Uint8Array(size);
  let at = 0;
  for (const p of parts) {
    out.set(p, at);
    at += p.length;
  }
  return out.buffer;
}
