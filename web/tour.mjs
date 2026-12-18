// Capture the running console, with a separate subtitle band for the walkthrough.
import { chromium } from "playwright";
import { mkdirSync, writeFileSync } from "node:fs";
const browser = await chromium.launch({
  channel: process.env.CHROME_CHANNEL || "chrome",
});
try {
  const page = await browser.newPage({
    viewport: { width: 1440, height: 960 },
    locale: "zh-CN",
  });
  page.setDefaultTimeout(8000);
  await page.goto("http://127.0.0.1:8790");
  await page.locator(".graph svg").waitFor();
  const dir = "../.runtime/tour";
  mkdirSync(dir, { recursive: true });
  let frame = 0,
    files = ["ffconcat version 1.0"];
  async function shot(text, duration = 10) {
    await page.evaluate((str) => {
      let el = document.querySelector("#caption");
      if (!el) {
        el = document.body.appendChild(document.createElement("div"));
        el.id = "caption";
        el.style.cssText =
          "position:fixed;z-index:500;bottom:0;left:0;right:0;padding:21px 48px;background:#192d42;border-top:2px solid #60cebc;font:500 23px Microsoft YaHei;color:white;text-align:center";
      }
      el.textContent = str;
    }, text);
    await page.waitForTimeout(160);
    const file = "frame" + ++frame + ".png";
    await page.screenshot({ path: dir + "/" + file });
    files.push("file " + file, "duration " + duration);
  }
  const pick = async (id) => {
    await page.locator("header select").selectOption(id);
    await page.evaluate(() => scrollTo(0, 0));
  };
  const seek = async (t) =>
    page.locator("[type=range]").evaluate((el, t) => {
      Object.getOwnPropertyDescriptor(
        HTMLInputElement.prototype,
        "value",
      ).set.call(el, t);
      el.dispatchEvent(new Event("input", { bubbles: true }));
    }, String(t));
  const nav = async (name) =>
    page.locator("nav").getByText(name, { exact: true }).click();
  const run = async () => {
    await page.getByText("运行调查", { exact: true }).click();
    await page.getByText("重新调查", { exact: true }).waitFor();
  };
  await shot("OtterOps  /  HTTP 成功率 100%，为什么收藏还没写进业务表？");
  await seek(48);
  await shot(
    "先看正常窗口。API 接收请求，投递器把持久化的意图发到队列，Worker 再提交业务状态。",
  );
  for (let i = 0; i < 32; i++) {
    await seek(56 + i * 2);
    await shot(
      i < 16
        ? "停掉 Worker，HTTP 仍然成功，消费者归零，橙色曲线开始上升。"
        : "Worker 重启后，积压短暂冲高。等到消费追上来，队列才恢复正常。",
      0.625,
    );
  }
  await seek(80);
  await shot("回到第 80 秒。300 条消息在等待，只有 2 条尚未投递，先查消费者。");
  await run();
  await page
    .locator("summary")
    .getByText("inspect_queue", { exact: true })
    .click();
  await shot(
    "离线调查会列出实际读取的证据。展开 inspect_queue，核对消费者和未确认消息。",
  );
  await nav("恢复中心");
  await shot(
    "重启不等于恢复。要逐条检查消费回执、最终业务状态和视频收藏计数。",
  );
  await pick("HA-002");
  await shot(
    "第二起事故也出现收藏延迟，但这次队列为空，未投递的 Outbox 记录持续增加。",
  );
  await seek(88);
  await shot(
    "两次故障的用户症状相似，积压位置却不同。第二次应优先排查 Publisher。",
  );
  await pick("LAB-11adf6ab");
  await shot(
    "换到本机 Compose 实验。Toxiproxy 增加 Redis 时延，独立探针直接测量响应变化。",
  );
  await pick("LAB-55d4ff9e");
  await shot(
    "断开 RabbitMQ 连接后，API 与 Worker 同时受影响。依赖握手失败提供了额外证据。",
  );
  await run();
  await page
    .locator("summary")
    .getByText("query_prometheus", { exact: true })
    .click();
  await shot(
    "从已归档的 Prometheus 快照核对各实例的可用状态。这里没有传入故障标签。",
  );
  await page.locator("summary").getByText("get_trace", { exact: true }).click();
  await shot(
    "追踪记录只保留截止时刻前完成的阶段。缺失的阶段需要结合队列和日志继续核实。",
  );
  await pick("K8S-1266");
  await shot(
    "单节点 k3d 实验中，错误版本能够启动，却不消费消息。没有采集的指标显示为横线。",
  );
  await nav("恢复中心");
  await shot(
    "测试审批绑定 Worker 的资源版本。回滚后再次查询回执、收藏状态和视频计数。",
  );
  await nav("知识库");
  await shot(
    "对应的运维手册记录了检查步骤和恢复条件。配置模型后，可通过只读工具检索。",
  );
  await nav("故障实验室");
  await page.locator(".sideBySide").waitFor();
  await page.getByLabel("评测案例").selectOption("OO-004");
  await shot(
    "新采集 60 个故障和 20 个正常对照。C、D 使用相同模型与修复前观测，D 额外使用拓扑、排序和手册。",
  );
  await page.getByLabel("结论筛选").selectOption("diff");
  await page
    .locator(".pairNav")
    .evaluate((el) => el.scrollIntoView({ block: "center" }));
  await shot(
    "OO-004 中，HTTP 依然成功。C 组认定服务正常，D 组识别到 API 副本降级。两份回答都来自真实调用。",
  );
  await page.getByText("打开时间线").click();
  await shot(
    "回到原始观测核对副本数。比较 D 和本地 B 组，才能判断加入模型是否提高了命中率。",
  );
  await nav("故障实验室");
  await page.getByLabel("结论筛选").selectOption("miss");
  await page
    .locator(".pairNav")
    .evaluate((el) => el.scrollIntoView({ block: "center" }));
  await shot(
    "OO-043 的 D 组输出未通过校验。保留用量并计错，避免把规则兜底的结果算成模型命中。",
  );
  await page.evaluate(() => scrollTo(0, 0));
  await shot(
    "D 比 C 多命中 21 轮，比 B 少命中 1 轮。这个实验支持用本地检测定位，模型辅助解释。",
  );
  await pick("HA-001");
  await shot("从接口成功到业务完成，OtterOps 让每一步都可以回放、检查和复核。");
  files.push("file frame" + frame + ".png");
  writeFileSync(dir + "/list.txt", files.join("\n"));
} finally {
  await browser.close();
}
