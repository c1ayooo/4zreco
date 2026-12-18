// @ts-nocheck
/*
 * FORGE 星核的零件点云与形状定义。
 *
 * 逐字取自 web/public/agent-display/index.html（主题 06 · FORGE）第 2–5 节：
 * 数学工具、六种零件的采样器、演示工单与 makeForm。许可证见
 * web/public/agent-display/ZRCIN-NOTICE.md（PolyForm Noncommercial 1.0.0，
 * Required Notice: Copyright (c) 2026 赛博老爸）。
 *
 * 这里只做模块化：去掉 DOM/动画耦合，导出 JOBS、FORM_DEFS 与 FORMS。
 */

var JOBS = [
  { id: "JOB-0427", title: "智能客服机器人上线", form: "humanoid", formName: "HUMANOID 人形机器人", short: "HUMANOID",
    parts: [
      { n: "头部", en: "HEAD", task: "意图识别模型", ag: "research" },
      { n: "躯干", en: "TORSO", task: "知识库搭建", ag: "data_ops" },
      { n: "动力核心", en: "CORE", task: "多模型调度", ag: "code_smith" },
      { n: "左臂", en: "L-ARM", task: "工单系统对接", ag: "code_smith" },
      { n: "右臂", en: "R-ARM", task: "多渠道接入", ag: "builder" },
      { n: "腿部", en: "LEGS", task: "部署与扩容", ag: "deploy" },
      { n: "电池背包", en: "BATTERY", task: "话术与人设", ag: "designer" }
    ] },
  { id: "JOB-0428", title: "招投标资料自动生成", form: "engine", formName: "RAPTOR-CLASS 推进单元", short: "RAPTOR-CLASS",
    parts: [
      { n: "喷管", en: "NOZZLE", task: "标书排版输出", ag: "designer" },
      { n: "燃烧室", en: "CHAMBER", task: "甲方要求解析", ag: "research" },
      { n: "喷注器", en: "INJECTOR", task: "招标信息抓取", ag: "scout" },
      { n: "氧涡轮泵", en: "LOX PUMP", task: "资质文件核验", ag: "review" },
      { n: "甲烷涡轮泵", en: "CH4 PUMP", task: "历史标书检索", ag: "data_ops" },
      { n: "预燃室", en: "PREBURNER", task: "技术方案撰写", ag: "builder" },
      { n: "管路", en: "PLUMBING", task: "系统接口联调", ag: "code_smith" },
      { n: "万向节", en: "GIMBAL", task: "统一投递", ag: "deploy" }
    ] },
  { id: "JOB-0429", title: "短视频生产线提速", form: "line", formName: "ASSEMBLY LINE 工业产线", short: "ASSEMBLY LINE",
    parts: [
      { n: "上料站", en: "LOADING", task: "选题入库", ag: "research" },
      { n: "加工站", en: "MACHINING", task: "脚本生成", ag: "builder" },
      { n: "检测站", en: "INSPECTION", task: "素材质检", ag: "review" },
      { n: "装配站", en: "ASSEMBLY", task: "剪辑合成", ag: "designer" },
      { n: "质检站", en: "QC GATE", task: "内容审核", ag: "review" },
      { n: "包装站", en: "PACKING", task: "封面与标题", ag: "designer" },
      { n: "输送线", en: "CONVEYOR", task: "多平台分发", ag: "deploy" }
    ] },
  { id: "JOB-0430", title: "智慧园区建设工程", form: "city", formName: "SITE PLAN 园区工程投影", short: "SITE PLAN",
    parts: [
      { n: "场地基座", en: "DATUM", task: "地块勘测放线", ag: "data_ops" },
      { n: "主干路网", en: "ARTERIAL", task: "主干道施工", ag: "builder" },
      { n: "支路管网", en: "GRID", task: "地下管网铺设", ag: "code_smith" },
      { n: "东区楼宇", en: "BLOCK-E", task: "东区主体施工", ag: "builder" },
      { n: "西区楼宇", en: "BLOCK-W", task: "西区主体施工", ag: "designer" },
      { n: "通行路线", en: "ROUTE", task: "交通组织方案", ag: "research" },
      { n: "配套节点", en: "POI", task: "配套设施点位", ag: "scout" }
    ] },
  { id: "JOB-0431", title: "企业知识库迁移", form: "gear", formName: "PLANETARY 行星减速器", short: "PLANETARY",
    parts: [
      { n: "太阳轮", en: "SUN GEAR", task: "检索主轴", ag: "research" },
      { n: "行星轮组", en: "PLANETS", task: "三部门同步", ag: "data_ops" },
      { n: "内齿圈", en: "RING GEAR", task: "权限校验", ag: "review" },
      { n: "行星架", en: "CARRIER", task: "文档模板", ag: "designer" },
      { n: "输出轴", en: "OUTPUT", task: "问答接口", ag: "code_smith" },
      { n: "壳体", en: "HOUSING", task: "归档整理", ag: "builder" }
    ] },
  { id: "JOB-0432", title: "合同审查自动化", form: "arm", formName: "6-AXIS 机械臂", short: "6-AXIS ARM",
    parts: [
      { n: "底座", en: "BASE", task: "合同接入", ag: "scout" },
      { n: "肩关节", en: "SHOULDER", task: "条款识别", ag: "research" },
      { n: "大臂", en: "UPPER ARM", task: "法规检索", ag: "research" },
      { n: "肘关节", en: "ELBOW", task: "风险标注", ag: "review" },
      { n: "小臂", en: "FOREARM", task: "修订建议", ag: "builder" },
      { n: "腕部", en: "WRIST", task: "格式校对", ag: "designer" },
      { n: "夹爪", en: "GRIPPER", task: "归档签发", ag: "deploy" }
    ] }
];

