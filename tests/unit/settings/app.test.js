import test from "node:test";
import assert from "node:assert/strict";

import {
  flush,
  installGlobals,
  jsonOf,
  makeDocument,
  makeFetch,
  makeForm,
  makeMatchMedia,
  makeRoot,
  makeTarget,
} from "../harness.js";
import { WINDOW, buildSettingsPage, savedSettingsPage } from "../fixtures.js";

const APP_URL = new URL("../../../assets/settings/app.js", import.meta.url);
const PAGE_PATH = "/api/v1/pages/settings";
const OLD_WINDOW = "Sun 01:00-02:00";
const WINDOW_PATH = "/api/v1/settings/cluster-maintenance-window";

const root = makeRoot("settings-root");
const fields = {};
const documentStub = makeDocument(root, fields);
const media = makeMatchMedia(false);

function setFetch(queue) {
  const fetchImpl = makeFetch(queue);
  globalThis.fetch = fetchImpl;
  return fetchImpl;
}

installGlobals({
  document: documentStub,
  fetch: setFetch([{ body: savedSettingsPage }]),
  matchMedia: () => media,
});
await import(`${APP_URL.href}?unit`);
await flush();

async function resetTo(queue, { matches = false } = {}) {
  globalThis.document = documentStub;
  const fetchImpl = setFetch(queue);
  media.emit({ matches: false });
  documentStub.dispatch("click", makeTarget({ '[data-action="group-back"]': {} }));
  documentStub.dispatch("click", makeTarget({ '[data-action="reload"]': {} }));
  await flush();
  if (matches) media.emit({ matches: true });
  return fetchImpl;
}

function beginPage(page = savedSettingsPage, options) {
  return resetTo([{ body: page }], options);
}

function countOf(html, needle) {
  return html.split(needle).length - 1;
}

function articleOf(html, id) {
  const marker = `data-item="${id}"`;
  const start = html.indexOf(marker);
  if (start < 0) return "";
  const open = html.lastIndexOf("<article", start);
  const close = html.indexOf("</article>", start);
  return html.slice(open, close < 0 ? undefined : close);
}

function valueOf(html, id) {
  const matched = articleOf(html, id).match(/<p class="item-value" data-value>([\s\S]*?)<\/p>/);
  return matched ? matched[1].trim() : "";
}

function windowForm(value, method = "PUT") {
  return makeForm(
    { form: "item", item: "cluster-maintenance-window", path: WINDOW_PATH, method },
    { value },
    'form[data-form="item"]',
  );
}

test("loadSuccess__rendersTheWideProjectionAndMarksTheRootReady", async () => {
  const fetchImpl = await beginPage();

  assert.equal(root.dataset.state, "ready");
  assert.ok(root.innerHTML.includes('data-page="settings"'), "页面未渲染");
  assert.ok(root.innerHTML.includes('data-group="cluster"'), "页面缺集群组");
  assert.ok(root.innerHTML.includes('data-group="node"'), "页面缺节点组");
  assert.equal(countOf(root.innerHTML, '<article class="setting-item"'), 20);
  assert.equal(fetchImpl.calls.length, 1);
  assert.equal(fetchImpl.calls[0].url, PAGE_PATH);
  assert.equal(fetchImpl.calls[0].options.headers.Accept, "application/json");
  assert.equal(fetchImpl.calls[0].options.credentials, "same-origin");
});

test("loadFailure__rendersTheFallbackBannerAndRetryReloads", async () => {
  const fetchImpl = await resetTo([{ throw: {} }]);

  assert.equal(root.dataset.state, "error");
  assert.ok(root.innerHTML.includes("设置读取失败"), "读取失败的回退文案未显示");
  assert.match(root.innerHTML, /data-failure="internal"/);
  assert.match(root.innerHTML, /data-action="reload"/);

  fetchImpl.queue.push({ body: savedSettingsPage });
  documentStub.dispatch("click", makeTarget({ '[data-action="reload"]': {} }));
  await flush();

  assert.equal(fetchImpl.calls.length, 2, "重试没有重新读取页面");
  assert.equal(root.dataset.state, "ready");
  assert.ok(root.innerHTML.includes('data-page="settings"'));
});

test("loadErrorBody__fallsBackToTheStatusMessage", async () => {
  await resetTo([{ status: 500, jsonError: true }]);

  assert.equal(root.dataset.state, "error");
  assert.ok(root.innerHTML.includes("设置写入失败（500）"), "非 JSON 错误体没有回退到状态文案");
  assert.match(root.innerHTML, /data-action="reload"/);
});

test("loadRejection__showsTheErrorTextAndRetryControl", async () => {
  await resetTo([{ throw: new Error("网络断开") }]);

  assert.equal(root.dataset.state, "error");
  assert.ok(root.innerHTML.includes("网络断开"));
  assert.match(root.innerHTML, /data-failure="internal"/);
  assert.match(root.innerHTML, /data-action="reload"/);
});

