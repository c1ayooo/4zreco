import { assetHoneypot, honeypotClearable, honeypotTier } from "./asset-honeypot.ts";
import assert from "node:assert/strict";
import test from "node:test";

const assessment = (overrides = {}) => ({
  risk_level: "high",
  confidence: 0.8,
  signals: [{ id: "honeypot_product", title: "蜜罐产品指纹", level: "high", weight: 0.8, evidence: "cowrie" }],
  recommended_action: "pause",
  reason: "possible honeypot: honeypot_product(cowrie)",
  policy_version: "target-v1",
  observed_at: "2026-12-23T00:00:00Z",
  ...overrides,
});

test("assetHoneypot 读 extra.honeypot，形状不对时当没有", () => {
  assert.equal(assetHoneypot({}), null);
  assert.equal(assetHoneypot({ extra: {} }), null);
  assert.equal(assetHoneypot({ extra: { honeypot: "dirty" } }), null);
  assert.equal(assetHoneypot({ extra: { honeypot: 42 } }), null);
  assert.equal(assetHoneypot({ extra: { honeypot: { risk_level: "high" } } }), null); // 缺 reason
  const hp = assessment();
  assert.deepEqual(assetHoneypot({ extra: { honeypot: hp } }), hp);
});

test("honeypotTier 三档归并：critical 并入 high，info/未知归 low", () => {
  assert.equal(honeypotTier("critical"), "high");
  assert.equal(honeypotTier("high"), "high");
  assert.equal(honeypotTier("medium"), "medium");
  assert.equal(honeypotTier("low"), "low");
  assert.equal(honeypotTier("info"), "low");
  assert.equal(honeypotTier(""), "low");
});

test("honeypotClearable 只有 high 档可清除", () => {
  assert.equal(honeypotClearable(assessment({ risk_level: "high" })), true);
  assert.equal(honeypotClearable(assessment({ risk_level: "critical" })), true);
  assert.equal(honeypotClearable(assessment({ risk_level: "medium" })), false);
  assert.equal(honeypotClearable(assessment({ risk_level: "low" })), false);
  assert.equal(honeypotClearable(null), false);
});