function mulberry32(a) { return function () { a |= 0; a = a + 0x6D2B79F5 | 0; var t = Math.imul(a ^ a >>> 15, 1 | a); t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296; }; }
var TAU = Math.PI * 2;
var R = mulberry32(1);
function add(a, b) { return [a[0] + b[0], a[1] + b[1], a[2] + b[2]]; }
function sub(a, b) { return [a[0] - b[0], a[1] - b[1], a[2] - b[2]]; }
function scl(a, s) { return [a[0] * s, a[1] * s, a[2] * s]; }
function cross(a, b) { return [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]]; }
function vlen(a) { return Math.sqrt(a[0] * a[0] + a[1] * a[1] + a[2] * a[2]); }
function norm(a) { var l = vlen(a) || 1; return [a[0] / l, a[1] / l, a[2] / l]; }
function lerp3(a, b, t) { return [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t]; }
function clamp(x, a, b) { return x < a ? a : (x > b ? b : x); }
function ease(t) { t = clamp(t, 0, 1); return t * t * (3 - 2 * t); }
function easeIO(t) { t = clamp(t, 0, 1); return t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2; }
function mRotX(a) { var c = Math.cos(a), s = Math.sin(a); return [1, 0, 0, 0, c, s, 0, -s, c]; }
function mRotY(a) { var c = Math.cos(a), s = Math.sin(a); return [c, 0, -s, 0, 1, 0, s, 0, c]; }
function mMul(a, b) {
  var o = [0, 0, 0, 0, 0, 0, 0, 0, 0];
  for (var col = 0; col < 3; col++) for (var row = 0; row < 3; row++)
    o[col * 3 + row] = a[row] * b[col * 3] + a[3 + row] * b[col * 3 + 1] + a[6 + row] * b[col * 3 + 2];
  return o;
}
function mApply(m, v) { return [m[0] * v[0] + m[3] * v[1] + m[6] * v[2], m[1] * v[0] + m[4] * v[1] + m[7] * v[2], m[2] * v[0] + m[5] * v[1] + m[8] * v[2]]; }
function bsearch(cum, y) { var lo = 0, hi = cum.length - 1; while (lo < hi) { var m = (lo + hi) >> 1; if (cum[m] < y) lo = m + 1; else hi = m; } return lo; }

/* =====================================================================
   3. 零件采样器：每个函数返回一个「随机取点」闭包，点落在线框上
   ===================================================================== */
