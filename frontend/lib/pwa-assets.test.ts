import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const publicDir = fileURLToPath(new URL("../public", import.meta.url));
const manifest = JSON.parse(
  readFileSync(`${publicDir}/manifest.webmanifest`, "utf8"),
) as {
  name: string;
  short_name: string;
  start_url: string;
  scope: string;
  display: string;
  background_color: string;
  theme_color: string;
  icons: Array<{ src: string; sizes: string; type: string; purpose?: string }>;
  shortcuts: Array<{ url: string }>;
};

function exists(path: string): boolean {
  return existsSync(`${publicDir}${path}`);
}

describe("PWA manifest", () => {
  it("declares an installable standalone app", () => {
    expect(manifest.name).toBe("Business OS");
    expect(manifest.short_name).toBe("Business OS");
    expect(manifest.start_url).toBe("/dashboard");
    expect(manifest.scope).toBe("/");
    expect(manifest.display).toBe("standalone");
    expect(manifest.background_color).toBe("#f7f9f6");
    expect(manifest.theme_color).toBe("#16794c");
  });

  it("ships the icons and shortcut targets it references", () => {
    const sizes = new Set(manifest.icons.map((icon) => icon.sizes));
    expect(sizes.has("192x192")).toBe(true);
    expect(sizes.has("512x512")).toBe(true);
    expect(
      manifest.icons.some(
        (icon) => icon.sizes === "512x512" && icon.purpose === "maskable",
      ),
    ).toBe(true);
    expect(
      manifest.icons.some((icon) => icon.type === "image/svg+xml"),
    ).toBe(true);

    for (const icon of manifest.icons) {
      expect(exists(icon.src), icon.src).toBe(true);
    }
    for (const shortcut of manifest.shortcuts) {
      expect(shortcut.url.startsWith("/dashboard")).toBe(true);
    }
  });
});

describe("PWA offline assets", () => {
  it("ships a self-contained offline shell", () => {
    const html = readFileSync(`${publicDir}/offline.html`, "utf8");
    expect(html).toContain("You are offline");
    expect(html).toContain("Offline mode is read-only");
    expect(html).toContain("window.location.reload()");
    expect(html).not.toMatch(/<script[^>]+src=/);
    expect(html).not.toMatch(/<link[^>]+stylesheet/);
  });

  it("ships an apple touch icon", () => {
    expect(exists("/icons/apple-touch-icon.png")).toBe(true);
  });
});
