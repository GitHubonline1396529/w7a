// Render the w7a SVG icon masters to PNG.
// Development-only helper. Requires @resvg/resvg-js:
//   npm install --no-save @resvg/resvg-js
// Then run scripts/make-icon.cmd (which sets NODE_PATH for a temp install).
"use strict";

const fs = require("fs");
const path = require("path");

let Resvg;
try {
  ({ Resvg } = require("@resvg/resvg-js"));
} catch (err) {
  console.error("Missing @resvg/resvg-js. Run scripts\\make-icon.cmd instead.");
  console.error(err.message);
  process.exit(1);
}

const iconDir = path.resolve(__dirname, "..", "images", "icon");

const jobs = [
  ["w7a-256.svg", 256],
  ["w7a-256.svg", 128],
  ["w7a-256.svg", 64],
  ["w7a-256.svg", 48],
  ["w7a-32.svg", 32],
  ["w7a-32.svg", 24],
  ["w7a-16.svg", 16],
];

for (const [source, size] of jobs) {
  const svg = fs.readFileSync(path.join(iconDir, source));
  const resvg = new Resvg(svg, {
    fitTo: { mode: "width", value: size },
    background: "rgba(0,0,0,0)",
    logLevel: "error",
  });
  const png = resvg.render().asPng();
  const out = path.join(iconDir, `w7a-${size}.png`);
  fs.writeFileSync(out, png);
  console.log(`rendered ${path.basename(out)} (${png.length} bytes)`);
}