function frameOf(axis) {
  var w = norm(axis);
  var ref = Math.abs(w[1]) < 0.92 ? [0, 1, 0] : [1, 0, 0];
  var u = norm(cross(ref, w)), v = cross(w, u);
  return [u, v, w];
}
function at(c, F, x, y, h) {
  return [c[0] + F[0][0] * x + F[1][0] * y + F[2][0] * h,
          c[1] + F[0][1] * x + F[1][1] * y + F[2][1] * h,
          c[2] + F[0][2] * x + F[1][2] * y + F[2][2] * h];
}
function sRing(c, axis, r) { var F = frameOf(axis); return function () { var a = R() * TAU; return at(c, F, Math.cos(a) * r, Math.sin(a) * r, 0); }; }
function sCyl(c, axis, r, h, rings, mers) {
  var F = frameOf(axis), rl = rings * TAU * r, ml = mers * h, pr = rl / (rl + ml);
  return function () {
    var a, hh;
    if (R() < pr) { var k = Math.floor(R() * rings); hh = rings > 1 ? (-h / 2 + h * k / (rings - 1)) : 0; a = R() * TAU; }
    else { a = Math.floor(R() * mers) / mers * TAU; hh = (R() - 0.5) * h; }
    return at(c, F, Math.cos(a) * r, Math.sin(a) * r, hh);
  };
}
function sLathe(c, axis, prof, mers) {
  var F = frameOf(axis), ringCum = [], tot = 0, segCum = [], L = 0, i;
  for (i = 0; i < prof.length; i++) { tot += TAU * prof[i][1]; ringCum.push(tot); }
  for (i = 1; i < prof.length; i++) { L += Math.sqrt(Math.pow(prof[i][0] - prof[i - 1][0], 2) + Math.pow(prof[i][1] - prof[i - 1][1], 2)); segCum.push(L); }
  var pr = tot / (tot + L * mers);
  return function () {
    var a, h, r;
    if (R() < pr) { var j = bsearch(ringCum, R() * tot); h = prof[j][0]; r = prof[j][1]; a = R() * TAU; }
    else {
      a = Math.floor(R() * mers) / mers * TAU;
      var y = R() * L, k = bsearch(segCum, y), s0 = k ? segCum[k - 1] : 0, f = (y - s0) / ((segCum[k] - s0) || 1);
      h = prof[k][0] + (prof[k + 1][0] - prof[k][0]) * f; r = prof[k][1] + (prof[k + 1][1] - prof[k][1]) * f;
    }
    return at(c, F, Math.cos(a) * r, Math.sin(a) * r, h);
  };
}
function sSegs(segs) {
  var cum = [], L = 0;
  for (var i = 0; i < segs.length; i++) { L += vlen(sub(segs[i][1], segs[i][0])); cum.push(L); }
  return function () {
    var y = R() * L, k = bsearch(cum, y), s0 = k ? cum[k - 1] : 0, f = (y - s0) / ((cum[k] - s0) || 1);
    return lerp3(segs[k][0], segs[k][1], f);
  };
}
function polySegs(pts) { var s = []; for (var i = 1; i < pts.length; i++) s.push([pts[i - 1], pts[i]]); return s; }
function sTube(pts, r, lines) {
  var cum = [], L = 0, fr = [];
  for (var i = 1; i < pts.length; i++) { var d = sub(pts[i], pts[i - 1]); L += vlen(d); cum.push(L); fr.push(frameOf(d)); }
  return function () {
    var y = R() * L, k = bsearch(cum, y), s0 = k ? cum[k - 1] : 0, f = (y - s0) / ((cum[k] - s0) || 1);
    var p = lerp3(pts[k], pts[k + 1], f), a = Math.floor(R() * lines) / lines * TAU + 0.4;
    return at(p, fr[k], Math.cos(a) * r, Math.sin(a) * r, 0);
  };
}
function sDisk(c, axis, r, rings, spokes) {
  var F = frameOf(axis), rl = 0, i;
  for (i = 1; i <= rings; i++) rl += TAU * r * i / rings;
  var sl = spokes * r * 0.85, pr = rl / (rl + sl);
  return function () {
    var a;
    if (R() < pr || !spokes) { var k = 1 + Math.floor(R() * rings); a = R() * TAU; var rr = r * k / rings; return at(c, F, Math.cos(a) * rr, Math.sin(a) * rr, 0); }
    a = Math.floor(R() * spokes) / spokes * TAU; var q = r * (0.15 + 0.85 * R());
    return at(c, F, Math.cos(a) * q, Math.sin(a) * q, 0);
  };
}
function sGear(c, axis, Rr, teeth, depth, thick, internal, hub, spokes) {
  var F = frameOf(axis);
  return function () {
    var q = R(), face = (R() < 0.5 ? -1 : 1) * thick / 2, a, r;
    if (q < 0.6) {
      a = R() * TAU;
      var tv = clamp(Math.sin(teeth * a) * 2.4, -1, 1) * 0.5 + 0.5;
      r = internal ? (Rr - depth * tv) : (Rr + depth * tv);
      return at(c, F, Math.cos(a) * r, Math.sin(a) * r, face);
    }
    if (q < 0.72) {
      a = (Math.floor(R() * teeth) + 0.25) / teeth * TAU; r = internal ? Rr - depth : Rr + depth;
      return at(c, F, Math.cos(a) * r, Math.sin(a) * r, (R() - 0.5) * thick);
    }
    if (q < 0.86 || !spokes) {
      a = R() * TAU; r = internal ? Rr + depth * 2.2 : hub;
      return at(c, F, Math.cos(a) * r, Math.sin(a) * r, face);
    }
    a = Math.floor(R() * spokes) / spokes * TAU; r = hub + (Rr - depth - hub) * R() * 0.94;
    return at(c, F, Math.cos(a) * r, Math.sin(a) * r, face * 0.5);
  };
}
function sBoxSegs(cx, cy, cz, sx, sy, sz) {
  var x0 = cx - sx / 2, x1 = cx + sx / 2, z0 = cz - sz / 2, z1 = cz + sz / 2, y0 = cy, y1 = cy + sy;
  var c = [[x0, y0, z0], [x1, y0, z0], [x1, y0, z1], [x0, y0, z1], [x0, y1, z0], [x1, y1, z0], [x1, y1, z1], [x0, y1, z1]];
  return [[c[0], c[1]], [c[1], c[2]], [c[2], c[3]], [c[3], c[0]], [c[4], c[5]], [c[5], c[6]], [c[6], c[7]], [c[7], c[4]], [c[0], c[4]], [c[1], c[5]], [c[2], c[6]], [c[3], c[7]]];
}
function sBeam(a, b, w, h, braces) {
  var F = frameOf(sub(b, a)), segs = [], corners = [[-w / 2, -h / 2], [w / 2, -h / 2], [w / 2, h / 2], [-w / 2, h / 2]], i, k;
  function P(base, cx, cy) { return at(base, F, cx, cy, 0); }
  for (i = 0; i < 4; i++) segs.push([P(a, corners[i][0], corners[i][1]), P(b, corners[i][0], corners[i][1])]);
  var n = braces + 1;
  for (k = 0; k <= n; k++) {
    var m = lerp3(a, b, k / n);
    for (i = 0; i < 4; i++) segs.push([P(m, corners[i][0], corners[i][1]), P(m, corners[(i + 1) % 4][0], corners[(i + 1) % 4][1])]);
    if (k < n) {
      var m2 = lerp3(a, b, (k + 1) / n), ci = k % 2 ? 0 : 1;
      segs.push([P(m, corners[ci][0], corners[ci][1]), P(m2, corners[ci + 2][0], corners[ci + 2][1])]);
      segs.push([P(m, corners[3][0], corners[3][1]), P(m2, corners[0][0], corners[0][1])]);
    }
  }
  return sSegs(segs);
}
function sMix(list) {
  var cum = [], t = 0;
  for (var i = 0; i < list.length; i++) { t += list[i][0]; cum.push(t); }
  return function () { return list[bsearch(cum, R() * t)][1](); };
}
function bez(p0, p1, p2, p3, n) {
  n = n || 16;
  var o = [];
  for (var i = 0; i <= n; i++) { var t = i / n, u = 1 - t; o.push([0, 1, 2].map(function (k) { return u * u * u * p0[k] + 3 * u * u * t * p1[k] + 3 * u * t * t * p2[k] + t * t * t * p3[k]; })); }
  return o;
}

