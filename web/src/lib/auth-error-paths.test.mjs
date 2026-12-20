import test from "node:test";
import assert from "node:assert/strict";

import { shouldLogoutOn401 } from "./auth-error-paths.ts";

test("登录与登录阶段 TOTP 的 401 不登出", () => {
  assert.equal(shouldLogoutOn401("/auth/login"), false);
  assert.equal(shouldLogoutOn401("/auth/mfa/verify"), false);
});

test("其余路径的 401 仍按会话失效登出", () => {
  assert.equal(shouldLogoutOn401("/tasks"), true);
  assert.equal(shouldLogoutOn401("/auth/change-password"), true);
  assert.equal(shouldLogoutOn401(""), true);
});
