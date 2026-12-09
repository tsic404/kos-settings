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
import { ownerUsersPage, storedApplication } from "../fixtures.js";

const APP_URL = new URL("../../../assets/users/users.js", import.meta.url);
const PAGE_PATH = "/api/v1/pages/users";
const MEMBER_PATH = "/api/v1/accounts/alice";

const root = makeRoot("users-root");
const documentStub = makeDocument(root);

function setFetch(queue) {
  const fetchImpl = makeFetch(queue);
  globalThis.fetch = fetchImpl;
  return fetchImpl;
}

installGlobals({
  document: documentStub,
  fetch: setFetch([{ body: ownerUsersPage }]),
  matchMedia: () => makeMatchMedia(false),
});
await import(`${APP_URL.href}?unit`);
await flush();

async function resetTo(queue) {
  globalThis.document = documentStub;
  const fetchImpl = setFetch(queue);
  documentStub.dispatch("click", makeTarget({ '[data-action="reload"]': {} }));
  await flush();
  return fetchImpl;
}

function beginPage(page = ownerUsersPage) {
  return resetTo([{ body: page }]);
}

function countOf(html, needle) {
  return html.split(needle).length - 1;
}

function memberRoleForm(role) {
  return makeForm({ form: "member-role", method: "PUT", path: MEMBER_PATH }, { role }, "form[data-entry]");
}

test("loadSuccess__rendersTheUserProjectionAndMarksTheRootReady", async () => {
  const fetchImpl = await beginPage();

  assert.equal(root.dataset.state, "ready");
  assert.ok(root.innerHTML.includes('data-page="users"'), "用户页未渲染");
  assert.equal(countOf(root.innerHTML, '<article class="setting-item"'), 3);
  assert.equal(fetchImpl.calls.length, 1);
  assert.equal(fetchImpl.calls[0].url, PAGE_PATH);
  assert.equal(fetchImpl.calls[0].options.headers.Accept, "application/json");
  assert.equal(fetchImpl.calls[0].options.credentials, "same-origin");
});

test("loadFailure__rendersTheFallbackBannerAndRetryReloads", async () => {
  const fetchImpl = await resetTo([{ throw: {} }]);

  assert.equal(root.dataset.state, "error");
  assert.ok(root.innerHTML.includes("用户页读取失败"), "读取失败的回退文案未显示");
  assert.match(root.innerHTML, /data-failure="internal"/);
  assert.match(root.innerHTML, /data-action="reload"/);

  fetchImpl.queue.push({ body: ownerUsersPage });
  documentStub.dispatch("click", makeTarget({ '[data-action="reload"]': {} }));
  await flush();

  assert.equal(fetchImpl.calls.length, 2, "重试没有重新读取页面");
  assert.equal(root.dataset.state, "ready");
  assert.ok(root.innerHTML.includes('data-page="users"'));
});

test("memberRoleSubmit__sendsTheDeclaredPathMethodAndRoleThenReloads", async () => {
  const fetchImpl = await resetTo([{ body: ownerUsersPage }, { body: {} }, { body: ownerUsersPage }]);

  documentStub.dispatch("submit", memberRoleForm("Member"));
  await flush();

  assert.equal(fetchImpl.calls.length, 3);
  assert.equal(fetchImpl.calls[1].url, MEMBER_PATH);
  assert.equal(fetchImpl.calls[1].options.method, "PUT");
  assert.equal(fetchImpl.calls[1].options.headers["Content-Type"], "application/json");
  assert.deepEqual(jsonOf(fetchImpl.calls[1]), { role: "Member" });
  assert.equal(fetchImpl.calls[2].url, PAGE_PATH, "写入后没有重新读取页面");
  assert.equal(root.dataset.state, "ready");
});

test("appVisibilitySubmit__readsTheStoredObjectAndSendsTheFullBody", async () => {
  const fetchImpl = await resetTo([
    { body: ownerUsersPage },
    { body: { object: storedApplication } },
    { body: {} },
    { body: ownerUsersPage },
  ]);
  const form = makeForm(
    {
      form: "app-visibility",
      method: "PUT",
      path: "/api/v1/resources/Application/shop?namespace=default",
      kind: "Application",
      name: "shop",
      namespace: "default",
    },
    { members: "bob\ncarol", allowGuests: "on" },
    "form[data-entry]",
  );

  documentStub.dispatch("submit", form);
  await flush();

  assert.equal(fetchImpl.calls.length, 4);
  assert.equal(fetchImpl.calls[1].url, "/api/v1/resources/Application/shop?namespace=default");
  assert.equal(fetchImpl.calls[1].options.method, undefined, "读取存储对象不是 GET");
  assert.equal(fetchImpl.calls[1].options.headers.Accept, "application/json");

  const body = jsonOf(fetchImpl.calls[2]);
  assert.equal(fetchImpl.calls[2].url, "/api/v1/resources/Application/shop?namespace=default");
  assert.equal(fetchImpl.calls[2].options.method, "PUT");
  assert.equal(body.metadata.name, "shop");
  assert.equal(body.metadata.namespace, "default");
  assert.equal(body.metadata.resourceVersion, "42");
  assert.deepEqual(body.metadata.labels, { "kos.gokos.dev/managed-by": "kos" });
  assert.deepEqual(body.spec.visibility, { members: ["bob", "carol"], allowGuests: true });
  assert.equal(body.spec.definitionRef, "shop");
  assert.equal(body.spec.owner, "bob");
  assert.equal(body.status, undefined);
  assert.equal(body.ref, undefined);
  assert.equal(body.observedAt, undefined);
  assert.equal(fetchImpl.calls[3].url, PAGE_PATH);
  assert.equal(root.dataset.state, "ready");
});

