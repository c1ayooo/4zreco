import test from "node:test";
import assert from "node:assert/strict";

import { sameOriginImageSrc } from "./markdown-image.ts";

const origin = "https://panel.example.com";

test("同源 /api 图片放行，点段被解析掉", () => {
  assert.equal(sameOriginImageSrc("/api/artifacts/1", origin), "/api/artifacts/1");
  assert.equal(sameOriginImageSrc("/api/a/../b", origin), "/api/b");
  assert.equal(sameOriginImageSrc(origin + "/uploads/x.png", origin), "/uploads/x.png");
});

test("外源、带凭据、编码绕过、非受控路径一律拒绝", () => {
  assert.equal(sameOriginImageSrc("https://attacker.example/?d=secret", origin), undefined);
  assert.equal(sameOriginImageSrc("https://user:pass@panel.example.com/api/x", origin), undefined);
  assert.equal(sameOriginImageSrc("/api/%2f..%2fetc", origin), undefined);
  assert.equal(sameOriginImageSrc("/static/beacon.png", origin), undefined);
  assert.equal(sameOriginImageSrc("\\\\host/api/x", origin), undefined);
  assert.equal(sameOriginImageSrc(undefined, origin), undefined);
});
