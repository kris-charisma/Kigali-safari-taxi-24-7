import sharp from "sharp";
import { writeFile } from "node:fs/promises";

const SOURCE = "assets/source/Kigali Safari Taxi Logo.png";
const NAVY = "#101f33";

// The official artwork is a wide lockup on a white canvas. Crop the circular
// badge (including the tower antenna) and remove the outside white so the
// emblem can sit cleanly on a light tile in the header and footer.
const emblemCrop = await sharp(SOURCE)
  .extract({ left: 12, top: 276, width: 530, height: 530 })
  .png()
  .toBuffer();
const circularMask = Buffer.from(
  '<svg xmlns="http://www.w3.org/2000/svg" width="512" height="512"><circle cx="256" cy="256" r="254" fill="#fff"/></svg>',
);
const emblemMaster = await sharp(emblemCrop)
  .resize(512, 512, { kernel: "lanczos3" })
  .composite([{ input: circularMask, blend: "dest-in" }])
  .png()
  .toBuffer();
const emblem = await sharp(emblemMaster)
  .resize(256, 256, { kernel: "lanczos3" })
  .png({ compressionLevel: 9, palette: true, quality: 100, effort: 10 })
  .toBuffer();
await writeFile("static/img/emblem.png", emblem);

// A navy app-icon tile keeps the gold ring and white badge legible against
// both light and dark browser chrome.
const tileMark = await sharp(emblemMaster)
  .resize(460, 460, { kernel: "lanczos3" })
  .png()
  .toBuffer();
const tileBackground = Buffer.from(
  `<svg xmlns="http://www.w3.org/2000/svg" width="512" height="512"><rect width="512" height="512" rx="112" fill="${NAVY}"/></svg>`,
);
const tile = await sharp(tileBackground)
  .composite([{ input: tileMark, left: 26, top: 26 }])
  .png({ compressionLevel: 9, palette: true, quality: 100, effort: 10 })
  .toBuffer();

// Structured-data logo, also used by consumers that want a square brand mark.
await writeFile("static/img/favicon-512.png", tile);

// Apple touch icons should be opaque; iOS applies its own corner mask.
await sharp(tile)
  .resize(180, 180, { kernel: "lanczos3" })
  .flatten({ background: NAVY })
  .png({ compressionLevel: 9 })
  .toFile("static/apple-touch-icon.png");

// A multi-resolution ICO gives Windows and legacy browsers crisp small sizes.
const icoSizes = [16, 32, 48];
const icoPngs = await Promise.all(
  icoSizes.map((size) =>
    sharp(tile).resize(size, size, { kernel: "lanczos3" }).png({ compressionLevel: 9 }).toBuffer(),
  ),
);
const header = Buffer.alloc(6);
header.writeUInt16LE(0, 0); // reserved
header.writeUInt16LE(1, 2); // image type: icon
header.writeUInt16LE(icoSizes.length, 4); // image count

let offset = 6 + 16 * icoSizes.length;
const entries = icoSizes.map((size, index) => {
  const png = icoPngs[index];
  const entry = Buffer.alloc(16);
  entry[0] = size; // width
  entry[1] = size; // height
  entry[2] = 0; // palette size
  entry[3] = 0; // reserved
  entry.writeUInt16LE(1, 4); // colour planes
  entry.writeUInt16LE(32, 6); // bits per pixel
  entry.writeUInt32LE(png.length, 8);
  entry.writeUInt32LE(offset, 12);
  offset += png.length;
  return entry;
});
await writeFile("static/favicon.ico", Buffer.concat([header, ...entries, ...icoPngs]));

// SVG favicon embeds a 128 px raster of the official emblem so it stays crisp
// at tab sizes while keeping a single scalable link target.
const svgPng = await sharp(tile).resize(128, 128, { kernel: "lanczos3" }).png().toBuffer();
const faviconSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128" role="img" aria-label="Kigali Safari Taxi 24/7"><image width="128" height="128" href="data:image/png;base64,${svgPng.toString("base64")}"/></svg>\n`;
await writeFile("static/favicon.svg", faviconSVG);

// Social sharing image (Open Graph / Twitter cards).
await sharp("static/img/og-cover.webp")
  .jpeg({ quality: 88, mozjpeg: true })
  .toFile("static/img/og-cover.jpg");

// Clean horizontal official lockup for press, invoices and email signatures.
const fullLogo = await sharp(SOURCE)
  .extract({ left: 8, top: 278, width: 1240, height: 616 })
  .resize(1200, 596, { fit: "contain", background: "#ffffff" })
  .png({ compressionLevel: 9, palette: true, quality: 100, effort: 10 })
  .toFile("static/img/logo.png");

console.log(
  `Brand assets generated from ${SOURCE}: emblem.png (${emblem.length} B), logo.png (${fullLogo.size} B), favicons, Apple touch icon and og-cover.jpg`,
);