test("submitItem__sendsTheDeclaredPathMethodAndBodyThenReloads", async () => {
  const updated = buildSettingsPage(WINDOW);
  const fetchImpl = await resetTo([{ body: savedSettingsPage }, { body: {} }, { body: updated }]);

  documentStub.dispatch("submit", windowForm(WINDOW));
  await flush();

  assert.equal(fetchImpl.calls.length, 3);
  assert.equal(fetchImpl.calls[1].url, WINDOW_PATH);
  assert.equal(fetchImpl.calls[1].options.method, "PUT");
  assert.equal(fetchImpl.calls[1].options.headers["Content-Type"], "application/json");
  assert.deepEqual(jsonOf(fetchImpl.calls[1]), { value: WINDOW });
  assert.equal(fetchImpl.calls[1].options.credentials, "same-origin");
  assert.equal(fetchImpl.calls[2].url, PAGE_PATH, "写入后没有重新读取页面");
  assert.equal(root.dataset.state, "ready");
  assert.ok(valueOf(root.innerHTML, "cluster-maintenance-window").includes(WINDOW));
});

test("submitAction__fillsNodeAndDowntimeIntoTheDeclaredPath", async () => {
  const updated = buildSettingsPage(WINDOW);
  const fetchImpl = await resetTo([{ body: savedSettingsPage }, { body: {} }, { body: updated }]);
  const section = {
    querySelector(selector) {
      if (selector === '[data-field="node"]') return { value: "node-a" };
      if (selector === '[data-field="downtime"]') return { value: "15m" };
      return null;
    },
  };
  const button = {
    dataset: { path: "/api/v1/node-maintenance?node={node}&downtime={downtime}", method: "POST" },
    disabled: false,
    closest(selector) {
      return selector === "[data-page-actions]" ? section : null;
    },
  };

  documentStub.dispatch("click", makeTarget({ "[data-action-id]": button }));
  await flush();

  assert.equal(fetchImpl.calls.length, 3);
  assert.equal(fetchImpl.calls[1].url, "/api/v1/node-maintenance?node=node-a&downtime=15m");
  assert.equal(fetchImpl.calls[1].options.method, "POST");
  assert.equal(fetchImpl.calls[1].options.body, undefined);
  assert.equal(fetchImpl.calls[2].url, PAGE_PATH);
  assert.equal(button.disabled, false, "操作按钮没有恢复可用");
  assert.equal(root.dataset.state, "ready");
});

test("submitActionWithoutSection__readsFieldsFromTheDocument", async () => {
  const updated = buildSettingsPage(WINDOW);
  const fetchImpl = await resetTo([{ body: savedSettingsPage }, { body: {} }, { body: updated }]);
  fields['[data-field="node"]'] = { value: "node-b" };
  fields['[data-field="downtime"]'] = { value: "" };
  const button = {
    dataset: { path: "/api/v1/node-maintenance/{node}", method: "DELETE" },
    disabled: false,
    closest() {
      return null;
    },
  };

  documentStub.dispatch("click", makeTarget({ "[data-action-id]": button }));
  await flush();

  assert.equal(fetchImpl.calls[1].url, "/api/v1/node-maintenance/node-b");
  assert.equal(fetchImpl.calls[1].options.method, "DELETE");
  delete fields['[data-field="node"]'];
  delete fields['[data-field="downtime"]'];
});

test("matchMediaChange__repaintsTheNarrowGroupList", async () => {
  await beginPage();
  assert.ok(root.innerHTML.includes('data-group="cluster"'), "初始视图不是宽窗");
  assert.equal(root.innerHTML.includes("data-group-nav"), false);

  media.emit({ matches: true });

  assert.ok(root.innerHTML.includes("data-group-nav"), "窄窗没有重绘分组导航");
  assert.equal(root.innerHTML.includes('<article class="setting-item"'), false, "窄窗仍渲染了条目");
});

test("groupLinkAndBack__switchBetweenTheGroupViewAndTheGroupList", async () => {
  await beginPage(savedSettingsPage, { matches: true });
  assert.ok(root.innerHTML.includes("data-group-nav"));

  documentStub.dispatch("click", makeTarget({ "[data-group-link]": { dataset: { groupLink: "cluster" } } }));
  assert.ok(root.innerHTML.includes('data-group="cluster"'), "没有打开集群组");
  assert.ok(root.innerHTML.includes("返回分组"), "组视图没有返回入口");
  assert.equal(root.innerHTML.includes('data-group="node"'), false, "组视图显示了两个组");
  assert.ok(valueOf(root.innerHTML, "cluster-maintenance-window").includes(WINDOW));

  documentStub.dispatch("click", makeTarget({ '[data-action="group-back"]': {} }));
  assert.ok(root.innerHTML.includes("data-group-nav"), "返回后没有回到分组列表");
});

