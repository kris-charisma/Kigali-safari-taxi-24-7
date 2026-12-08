import sharp from "sharp";
import { access, mkdir } from "node:fs/promises";
import path from "node:path";

const sourceDir = "assets/source";
const outputDir = "static/img";
await mkdir(outputDir, { recursive: true });

const jobs = [
  // Hero — full frame, no cropping. Width-only resize preserves the source
  // aspect ratio so the image is never zoomed or clipped at any breakpoint.
  { input: "Kigali-City.webp", name: "hero", width: 1920, fit: "inside" },
  { input: "Kigali-City.webp", name: "og-cover", width: 1200, height: 630, position: "centre" },

  // Service imagery.
  { input: "airport-kigali.jpg", name: "service-airport", width: 1200, height: 900, position: "centre" },
  { input: "kigali-street.jpg", name: "service-private-taxi", width: 1200, height: 900, position: "centre" },
  { input: "kigali-sunset.jpg", name: "service-city-tour", width: 1200, height: 900, position: "attention" },
  { input: "safari-giraffe.jpg", name: "service-safari", width: 1200, height: 900, position: "attention" },
  { input: "hotel-kivu.jpg", name: "service-hotel", width: 1200, height: 900, position: "centre" },
  { input: "custom-road.jpg", name: "service-custom", width: 1200, height: 900, position: "centre" },

  // Destination imagery.
  { input: "kigali-sunset.jpg", name: "dest-kigali", width: 1200, height: 1000, position: "attention" },
  { input: "akagera-panorama.jpg", name: "dest-akagera", width: 1200, height: 1000, position: "centre" },
  { input: "volcanoes-park.jpg", name: "dest-volcanoes", width: 1200, height: 1000, position: "centre" },
  { input: "lake-kivu.jpg", name: "dest-lake-kivu", width: 1200, height: 1000, position: "centre" },
  { input: "nyungwe.jpg", name: "dest-nyungwe", width: 1200, height: 1000, position: "centre" },
  { input: "musanze.jpg", name: "dest-musanze", width: 1200, height: 1000, position: "centre" },

  // Editorial and conversion backgrounds.
  { input: "safari-car.jpg", name: "why-safari-car", width: 1400, height: 1100, position: "centre" },
  { input: "nyungwe.jpg", name: "cta-rwanda", width: 2200, height: 1100, position: "centre" },
];

const exists = async (file) => {
  try {
    await access(file);
    return true;
  } catch {
    return false;
  }
};

for (const job of jobs) {
  const avifPath = path.join(outputDir, `${job.name}.avif`);
  const webpPath = path.join(outputDir, `${job.name}.webp`);

  if ((await exists(avifPath)) && (await exists(webpPath))) {
    console.log(`skipped ${job.name}`);
    continue;
  }

  const inputPath = path.join(sourceDir, job.input);
  const base = sharp(inputPath).resize(job.width, job.height, {
    fit: job.fit || "cover",
    position: job.position,
  });

  if (!(await exists(avifPath))) {
    await base.clone().avif({ quality: 58, effort: 3 }).toFile(avifPath);
  }
  if (!(await exists(webpPath))) {
    await base.clone().webp({ quality: 80, effort: 4 }).toFile(webpPath);
  }

  console.log(`optimized ${job.name}`);
}

// Responsive hero image variants — width-only, no cropping.
for (const width of [1280, 960, 640]) {
  const avifPath = path.join(outputDir, `hero-${width}.avif`);
  const webpPath = path.join(outputDir, `hero-${width}.webp`);
  if ((await exists(avifPath)) && (await exists(webpPath))) continue;

  const img = sharp(path.join(sourceDir, "Kigali-City.webp")).resize(width, undefined, {
    fit: "inside",
  });

  if (!(await exists(avifPath))) {
    await img.clone().avif({ quality: 56, effort: 3 }).toFile(avifPath);
  }
  if (!(await exists(webpPath))) {
    await img.clone().webp({ quality: 78, effort: 4 }).toFile(webpPath);
  }
  console.log(`optimized hero-${width}`);
}

console.log("Image optimization complete.");
