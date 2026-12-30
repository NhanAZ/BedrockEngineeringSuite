import { test, expect } from "@playwright/test";
import { resolve, basename } from "node:path";
import { readdirSync } from "node:fs";
const dist = resolve(import.meta.dirname, "../../../../desktop/dist");
const assetNames = new Set(readdirSync(resolve(dist, "assets")));
const base = "http://127.0.0.1:4178";
async function setup(page, extraCaptures = 0) {
  const errors = [];
  page.on("pageerror", (err) => errors.push(err.message));
  page.on("console", (m) => {
    if (m.type() === "error") errors.push(m.text() + " " + m.location().url);
  });
  await page.route(base + "/**", async (route) => {
    const url = new URL(route.request().url());
    if (url.pathname.startsWith("/api/")) {
      const res = await route.fetch({ url: base + "/playwright-test" + url.pathname + url.search });
      return route.fulfill({ response: res });
    }
    if (url.pathname === "/") return route.fulfill({ path: resolve(dist, "index.html") });
    if (assetNames.has(basename(url.pathname)))
      return route.fulfill({ path: resolve(dist, "assets", basename(url.pathname)) });
    return route.abort();
  });
  await page.addInitScript((extraCaptures) => {
    window.runs = [];
    window.mapCalls = [];
    let max = false;
    window.actions = [];
    window.runtime = {
      WindowSetSize: (w, h) => (window.bounds = [w, h]),
      WindowCenter: () => {},
      WindowIsMaximised: async () => max,
      WindowToggleMaximise: () => {
        max = !max;
        window.actions.push("toggle");
        window.dispatchEvent(new Event("resize"));
      },
      WindowMinimise: () => window.actions.push("min"),
      Quit: () => window.actions.push("quit"),
    };
    let job = { Running: false };
    const bundled = {
      ID: "stable-1.26.71", GameVersion: "1.26.71", Channel: "stable", Protocol: 2259,
      Support: "supported", RuntimeID: "bundled", Installed: true, Bundled: true,
    };
    const older = {
      ID: "stable-1.26.50", GameVersion: "1.26.50", Channel: "stable", Protocol: 2193,
      Support: "supported", RuntimeID: "suite-2193", Installed: false, Bundled: false,
    };
    let installed = false;
    let active = older.RuntimeID;
    let previous = "";
    let updated = false;
    let bds = {
      builds: [
        { id: "1.26.71.1-stable-windows", build: { version: "1.26.71.1", channel: "stable", platform: "windows" }, sha256: "a".repeat(64) },
      ],
      instances: [],
    };
    const next = { ...older, RuntimeID: "suite-2193-next" };
    window.go = {
      main: {
        Desktop: {
          Setup: async () => ({
            Version: "1.26.70",
            Protocol: 2259,
            Library: "C:\\Sessions",
            Proxy: "C:\\Tools\\bedrock-engineering-suite.exe",
          }),
          Sessions: async () => ({
            Sessions: [
              {
                Name: "playwright-synthetic",
                Events: 2,
                Bytes: 6,
                Path: "C:\\Sessions\\sample",
                Status: "closed",
                Target: "",
                Started: "2026-12-15T00:26:38Z",
              },
              ...Array.from({ length: extraCaptures }, (_, i) => ({
                Name: `session-${i}-${"long".repeat(25)}`, Path: `C:\\Sessions\\sample-${i}`,
                Status: "closed", Events: 2, Bytes: 6, Target: "", Started: "2026-12-15T00:26:38Z",
              })),
            ],
            Skipped: 0,
          }),
          Accounts: async () => [],
          BedrockProfiles: async () => ({
            Profiles: installed ? [bundled, { ...older, RuntimeID: active, Installed: true }] : [bundled],
            Runtimes: installed ? [older.RuntimeID, ...(updated ? [next.RuntimeID] : [])].map((id) => ({
              ID: id, SourceRevision: "a".repeat(40),
              Profiles: [{ ID: older.ID, Active: id === active, Previous: id === previous, Selectable: true }],
            })) : [],
            CanDownload: true, Warning: "",
          }),
          InspectBedrockManifest: async (address) => [address.endsWith("/runtime.json") ? older : next],
          InstallBedrockProfile: async () => { installed = true; },
          UpdateBedrockProfile: async (address) => {
            if (address.endsWith("/fail")) throw new Error("Runtime signature verification failed");
            updated = true;
            previous = active;
            active = next.RuntimeID;
          },
          ActivateBedrockRuntime: async (_profile, id) => { previous = active; active = id; },
          RollbackBedrockProfile: async () => { [active, previous] = [previous, active]; },
          RemoveBedrockRuntime: async (id) => {
            if (id === active) throw new Error("Activate another build before removal");
            updated = false;
            if (previous === id) previous = "";
          },
          BDSOpen: async () => structuredClone(bds),
          BDSList: async () => structuredClone(bds),
          BDSCreate: async (build, name) => {
            if (build !== bds.builds[0].id || bds.instances.some((i) => i.instance.name === name))
              throw new Error("invalid instance");
            bds.instances.push({ instance: { name, build: bds.builds[0].build, ipv4_port: 19132, ipv6_port: 19133 }, state: "stopped" });
            return structuredClone(bds);
          },
          BDSStart: async (name) => {
            bds.instances.find((i) => i.instance.name === name).state = "running";
            return structuredClone(bds);
          },
          BDSStop: async (name) => {
            bds.instances.find((i) => i.instance.name === name).state = "stopped";
            return structuredClone(bds);
          },
          BDSReadLog: async () => ({ tail: "Server started.", truncated: false }),
          Status: async () => job,
          Start: async (q) => {
            window.runs.push(q);
            job = { Running: false, Command: q.Command, Log: "Done", Started: 1, Finished: 2 };
          },
          OpenCapture: async () => {},
          CloseCapture: async () => {},
          WorldMap: async (path, dimension, centered, x, z) => {
            window.mapCalls.push({ path, dimension, centered, x, z });
            return {
              world: {
                dimension, dimensions: [0, 1], center: centered ? [x, z] : [0, 0],
                min_chunk: centered ? [x - 4, z - 4] : [-4, -4], window_chunks: 8,
                unknown_pixels: 16383, air_pixels: 0, unresolved_palette_pixels: 1,
                outside_sections: 0, sections: 1, applied: 2, skipped_flows: 0, issues: 0,
                evicted_pixels: window.mapEvictions ? 256 : 0, recent_issues: null,
                section_evictions: window.mapEvictions ? 1 : 0, blob_evictions: 0,
                forgotten_areas: 0, evicted_in_view: window.mapEvictions ? 1 : 0, resident_sections: 1, resident_layers: 1,
                blob_bytes: 0, section_limit: 512, layer_limit: 512, blob_byte_limit: 16777216,
                blob_limit: 1024, marker_limit: 1024,
                image: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=",
              },
              sequence: 12, pending: false, status: "open",
            };
          },
          CloseWorldMap: async () => {},
          Pick: async () => "",
        },
      },
    };
  }, extraCaptures);
  await page.goto(base + "/");
  await expect(page.getByRole("heading", { name: "Start a capture" })).toBeVisible();
  return errors;
}
test("desktop navigation and packet inspector use the same viewer API", async ({ page }) => {
  const errors = await setup(page);
  await page.setViewportSize({ width: 1320, height: 835 });
  if (process.env.BDP_DESKTOP_SCREENSHOT)
    await page.screenshot({ animations: "disabled", path: process.env.BDP_DESKTOP_SCREENSHOT });
  await page.getByRole("button", { name: "View packets" }).click();
  await page.getByRole("row").filter({ hasText: "LevelChunk" }).click();
  await page.getByRole("tab", { name: "Blob Bytes" }).click();
  await expect(page.locator("#hex-view")).toContainText("00 01 02 03");
  await page.getByRole("button", { name: "Back to workspace" }).click();
  await page.getByRole("button", { name: "Switch theme" }).click();
  await expect(page.locator("html")).not.toHaveClass(/dark/);
  if (process.env.BDP_DESKTOP_SCREENSHOT)
    await page.screenshot({ animations: "disabled", path: process.env.BDP_DESKTOP_SCREENSHOT + ".light.png" });
  await page.setViewportSize({ width: 840, height: 610 });
  for (const button of await page.locator("nav button").all()) {
    await button.click();
    await expect(page.locator(".stack")).toBeVisible();
    await expect(page.locator(".caption")).toBeInViewport({ ratio: 1 });
    expect(
      await page.evaluate(
        () => document.querySelector(".content").scrollWidth - document.querySelector(".content").clientWidth,
      ),
    ).toBeLessThanOrEqual(1);
  }
  await page.keyboard.press("Control+k");
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Escape");
  expect(errors).toEqual([]);
});

