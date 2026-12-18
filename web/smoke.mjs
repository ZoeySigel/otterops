import { chromium } from "playwright";
import assert from "node:assert/strict";
const browser = await chromium.launch({
  channel: process.env.CHROME_CHANNEL || "chrome",
  headless: true,
});
try {
  const page = await browser.newPage({
    viewport: { width: 1440, height: 940 },
  });
  page.setDefaultTimeout(10000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto("http://127.0.0.1:8790");
  await page.getByText("收藏写入延迟").waitFor();
  await page.waitForSelector(".graph svg");
  await page.screenshot({ path: "../.runtime/desktop.png", fullPage: true });
  await page.getByRole("button", { name: "运行调查" }).click();
  await page.getByText("重新调查").waitFor();
  await page.locator("summary").first().click();
  assert((await page.locator(".answer").innerText()).length > 20);
  await page.getByText("查看恢复与对账").click();
  await page.getByText("恢复核验", { exact: false }).waitFor();
  for (const button of await page.locator("nav button").all())
    await button.click();
  await page.getByText("Compose 故障实验").waitFor();
  assert(page.url().endsWith("#benchmark"));
  await page.reload();
  await page.locator(".sideBySide").waitFor();
  assert.equal(await page.getByLabel("评测案例").locator("option").count(), 80);
  await page.getByLabel("结论筛选").selectOption("miss");
  assert.equal(await page.getByLabel("评测案例").inputValue(), "OO-043");
  await page.getByText(/未用本地规则补分/).waitFor();
  await page.getByLabel("结论筛选").selectOption("all");
  await page.getByLabel("评测案例").selectOption("OO-004");
  await page.screenshot({ path: "../.runtime/compare.png" });
  const csv = page.waitForEvent("download");
  await page.getByText("导出 CSV").click();
  assert.equal((await csv).suggestedFilename(), "otterbench-pairs.csv");
  await page.getByLabel("结论筛选").selectOption("diff");
  assert((await page.locator(".sideBySide article").count()) === 2);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.waitForTimeout(250);
  assert(await page.evaluate(() => document.body.scrollWidth <= innerWidth));
  await page.screenshot({ path: "../.runtime/compare-mobile.png" });
  await page.getByText("打开时间线").click();
  await page.locator(".cause h2").waitFor();
  assert.equal(await page.locator("header select").inputValue(), "OO-004");
  await page.locator("header select").selectOption("HA-002");
  await page.locator(".cause h2").getByText("Publisher").waitFor();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.waitForTimeout(300);
  await page.screenshot({ path: "../.runtime/mobile.png", fullPage: true });
  assert(await page.evaluate(() => document.body.scrollWidth <= innerWidth));
  assert.deepEqual(errors, []);
  console.log("UI, navigation, SSE, evidence, recovery, mobile layout passed.");
} finally {
  await browser.close();
}