test("unrelatedFormSubmitAndClick__changeNothing", async () => {
  const fetchImpl = await beginPage();
  const before = root.innerHTML;

  documentStub.dispatch("submit", makeTarget({}));
  documentStub.dispatch("click", makeTarget({}));
  await flush();

  assert.equal(fetchImpl.calls.length, 1, "无关事件发起了请求");
  assert.equal(root.innerHTML, before, "无关事件改动了页面");
});

test("noRoot__doesNothingAndDoesNotThrow", async () => {
  const fetchImpl = setFetch([]);
  globalThis.document = makeDocument(null);

  documentStub.dispatch("click", makeTarget({ '[data-action="reload"]': {} }));
  documentStub.dispatch("click", makeTarget({ "[data-group-link]": { dataset: { groupLink: "cluster" } } }));
  await flush();

  assert.equal(fetchImpl.calls.length, 0, "没有页面根时仍发起了读取");
  globalThis.document = documentStub;
});

test("submitItem__SavedWindowValueReturnsOnSameRowAsDatabaseSource", async () => {
  const oldPage = buildSettingsPage(OLD_WINDOW);
  const newPage = buildSettingsPage(WINDOW);
  const fetchImpl = await resetTo([{ body: oldPage }, { body: {} }, { body: newPage }]);

  documentStub.dispatch("submit", windowForm(WINDOW));
  await flush();

  const writes = fetchImpl.calls.filter((call) => call.options.method === "PUT");
  assert.equal(writes.length, 1, "窗口写入被提交了不止一次");
  assert.equal(fetchImpl.calls.length, 3, "保存后没有恰好一次重新读取");
  assert.equal(writes[0].url, WINDOW_PATH);
  assert.deepEqual(jsonOf(writes[0]), { value: WINDOW });

  const row = articleOf(root.innerHTML, "cluster-maintenance-window");
  assert.match(row, /data-source="database"/, "读回的行没有保留数据库来源");
  assert.ok(row.includes("来源类型：数据库源"), "读回的行没有显示来源标签");
  assert.ok(row.includes(`value="${WINDOW}"`), "编辑框没有回填读回值");
  assert.equal(valueOf(root.innerHTML, "cluster-maintenance-window"), WINDOW, "读回的行没有显示新值");
  assert.equal(row.includes(OLD_WINDOW), false, "读回的行仍显示旧值");
  assert.equal(root.innerHTML.includes("data-failure"), false, "成功的保存仍显示了失败横幅");
});

test("submitItem__RejectedWindowWriteKeepsRowAndShowsReason", async () => {
  const oldPage = buildSettingsPage(OLD_WINDOW);
  const fetchImpl = await resetTo([
    { body: oldPage },
    { status: 409, body: { code: "conflict", message: "维护窗口写入被拒绝：时段非法" } },
  ]);

  documentStub.dispatch("submit", windowForm(WINDOW));
  await flush();

  assert.equal(fetchImpl.calls.length, 2, "被拒绝的写入仍重新读取了页面");
  assert.match(root.innerHTML, /^<div class="failure"/, "失败横幅没有排在页面之前");
  assert.match(root.innerHTML, /data-failure="conflict"/);
  assert.ok(root.innerHTML.includes("维护窗口写入被拒绝：时段非法"), "失败横幅没有带上原因");

  const row = articleOf(root.innerHTML, "cluster-maintenance-window");
  assert.equal(valueOf(root.innerHTML, "cluster-maintenance-window"), OLD_WINDOW, "被拒绝的写入改动了行上的值");
  assert.match(row, /data-source="database"/, "被拒绝的写入丢掉了数据库来源");
  assert.ok(row.includes(OLD_WINDOW), "旧值没有留在行上");
  assert.equal(row.includes(WINDOW), false, "被拒绝的写入把新值提前画到了行上");
});

test("repeatedWriteFailure__replacesTheBannerInsteadOfStackingIt", async () => {
  const fetchImpl = await resetTo([
    { body: savedSettingsPage },
    { status: 409, body: { code: "conflict", message: "第一次失败" } },
    { status: 500, body: { code: "internal", message: "第二次失败" } },
  ]);

  documentStub.dispatch("submit", windowForm(WINDOW));
  await flush();
  assert.ok(root.innerHTML.includes("第一次失败"));

  documentStub.dispatch("submit", windowForm(WINDOW));
  await flush();
  assert.ok(root.innerHTML.includes("第二次失败"), "第二次失败没有显示");
  assert.equal(root.innerHTML.includes("第一次失败"), false, "失败横幅被叠加了");
  assert.equal(countOf(root.innerHTML, "data-failure="), 1, "页面上有不止一个失败横幅");
  assert.equal(fetchImpl.calls.length, 3);
});