for (const reducedMotion of ["no-preference", "reduce"]) {
  test(`workspace motion and task output respect ${reducedMotion}`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion });
    await page.addInitScript(() => {
      window.motion = [];
      document.addEventListener("animationstart", (event) => window.motion.push(event.animationName));
    });
    const errors = await setup(page);
    const animated = reducedMotion === "no-preference";
    const motion = () => page.evaluate(() => window.motion);
    if (animated) await expect.poll(motion).toContain("terrain-rise");
    await page.getByRole("button", { name: "Proxy", exact: true }).click();
    await expect(page.getByLabel("Upstream server")).toBeVisible();
    await expect(page.locator(".stack")).toHaveCSS("animation-name", animated ? "workspace-enter" : "none");
    const output = page.getByRole("button", { name: "Task output" });
    const log = page.getByRole("region", { name: "Task output log" });
    await output.focus();
    await page.keyboard.press("Enter");
    await expect(output).toHaveAttribute("aria-expanded", "true");
    await expect(log).toBeVisible();
    if (animated) await expect.poll(motion).toContain("output-open");
    await page.keyboard.press("Enter");
    await expect(output).toHaveAttribute("aria-expanded", "false");
    await expect(page.locator(".jobbody")).toHaveCount(0);
    await expect(output).toBeFocused();
    if (animated) await expect.poll(motion).toContain("output-close");
    else expect(await motion()).not.toContainEqual(expect.stringMatching(/^(terrain-rise|workspace-enter|output-open|output-close)$/));
    // A close followed immediately by a reopen must retain one usable log.
    await output.press("Enter");
    await output.press("Enter");
    await output.press("Enter");
    await expect(log).toBeVisible();
    await page.getByRole("button", { name: "Close output" }).click();
    await expect(page.locator(".jobbody")).toHaveCount(0);
    expect(errors).toEqual([]);
  });
}