test("ownerTransferSubmit__readsTheStoredObjectAndTransfersTheOwner", async () => {
  const fetchImpl = await resetTo([
    { body: ownerUsersPage },
    { body: { object: storedApplication } },
    { body: {} },
    { body: ownerUsersPage },
  ]);
  const form = makeForm(
    {
      form: "transfer-owner",
      method: "PUT",
      path: "/api/v1/resources/Volume/data?namespace=default",
      kind: "Volume",
      name: "data",
      namespace: "default",
    },
    { owner: "alice" },
    "form[data-entry]",
  );

  documentStub.dispatch("submit", form);
  await flush();

  assert.equal(fetchImpl.calls.length, 4);
  assert.equal(fetchImpl.calls[1].url, "/api/v1/resources/Volume/data?namespace=default");
  const body = jsonOf(fetchImpl.calls[2]);
  assert.equal(fetchImpl.calls[2].options.method, "PUT");
  assert.equal(body.spec.owner, "alice");
  assert.deepEqual(body.spec.visibility, { members: ["bob", "carol"], allowGuests: false });
  assert.equal(body.metadata.name, "shop");
  assert.equal(fetchImpl.calls[3].url, PAGE_PATH);
  assert.equal(root.dataset.state, "ready");
});

test("unknownForm__doesNotSendAFetch", async () => {
  const fetchImpl = await beginPage();
  const form = makeForm({ form: "unknown" }, {}, "form[data-entry]");

  documentStub.dispatch("submit", form);
  await flush();

  assert.equal(fetchImpl.calls.length, 1, "未知表单发起了写入");
});

test("reloadClick__refetchesThePage", async () => {
  const fetchImpl = await resetTo([{ body: ownerUsersPage }, { body: ownerUsersPage }]);
  assert.ok(root.innerHTML.includes('data-page="users"'));

  documentStub.dispatch("click", makeTarget({ '[data-action="reload"]': {} }));
  await flush();

  assert.equal(fetchImpl.calls.length, 2, "重新读取按钮没有发起读取");
  assert.equal(fetchImpl.calls[1].url, PAGE_PATH);
  assert.equal(root.dataset.state, "ready");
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

test("writeFailure__keepsThePageAndShowsTheReasonAboveIt", async () => {
  const fetchImpl = await resetTo([
    { body: ownerUsersPage },
    { status: 409, body: { code: "conflict", message: "写入被拒绝" } },
  ]);

  documentStub.dispatch("submit", memberRoleForm("Member"));
  await flush();

  assert.equal(fetchImpl.calls.length, 2, "被拒绝的写入仍重新读取了页面");
  assert.match(root.innerHTML, /^<div class="failure"/, "失败横幅没有排在页面之前");
  assert.match(root.innerHTML, /data-failure="conflict"/);
  assert.ok(root.innerHTML.includes("写入被拒绝"), "失败横幅没有带上原因");
  assert.equal(countOf(root.innerHTML, '<article class="setting-item"'), 3, "失败后页面没有保留");
});

test("nonJsonWriteError__fallsBackToTheStatusMessage", async () => {
  await resetTo([{ body: ownerUsersPage }, { status: 500, jsonError: true }]);

  documentStub.dispatch("submit", memberRoleForm("Member"));
  await flush();

  assert.match(root.innerHTML, /^<div class="failure"/);
  assert.ok(root.innerHTML.includes("写入失败（500）"), "非 JSON 错误体没有回退到状态文案");
});

test("repeatedWriteFailure__replacesTheBannerInsteadOfStackingIt", async () => {
  const fetchImpl = await resetTo([
    { body: ownerUsersPage },
    { status: 409, body: { code: "conflict", message: "第一次失败" } },
    { status: 500, body: { code: "internal", message: "第二次失败" } },
  ]);

  documentStub.dispatch("submit", memberRoleForm("Member"));
  await flush();
  assert.ok(root.innerHTML.includes("第一次失败"));

  documentStub.dispatch("submit", memberRoleForm("Member"));
  await flush();
  assert.ok(root.innerHTML.includes("第二次失败"), "第二次失败没有显示");
  assert.equal(root.innerHTML.includes("第一次失败"), false, "失败横幅被叠加了");
  assert.equal(countOf(root.innerHTML, "data-failure="), 1, "页面上有不止一个失败横幅");
  assert.equal(fetchImpl.calls.length, 3);
});

test("noRoot__doesNothingAndDoesNotThrow", async () => {
  const fetchImpl = setFetch([]);
  globalThis.document = makeDocument(null);

  documentStub.dispatch("click", makeTarget({ '[data-action="reload"]': {} }));
  await flush();

  assert.equal(fetchImpl.calls.length, 0, "没有页面根时仍发起了读取");
  globalThis.document = documentStub;
});