/* ---------- 四种成形：推进器 / 城市投影 / 行星减速器 / 机械臂 ---------- */
var Y = [0, 1, 0], Z = [0, 0, 1];
function defEngine() {
  var bell = [];
  for (var i = 0; i <= 10; i++) { var f = i / 10; bell.push([-1.18 + f * 0.76, 0.19 + 0.34 * Math.pow(1 - f, 0.8)]); }
  var O = [0, 0, 0];
  var tubes = [
    bez([0.37, 0.13, 0.04], [0.37, -0.06, 0.06], [0.3, -0.1, 0.03], [0.21, -0.12, 0]),
    bez([-0.35, 0.1, -0.05], [-0.37, -0.12, -0.05], [-0.31, -0.3, -0.02], [-0.25, -0.4, 0]),
    bez([0.37, 0.59, 0.04], [0.26, 0.72, 0.12], [0.12, 0.36, 0.16], [0.08, 0.14, 0.12]),
    bez([-0.35, 0.5, -0.05], [-0.2, 0.63, -0.13], [-0.1, 0.3, -0.16], [-0.08, 0.14, -0.12]),
    bez([0.37, 0.25, 0.04], [0.55, 0.0, 0.1], [0.5, -0.5, 0.12], [0.3, -0.62, 0.05])
  ];
  return { rot: mRotX(-0.2), fit: 1.0, parts: [
    { w: 0.24, ex: [0, -0.55, 0], s: sLathe(O, Y, bell, 28) },
    { w: 0.11, ex: [0, -0.2, 0], s: sMix([[0.78, sCyl([0, -0.2, 0], Y, 0.21, 0.44, 5, 18)], [0.22, sRing([0, -0.4, 0], Y, 0.27)]]) },
    { w: 0.08, ex: [0, 0.1, 0.34], s: sMix([[0.6, sDisk([0, 0.06, 0], Y, 0.23, 3, 12)], [0.4, sLathe(O, Y, [[0.06, 0.23], [0.13, 0.17], [0.17, 0.08]], 12)]]) },
    { w: 0.12, ex: [0.58, 0.08, 0], spin: 2.6, s: sMix([[0.74, sCyl([0.37, 0.36, 0.04], Y, 0.12, 0.46, 6, 10)], [0.13, sRing([0.37, 0.13, 0.04], Y, 0.155)], [0.13, sRing([0.37, 0.59, 0.04], Y, 0.155)]]) },
    { w: 0.11, ex: [-0.58, 0.04, 0], spin: -2.6, s: sMix([[0.74, sCyl([-0.35, 0.3, -0.05], Y, 0.11, 0.4, 6, 10)], [0.13, sRing([-0.35, 0.1, -0.05], Y, 0.145)], [0.13, sRing([-0.35, 0.5, -0.05], Y, 0.145)]]) },
    { w: 0.07, ex: [0, 0.4, 0], s: sMix([[1, sCyl([0.37, 0.68, 0.04], Y, 0.075, 0.18, 4, 8)], [1, sCyl([-0.35, 0.6, -0.05], Y, 0.07, 0.16, 4, 8)]]) },
    { w: 0.17, ex: [0, -0.02, 0.5], s: sMix(tubes.map(function (t) { return [1, sTube(t, 0.026, 4)]; })) },
    { w: 0.1, ex: [0, 0.55, 0], s: sMix([[0.42, sDisk([0, 0.88, 0], Y, 0.15, 2, 8)], [0.58, sSegs([[[0, 0.88, 0], [0.37, 0.78, 0.04]], [[0, 0.88, 0], [-0.35, 0.69, -0.05]], [[0, 0.88, 0], [0.06, 0.17, 0.13]], [[0, 0.88, 0], [-0.07, 0.17, -0.13]]])]]) }
  ] };
}
function defCity() {
  var Rc = 1.5, xs = [-1.28, -0.95, -0.62, -0.3, 0, 0.32, 0.66, 0.98, 1.3], art = [], grid = [], i, j;
  function hz(x) { return Math.sqrt(Math.max(0, Rc * Rc * 0.94 - x * x)); }
  for (i = 0; i < xs.length; i++) {
    var x = xs[i], h = hz(x);
    if (x === 0) { art.push([[-0.022, 0, -h], [-0.022, 0, h]], [[0.022, 0, -h], [0.022, 0, h]]); } else grid.push([[x, 0, -h], [x, 0, h]]);
    if (x === 0.32) { art.push([[-h, 0, x - 0.022], [h, 0, x - 0.022]], [[-h, 0, x + 0.022], [h, 0, x + 0.022]]); } else grid.push([[-h, 0, x], [h, 0, x]]);
  }
  art.push([[-0.99, 0, -0.95], [0.97, 0, 1.01]], [[-0.95, 0, -0.99], [1.01, 0, 0.97]]);
  var east = [], west = [];
  for (i = 0; i < xs.length - 1; i++) for (j = 0; j < xs.length - 1; j++) {
    var cx = (xs[i] + xs[i + 1]) / 2, cz = (xs[j] + xs[j + 1]) / 2, dist = Math.sqrt(cx * cx + cz * cz);
    if (dist > 1.25) continue;
    var cw = xs[i + 1] - xs[i] - 0.08, cd = xs[j + 1] - xs[j] - 0.08, n = R() < 0.45 ? 2 : 1;
    for (var b = 0; b < n; b++) {
      var sx = cw * (n === 2 ? 0.42 : 0.78) * (0.75 + R() * 0.25), sz = cd * (0.55 + R() * 0.35);
      var ox = n === 2 ? (b ? 1 : -1) * cw * 0.25 : (R() - 0.5) * 0.04;
      var hgt = 0.05 + Math.pow(R(), 2.2) * 0.48 + ((dist < 0.6 && R() < 0.4) ? 0.32 : 0);
      var segs = sBoxSegs(cx + ox, 0, cz + (R() - 0.5) * 0.04, sx, hgt, sz);
      if (cx > 0) east = east.concat(segs); else west = west.concat(segs);
    }
  }
  var route = [[-0.95, 0.02, 0.96], [-0.95, 0.02, 0.32], [0, 0.02, 0.32], [0, 0.02, -0.62], [0.66, 0.02, -0.62], [0.66, 0.02, -0.98]];
  function pin(p, tall) { return sMix([[0.5, sSegs([[p, [p[0], tall, p[2]]]])], [0.25, sRing([p[0], tall, p[2]], Y, 0.045)], [0.25, sRing(p, Y, 0.085)]]); }
  var ticks = [];
  for (i = 0; i < 72; i++) { var a = i / 72 * TAU, l = i % 6 === 0 ? 0.1 : 0.045; ticks.push([[Math.cos(a) * 1.5, 0, Math.sin(a) * 1.5], [Math.cos(a) * (1.5 + l), 0, Math.sin(a) * (1.5 + l)]]); }
  return { rot: mRotX(0.42), fit: 1.25, parts: [
    { w: 0.1, ex: [0, -0.5, 0], s: sMix([[0.45, sRing([0, 0, 0], Y, 1.5)], [0.25, sRing([0, 0, 0], Y, 1.43)], [0.3, sSegs(ticks)]]) },
    { w: 0.14, ex: [0, -0.12, 0], s: sSegs(art) },
    { w: 0.13, ex: [0, -0.26, 0], s: sSegs(grid) },
    { w: 0.21, ex: [0.28, 0.14, 0], s: sSegs(east) },
    { w: 0.19, ex: [-0.28, 0.14, 0], s: sSegs(west) },
    { w: 0.11, ex: [0, 0.5, 0], s: sMix([[0.6, sTube(route, 0.016, 3)], [0.4, sSegs(polySegs(route))]]) },
    { w: 0.12, ex: [0, 0.72, 0], s: sMix([[1.6, pin([-0.95, 0, 0.96], 0.42)], [1.6, pin([0.66, 0, -0.98], 0.42)], [1, pin([0.32, 0, 0.66], 0.24)], [1, pin([-0.62, 0, -0.3], 0.24)], [1, pin([0.98, 0, 0], 0.24)], [1, pin([-0.3, 0, -0.95], 0.24)]]) }
  ] };
}
function defGear() {
  var pc = [], i;
  for (i = 0; i < 3; i++) { var a = i / 3 * TAU + Math.PI / 2; pc.push([Math.cos(a) * 0.53, 0, Math.sin(a) * 0.53]); }
  var bolts = [];
  for (i = 0; i < 8; i++) { var b = i / 8 * TAU + 0.2; bolts.push([1, sRing([Math.cos(b) * 1.06, -0.23, Math.sin(b) * 1.06], Y, 0.035)]); }
  return { rot: mRotX(0.6), fit: 1.12, parts: [
    { w: 0.15, ex: [0, 0.55, 0], spin: 1.3, s: sMix([[0.85, sGear([0, 0, 0], Y, 0.25, 14, 0.05, 0.16, false, 0.08, 0)], [0.15, sCyl([0, 0, 0], Y, 0.055, 0.5, 3, 6)]]) },
    { w: 0.25, ex: [0, 0.3, 0], spin: -0.42, s: sMix(pc.map(function (p) { return [1, sGear(p, Y, 0.2, 11, 0.045, 0.14, false, 0.055, 4)]; })) },
    { w: 0.21, ex: [0, 0.1, 0], s: sMix([[0.82, sGear([0, 0, 0], Y, 0.8, 40, 0.05, 0.18, true, 0, 0)], [0.18, sRing([0, 0.09, 0], Y, 0.93)]]) },
    { w: 0.12, ex: [0, -0.34, 0], spin: -0.42, s: sMix([[0.4, sRing([0, -0.15, 0], Y, 0.62)], [0.35, sSegs(pc.map(function (p) { return [[0, -0.15, 0], [p[0], -0.15, p[2]]]; }))], [0.25, sMix(pc.map(function (p) { return [1, sCyl([p[0], -0.05, p[2]], Y, 0.035, 0.22, 2, 6)]; }))]]) },
    { w: 0.11, ex: [0, -0.8, 0], spin: -0.42, s: sMix([[0.6, sCyl([0, -0.55, 0], Y, 0.1, 0.7, 6, 10)], [0.4, sDisk([0, -0.22, 0], Y, 0.24, 2, 10)]]) },
    { w: 0.16, ex: [0, -0.02, 0], s: sMix([[0.55, sCyl([0, -0.02, 0], Y, 1.0, 0.42, 3, 32)], [0.25, sRing([0, -0.23, 0], Y, 1.12)], [0.2, sMix(bolts)]]) }
  ] };
}
function defArm() {
  var sh = [0, -0.6, 0], el = [0.45, 0.14, 0], wr = [-0.12, 0.55, 0];
  var dir = norm(sub(wr, el)), tip = add(wr, scl(dir, 0.14));
  return { rot: mRotX(-0.1), fit: 0.92, parts: [
    { w: 0.15, ex: [0, -0.42, 0], s: sMix([[0.6, sCyl([0, -1.0, 0], Y, 0.42, 0.16, 4, 24)], [0.2, sRing([0, -1.08, 0], Y, 0.52)], [0.2, sDisk([0, -0.92, 0], Y, 0.3, 2, 12)]]) },
    { w: 0.16, ex: [-0.34, -0.14, 0], s: sMix([[0.5, sCyl([0, -0.8, 0], Y, 0.27, 0.2, 4, 16)], [0.5, sCyl(sh, Z, 0.17, 0.36, 4, 14)]]) },
    { w: 0.18, ex: [0.36, -0.06, 0.26], s: sBeam(sh, el, 0.15, 0.12, 6) },
    { w: 0.1, ex: [0.48, 0.1, 0], spin: 0, s: sCyl(el, Z, 0.12, 0.3, 4, 12) },
    { w: 0.16, ex: [0.04, 0.26, 0.32], s: sBeam(el, wr, 0.11, 0.09, 5) },
    { w: 0.1, ex: [-0.32, 0.3, 0], s: sMix([[0.6, sCyl(wr, dir, 0.08, 0.16, 3, 10)], [0.4, sRing(add(wr, scl(dir, 0.1)), dir, 0.1)]]) },
    { w: 0.15, ex: [-0.36, 0.3, 0], s: sMix([
      [1, sBeam(add(tip, [0, 0, 0.07]), add(tip, add(scl(dir, 0.24), [0, 0, 0.1])), 0.045, 0.035, 2)],
      [1, sBeam(add(tip, [0, 0, -0.07]), add(tip, add(scl(dir, 0.24), [0, 0, -0.1])), 0.045, 0.035, 2)],
      [0.7, sBeam(add(tip, [0, 0, -0.1]), add(tip, [0, 0, 0.1]), 0.06, 0.05, 1)]]) }
  ] };
}
function defHumanoid() {
  var X = [1, 0, 0];
  function arm(sg) {
    return sMix([
      [0.8, sCyl([sg * 0.34, 0.62, 0], X, 0.09, 0.13, 3, 10)],
      [1.2, sBeam([sg * 0.36, 0.56, 0], [sg * 0.43, 0.2, 0], 0.1, 0.1, 3)],
      [0.6, sCyl([sg * 0.43, 0.18, 0], X, 0.065, 0.11, 3, 8)],
      [1.0, sBeam([sg * 0.43, 0.16, 0], [sg * 0.47, -0.18, 0.05], 0.09, 0.08, 3)],
      [0.6, sBeam([sg * 0.47, -0.2, 0.05], [sg * 0.48, -0.33, 0.07], 0.08, 0.05, 1)]
    ]);
  }
  function leg(sg) {
    return sMix([
      [0.6, sCyl([sg * 0.13, -0.24, 0], X, 0.075, 0.12, 3, 10)],
      [1.2, sBeam([sg * 0.13, -0.27, 0], [sg * 0.15, -0.68, 0], 0.13, 0.12, 3)],
      [0.6, sCyl([sg * 0.15, -0.7, 0], X, 0.07, 0.13, 3, 8)],
      [1.1, sBeam([sg * 0.15, -0.73, 0], [sg * 0.15, -1.08, 0], 0.11, 0.1, 3)],
      [0.6, sBeam([sg * 0.15, -1.12, -0.05], [sg * 0.15, -1.12, 0.18], 0.06, 0.11, 1)]
    ]);
  }
  return { rot: mRotX(-0.08), fit: 1.15, parts: [
    { w: 0.12, ex: [0, 0.42, 0.05], s: sMix([[0.7, sLathe([0, 0, 0], Y, [[0.78, 0.07], [0.83, 0.14], [0.91, 0.17], [1.0, 0.165], [1.08, 0.12], [1.13, 0.04]], 14)], [0.15, sRing([0, 0.95, 0], Y, 0.18)], [0.15, sCyl([0, 0.72, 0], Y, 0.06, 0.1, 3, 8)]]) },
    { w: 0.2, ex: [0, 0.02, 0], s: sMix([[0.55, sBeam([0, 0.17, 0], [0, 0.68, 0], 0.28, 0.5, 3)], [0.25, sCyl([0, 0.03, 0], Y, 0.15, 0.24, 4, 12)], [0.2, sBeam([0, -0.2, 0], [0, -0.07, 0], 0.24, 0.4, 1)]]) },
    { w: 0.08, ex: [0, 0.02, 0.62], s: sMix([[0.6, sDisk([0, 0.46, 0.15], Z, 0.085, 3, 8)], [0.4, sRing([0, 0.46, 0.15], Z, 0.11)]]) },
    { w: 0.16, ex: [0.52, 0.06, 0], s: arm(1) },
    { w: 0.16, ex: [-0.52, 0.06, 0], s: arm(-1) },
    { w: 0.2, ex: [0, -0.42, 0], s: sMix([[1, leg(1)], [1, leg(-1)]]) },
    { w: 0.08, ex: [0, 0.08, -0.62], s: sMix([[0.7, sBeam([0, 0.24, -0.2], [0, 0.62, -0.2], 0.1, 0.32, 2)], [0.3, sCyl([0, 0.43, -0.27], Y, 0.04, 0.34, 3, 6)]]) }
  ] };
}
function defLine() {
  var X = [1, 0, 0], i, rails = [], rollers = [], legs = [], items = [], qc = [], pack = [];
  rails.push([[-1.4, 0, -0.13], [1.05, 0, -0.13]], [[-1.4, 0, 0.13], [1.05, 0, 0.13]], [[-1.4, -0.04, -0.13], [1.05, -0.04, -0.13]], [[-1.4, -0.04, 0.13], [1.05, -0.04, 0.13]]);
  for (i = 0; i <= 24; i++) { var rx = -1.4 + i * 0.1; rollers.push([[rx, -0.02, -0.13], [rx, -0.02, 0.13]]); }
  for (i = 0; i <= 6; i++) { var lx = -1.35 + i * 0.39; legs.push([[lx, -0.04, -0.13], [lx, -0.34, -0.13]], [[lx, -0.04, 0.13], [lx, -0.34, 0.13]]); }
  for (i = 0; i < 8; i++) items = items.concat(sBoxSegs(-1.25 + i * 0.3, 0.005, 0, 0.1, 0.08, 0.1));
  for (i = 0; i < 9; i++) qc.push([[0.72, 0.02 + i * 0.038, -0.21], [0.72, 0.02 + i * 0.038, 0.21]]);
  qc.push([[0.72, -0.04, -0.21], [0.72, 0.36, -0.21]], [[0.72, -0.04, 0.21], [0.72, 0.36, 0.21]]);
  pack = pack.concat(sBoxSegs(1.27, -0.14, 0, 0.34, 0.04, 0.34));
  [[1.19, -0.08], [1.35, -0.08], [1.19, 0.08], [1.35, 0.08]].forEach(function (q) { pack = pack.concat(sBoxSegs(q[0], -0.1, q[1], 0.14, 0.14, 0.14)); });
  pack = pack.concat(sBoxSegs(1.27, 0.04, 0, 0.14, 0.14, 0.14));
  var post = function (x, z) { return [[x, -0.34, z], [x, 0.4, z]]; };
  return { rot: mRotX(0.5), fit: 1.25, parts: [
    { w: 0.12, ex: [-0.12, 0.42, 0], s: sMix([[0.6, sLathe([-1.2, 0, 0], Y, [[0.14, 0.05], [0.34, 0.2], [0.46, 0.21]], 12)], [0.4, sSegs([post(-1.36, -0.16), post(-1.04, -0.16), post(-1.36, 0.16), post(-1.04, 0.16)])]]) },
    { w: 0.14, ex: [0, 0.4, -0.12], s: sMix([[0.7, sSegs(sBoxSegs(-0.68, -0.04, 0, 0.36, 0.44, 0.52))], [0.3, sCyl([-0.68, 0.24, 0], Y, 0.045, 0.22, 3, 8)]]) },
    { w: 0.12, ex: [0, 0.48, 0.12], s: sMix([[0.55, sSegs([[[-0.2, -0.04, -0.24], [-0.2, 0.36, -0.24]], [[-0.2, -0.04, 0.24], [-0.2, 0.36, 0.24]], [[-0.2, 0.36, -0.24], [-0.2, 0.36, 0.24]], [[-0.26, 0.36, -0.24], [-0.26, 0.36, 0.24]], [[-0.26, 0.36, -0.24], [-0.26, -0.04, -0.24]], [[-0.26, 0.36, 0.24], [-0.26, -0.04, 0.24]]])], [0.45, sRing([-0.23, 0.2, 0], X, 0.13)]]) },
    { w: 0.12, ex: [0, 0.38, -0.28], s: sMix([[0.3, sCyl([0.3, -0.04, -0.42], Y, 0.08, 0.08, 3, 10)], [0.35, sBeam([0.3, 0, -0.42], [0.34, 0.3, -0.3], 0.06, 0.06, 2)], [0.35, sBeam([0.34, 0.3, -0.3], [0.32, 0.12, -0.04], 0.05, 0.05, 2)]]) },
    { w: 0.1, ex: [0, 0.46, 0.12], s: sSegs(qc) },
    { w: 0.12, ex: [0.12, 0.42, 0], s: sSegs(pack) },
    { w: 0.28, ex: [0, -0.32, 0], s: sMix([[0.35, sSegs(rails)], [0.3, sSegs(rollers)], [0.15, sSegs(legs)], [0.2, sSegs(items)]]) }
  ] };
}
var FORM_DEFS = { humanoid: defHumanoid, line: defLine, engine: defEngine, city: defCity, gear: defGear, arm: defArm };