test("observed world map follows the selected capture without starting a task", async ({ page }) => {
  const errors = await setup(page);
  await page.getByRole("button", { name: "Observed world map" }).click();
  await expect(page.getByRole("img", { name: "Top-down map of observed terrain" })).toBeVisible();
  await expect(page.getByText("Observed dimensions · 0, 1")).toBeVisible();
  await page.getByRole("button", { name: "East" }).click();
  await expect.poll(() => page.evaluate(() => window.mapCalls.at(-1))).toMatchObject({
    path: "C:\\Sessions\\sample", dimension: 0, centered: true, x: 8, z: 0,
  });
  await page.getByLabel("Dimension ID").fill("1");
  await expect.poll(() => page.evaluate(() => window.mapCalls.at(-1))).toMatchObject({ dimension: 1, centered: false });
  await page.evaluate(() => { window.mapEvictions = true; });
  await page.getByRole("button", { name: "North" }).click();
  await expect(page.getByText(/Live cache evictions · 1 sections/)).toBeVisible();
  await expect(page.getByText(/unresolved network IDs/)).toBeVisible();
  const capture = page.locator("#map-capture");
  await capture.click();
  await page.getByRole("option", { name: "Select a capture" }).click();
  await expect(page.getByRole("img", { name: "Top-down map of observed terrain" })).toHaveCount(0);
  await capture.click();
  await page.getByRole("option", { name: /playwright-synthetic/ }).click();
  await expect(page.getByLabel("Dimension ID")).toHaveValue("0");
  await expect(page.getByRole("img", { name: "Top-down map of observed terrain" })).toBeVisible();
  expect(await page.evaluate(() => window.runs)).toEqual([]);
  expect(errors).toEqual([]);
});

test("runtime updates, rollback and removal preserve the active profile on failure", async ({ page }) => {
  const errors = await setup(page);
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  const address = page.getByLabel("Signed runtime manifest URL");
  await address.fill("https://example.test/runtime.json");
  await page.getByRole("button", { name: "Check signed manifest" }).click();
  await page.getByRole("button", { name: "Verify and install" }).click();
  await page.getByLabel("Bedrock version profile").click();
  await page.getByRole("option", { name: /1\.26\.50/ }).click();
  await address.fill("https://example.test/fail");
  await page.getByRole("button", { name: "Check signed manifest" }).click();
  await page.getByRole("button", { name: "Verify and update" }).click();
  await expect(page.getByRole("alert")).toContainText("signature verification failed");
  await expect(page.locator(".runtime-entry").filter({ hasText: "suite-2193" })).toContainText("active");
  await address.fill("https://example.test/next");
  await page.getByRole("button", { name: "Check signed manifest" }).click();
  await page.getByRole("button", { name: "Verify and update" }).click();
  const old = page.locator(".runtime-entry").filter({ hasText: /^suite-2193Source/ });
  const next = page.locator(".runtime-entry").filter({ hasText: "suite-2193-next" });
  await expect(next).toContainText("active");
  await old.getByRole("button", { name: "Roll back" }).click();
  await expect(old).toContainText("active");
  await next.getByRole("button", { name: "Remove runtime" }).click();
  await next.getByRole("button", { name: "Cancel" }).click();
  await next.getByRole("button", { name: "Remove runtime" }).click();
  await next.getByRole("button", { name: "Confirm removal" }).click();
  await expect(next).toHaveCount(0);
  await expect(page.getByLabel("Bedrock version profile")).toContainText("1.26.50 · stable");
  expect(errors).toEqual([]);
});