// 点云总粒数：14 条旋臂 × 10 条轨道 × 170 粒（与 WebGL 顶点缓冲一致）。
var N = 23800;

function makeForm(def, seed) {
  R = mulberry32(seed);
  var d = def(), P = d.parts, np = P.length, ws = 0, i, j;
  for (i = 0; i < np; i++) ws += P[i].w;
  var counts = [], acc = 0;
  for (i = 0; i < np; i++) { var c = Math.round(P[i].w / ws * N); counts.push(c); acc += c; }
  counts[0] += N - acc;
  var ids = new Float32Array(N), k = 0;
  for (i = 0; i < np; i++) for (j = 0; j < counts[i]; j++) ids[k++] = i;
  for (i = N - 1; i > 0; i--) { var r = Math.floor(R() * (i + 1)), t = ids[i]; ids[i] = ids[r]; ids[r] = t; }
  var tgt = new Float32Array(N * 3), sums = [], mn = [1e9, 1e9, 1e9], mx = [-1e9, -1e9, -1e9];
  for (i = 0; i < np; i++) sums.push([0, 0, 0, 0]);
  for (i = 0; i < N; i++) {
    var pi = ids[i], p = P[pi].s();
    p[0] += (R() - 0.5) * 0.006; p[1] += (R() - 0.5) * 0.006; p[2] += (R() - 0.5) * 0.006;
    tgt[i * 3] = p[0]; tgt[i * 3 + 1] = p[1]; tgt[i * 3 + 2] = p[2];
    var s = sums[pi]; s[0] += p[0]; s[1] += p[1]; s[2] += p[2]; s[3]++;
    for (j = 0; j < 3; j++) { if (p[j] < mn[j]) mn[j] = p[j]; if (p[j] > mx[j]) mx[j] = p[j]; }
  }
  var ctr = [(mn[0] + mx[0]) / 2, (mn[1] + mx[1]) / 2, (mn[2] + mx[2]) / 2];
  var half = Math.max(mx[0] - mn[0], mx[1] - mn[1], mx[2] - mn[2]) / 2;
  var sc = (d.fit || 1.2) / half;
  for (i = 0; i < N; i++) for (j = 0; j < 3; j++) tgt[i * 3 + j] = (tgt[i * 3 + j] - ctr[j]) * sc;
  var anchors = [], ex = [], spin = [];
  for (i = 0; i < np; i++) {
    var sm = sums[i], n = sm[3] || 1;
    anchors.push([(sm[0] / n - ctr[0]) * sc, (sm[1] / n - ctr[1]) * sc, (sm[2] / n - ctr[2]) * sc]);
    ex.push(scl(P[i].ex || [0, 0, 0], sc * 0.62));
    spin.push(P[i].spin || 0);
  }
  return { tgt: tgt, part: ids, anchors: anchors, ex: ex, spin: spin, rot: d.rot, n: np };
}

var FORMS = JOBS.map(function (j, i) { return makeForm(FORM_DEFS[j.form], 900 + i * 77); });

export { JOBS, FORM_DEFS, FORMS }