test("verified Bedrock profile selection persists and reaches the CLI", async ({ page }) => {
  const errors = await setup(page);
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await page.getByLabel("Signed runtime manifest URL").fill("https://example.test/runtime.json");
  await page.getByRole("button", { name: "Check signed manifest" }).click();
  await expect(page.getByText("1.26.50 · stable · protocol 2193 · supported")).toBeVisible();
  await page.getByRole("button", { name: "Verify and install" }).click();
  await expect(page.getByRole("button", { name: "Installed", exact: true })).toBeDisabled();
  await page.getByLabel("Bedrock version profile").click();
  await page.getByRole("option", { name: /1\.26\.50/ }).click();
  await page.reload();
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  // The mock resets on reload, so an unavailable selection must remain visible.
  await expect(page.getByLabel("Bedrock version profile")).toContainText("Unavailable · stable-1.26.50");
  await page.getByLabel("Bedrock version profile").click();
  await expect(page.getByRole("option", { name: /Unavailable/ })).toBeDisabled();
  await page.keyboard.press("Escape");
  await page.getByLabel("Signed runtime manifest URL").fill("https://example.test/runtime.json");
  await page.getByRole("button", { name: "Check signed manifest" }).click();
  await page.getByRole("button", { name: "Verify and install" }).click();
  await expect(page.getByRole("button", { name: "Installed", exact: true })).toBeDisabled();
  await page.getByRole("button", { name: "Dashboard", exact: true }).click();
  await page.getByRole("button", { name: "Start proxy" }).click();
  await page.getByLabel("Upstream server").fill("127.0.0.1:19149");
  await page.getByRole("button", { name: "Start proxy" }).click();
  await expect.poll(() => page.evaluate(() => window.runs[0]?.BedrockVersion)).toBe("stable-1.26.50");
  await page.getByRole("button", { name: "MCP", exact: true }).click();
  await page.getByLabel("Capture directory", { exact: true }).fill("sample");
  await expect(page.locator(".panel pre")).toContainText("--bedrock-version=stable-1.26.50");
  expect(errors).toEqual([]);
});
test("BDS controls select a build and manage an instance", async ({ page }) => {
  const errors = await setup(page);
  await page.getByRole("button", { name: "BDS instances", exact: true }).click();
  await page.getByLabel("Management root").fill("C:\\BDS");
  await page.getByRole("button", { name: "Open root" }).click();
  await expect(page.getByLabel("Installed build")).toHaveText("1.26.71.1 · stable · windows");
  await page.getByLabel("Installed build").click();
  await page.getByRole("option", { name: /1\.26\.71\.1/ }).click();
  await page.getByLabel("Instance name").fill("local");
  await page.getByRole("button", { name: "Create instance" }).click();
  await expect(page.getByText("local", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Start", exact: true }).click();
  await expect(page.getByText("running", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "View log" }).click();
  await expect(page.getByText("Server started.", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Stop", exact: true }).click();
  await expect(page.getByText("stopped", { exact: true })).toBeVisible();
  await page.setViewportSize({ width: 420, height: 305 });
  await expect(page.locator(".bds-instance .status")).toBeVisible();
  expect(await page.locator(".bds-instance .status").evaluate((el) => el.getClientRects().length)).toBe(1);
  expect(errors).toEqual([]);
});

test("workspace menus fit narrow Windows layouts and return keyboard focus", async ({ page }) => {
  const errors = await setup(page, 50);
  await page.setViewportSize({ width: 420, height: 305 });
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  const profile = page.getByRole("combobox", { name: "Bedrock version profile" });
  const backgrounds = [];
  for (const theme of ["dark", "light"]) {
    await profile.focus();
    await page.keyboard.press("Enter");
    const menu = page.getByRole("listbox");
    await expect(menu).toBeInViewport({ ratio: 1 });
    await expect(menu.getByRole("option", { name: /1\.26\.71/ })).toBeVisible();
    backgrounds.push(await menu.evaluate((el) => getComputedStyle(el).backgroundColor));
    await page.keyboard.press("Escape");
    await expect(profile).toBeFocused();
    if (theme === "dark") await page.getByRole("button", { name: "Switch theme" }).click();
  }
  expect(backgrounds[0]).not.toEqual(backgrounds[1]);
  await profile.click();
  await page.getByRole("option", { name: /1\.26\.71/ }).click();
  await profile.click();
  await page.getByRole("option", { name: "Bundled default" }).click();
  await expect(profile).toHaveText("Bundled default");
  await page.getByRole("button", { name: "Observed world map" }).click();
  const top = await page.locator("header h1").boundingBox();
  const close = await page.getByRole("button", { name: "Close", exact: true }).boundingBox();
  expect(close.y).toBeLessThan(top.y + top.height);
  const capture = page.locator("#map-capture");
  await capture.click();
  await page.keyboard.press("End");
  await expect(page.getByRole("listbox")).toBeInViewport({ ratio: 1 });
  await expect(page.getByRole("option", { name: /session-49-/ })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(capture).toContainText("session-49-");
  expect(await page.locator(".content").evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);
  expect(errors).toEqual([]);
});

test("form options and ordered world overlays preserve arguments", async ({ page }) => {
  const errors = await setup(page);
  await page.getByRole("button", { name: "Start proxy" }).click();
  await expect(page.getByRole("alert")).toContainText("upstream");
  await page.getByLabel("Upstream server").fill("127.0.0.1:19149");
  await page.getByRole("combobox", { name: "Authentication" }).click();
  await page.getByRole("option", { name: "Offline" }).click();
  await page.getByRole("button", { name: "Configure" }).click();
  await page.getByRole("switch", { name: /RakNet/ }).click();
  await page.getByRole("button", { name: "Start proxy" }).click();
  await expect
    .poll(() => page.evaluate(() => window.runs[0]?.Args))
    .toEqual(
      expect.arrayContaining(["--raknet-datagrams=true", "--auth=none", "--upstream=127.0.0.1:19149"]),
    );
  await page.getByRole("button", { name: "World export" }).click();
  await page.getByLabel("Source capture", { exact: true }).fill("C:\\A B");
  await page.getByRole("button", { name: "Export world" }).click();
  await expect(page.getByRole("alert")).toContainText("output");
  await page.getByLabel("Save full output", { exact: true }).fill("C:\\World.mcworld");
  await page.getByLabel("Network NBT palette", { exact: true }).fill("C:\\block.nbt");
  await page.getByLabel("Additional inputs in order", { exact: true }).fill("C:\\Next\nC:\\Last");
  await page.getByRole("button", { name: "Export world" }).click();
  await expect
    .poll(() => page.evaluate(() => window.runs[1]))
    .toEqual({
      Command: "inspect",
      Args: ["--format=mcworld", "--block-palette=C:\\block.nbt", "C:\\A B", "C:\\Next", "C:\\Last"],
      Output: "C:\\World.mcworld",
    });
  expect(errors).toEqual([]);
});

test("window controls stay available in both views and use the bundled logo", async ({ page }) => {
  const errors = await setup(page);
  const button = (name) => page.getByRole("button", { name, exact: true });
  await expect(page.locator(".brand-name span")).toHaveText(["Bedrock", "Engineering Suite"]);
  await expect(page.locator(".brand-name")).toHaveCSS("white-space", "nowrap");
  await expect(page.locator(".brand-name span:last-child")).toHaveCSS("text-transform", "uppercase");
  await expect(page.locator(".brand img")).toHaveAttribute("src", "./assets/original-logo.png", {
    timeout: 2000,
  });
  await expect.poll(() => page.locator(".brand img").evaluate((img) => img.naturalWidth)).toBeGreaterThan(0);
  await button("Maximize").click();
  await button("Restore").click();
  await button("Minimize").click();
  await button("View packets").click();
  await button("Maximize").click();
  await button("Restore").click();
  await button("Close").click();
  expect(await page.evaluate(() => window.actions)).toEqual([
    "toggle",
    "toggle",
    "min",
    "toggle",
    "toggle",
    "quit",
  ]);
  expect(errors).toEqual([]);
});

test("saved servers persist and MCP access modes isolate host arguments", async ({ page }) => {
  const errors = await setup(page);
  const button = (name) => page.getByRole("button", { name, exact: true });
  await button("Servers").click();
  await page.getByLabel("Server name").fill("Disposable");
  await page.getByLabel("Server address").fill("127.0.0.1:19149");
  await button("Add").click();
  await page.reload();
  await button("Servers").click();
  await button("Configure proxy").click();
  await expect(page.getByLabel("Upstream server")).toHaveValue("127.0.0.1:19149");
  await button("MCP").click();
  await button("Start MCP").click();
  await expect(page.getByRole("alert")).toContainText("target");
  await page.getByLabel("Capture directory", { exact: true }).fill("sample");
  await expect(page.locator(".panel pre")).toContainText("--capture=sample");
  await page.getByRole("combobox", { name: "Access mode" }).click();
  await page.getByRole("option", { name: "Simulation" }).click();
  await page.getByLabel("GolemAgent mailbox", { exact: true }).fill("mailbox");
  await expect(page.locator(".panel pre")).toContainText("--data=mailbox");
  await expect(page.locator(".panel pre")).not.toContainText("--capture");
  await button("Start MCP").click();
  await expect.poll(() => page.evaluate(() => window.runs[0]?.Args)).toEqual(["--data=mailbox"]);
  expect(errors).toEqual([]);
});

test("keyboard palette restores focus and exposes accessible names", async ({ page }) => {
  const errors = await setup(page);
  const nav = page.getByRole("navigation", { name: "Workspace tools" });
  const proxy = nav.getByRole("button", { name: "Proxy", exact: true });
  await proxy.focus();
  await page.keyboard.press("Control+k");
  const dialog = page.getByRole("dialog", { name: "Go to a tool" });
  const input = dialog.getByRole("textbox", { name: "Find tool" });
  await expect(input).toBeFocused();
  await input.fill("BDS");
  await page.keyboard.press("Tab");
  await expect(dialog.getByRole("button", { name: "BDS instances" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(proxy).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(nav.getByRole("button", { name: "Proxy", exact: true })).toHaveAttribute("aria-current", "page");
  const finder = page.getByRole("button", { name: "Go to tool" });
  await finder.focus();
  await page.keyboard.press("Enter");
  await expect(input).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(finder).toBeFocused();
  await expect(page.getByRole("button", { name: "Minimize" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Browse for New capture directory" })).toBeVisible();
  expect(errors).toEqual([]);
});

test("navigation contrast and narrow zoom layout remain usable", async ({ page }) => {
  const errors = await setup(page);
  const nav = page.getByRole("navigation", { name: "Workspace tools" });
  for (const theme of ["dark", "light"]) {
    await expect(page.locator("html")).toHaveClass(theme === "dark" ? /dark/ : /^(?!.*dark)/);
    const contrast = await nav.getByRole("button", { name: "Proxy", exact: true }).evaluate((el) => {
      const rgb = (value) => (value.match(/[\d.]+/g) || []).map(Number);
      const luminance = (c) => c.slice(0, 3).map((v) => {
        const s = v / 255;
        return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
      }).reduce((sum, v, i) => sum + v * [0.2126, 0.7152, 0.0722][i], 0);
      const foreground = luminance(rgb(getComputedStyle(el).color));
      let node = el;
      let background = [];
      while (node) {
        background = rgb(getComputedStyle(node).backgroundColor);
        if (background.length === 3 || background[3] === 1) break;
        node = node.parentElement;
      }
      const bg = luminance(background);
      return (Math.max(foreground, bg) + 0.05) / (Math.min(foreground, bg) + 0.05);
    });
    expect(contrast).toBeGreaterThanOrEqual(4.5);
    await page.getByRole("button", { name: "Switch theme" }).click();
  }
  await page.setViewportSize({ width: 420, height: 305 });
  await nav.getByRole("button", { name: "Proxy", exact: true }).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByLabel("Upstream server")).toBeVisible();
  await expect(page.getByRole("button", { name: "Close", exact: true })).toBeInViewport();
  expect(await page.locator(".content").evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);
  expect(errors).toEqual([]);
});
