import test from "node:test";
import assert from "node:assert/strict";

import { joinMembers, ownerBody, splitMembers, visibilityBody } from "../../../assets/users/write-body.js";
import { projectionOf, storedApplication } from "../fixtures.js";

const READ_FAILED = "读取对象失败，未提交写入";

test("splitMembers__splitsBothLineEndingsAndDropsBlankEntries", () => {
  assert.deepEqual(splitMembers("alice\nbob"), ["alice", "bob"]);
  assert.deepEqual(splitMembers("alice\r\nbob\r\n"), ["alice", "bob"]);
  assert.deepEqual(splitMembers("  alice  \n\n  bob  \n"), ["alice", "bob"]);
  assert.deepEqual(splitMembers(""), []);
  assert.deepEqual(splitMembers(null), []);
  assert.deepEqual(splitMembers(undefined), []);
  assert.deepEqual(splitMembers("a,b、c d"), ["a,b、c d"], "逗号或空白被当成了分隔符");
});

test("joinMembers__joinsTrimmedNamesWithLineBreaks", () => {
  assert.equal(joinMembers(["alice", "bob"]), "alice\nbob");
  assert.equal(joinMembers([" alice ", "bob", null, undefined, ""]), "alice\nbob");
  assert.equal(joinMembers([]), "");
  assert.equal(joinMembers(null), "");
  assert.equal(joinMembers("alice"), "");
  assert.equal(joinMembers([1, false]), "1\nfalse");
});

test("visibilityBody__keepsStoredMetadataAndSpecAndReplacesVisibility", () => {
  const projection = projectionOf(storedApplication);
  const body = visibilityBody(projection, "shop", "bob\ncarol", true);

  assert.deepEqual(body.metadata, {
    name: "shop",
    namespace: "default",
    resourceVersion: "42",
    labels: { "kos.gokos.dev/managed-by": "kos" },
  });
  assert.notEqual(body.metadata, storedApplication.metadata, "请求体没有复制元数据对象");
  assert.equal(body.apiVersion, "kos.gokos.dev/v1");
  assert.equal(body.kind, "Application");
  assert.equal(body.spec.definitionRef, "shop", "请求体丢掉了其余 spec 字段");
  assert.equal(body.spec.owner, "bob", "请求体丢掉了对象所有者");
  assert.deepEqual(body.spec.visibility, { members: ["bob", "carol"], allowGuests: true });
});

test("visibilityBody__replacesAnExistingVisibilityInsteadOfMergingIt", () => {
  const body = visibilityBody(projectionOf(storedApplication), "shop", "alice", false);
  assert.deepEqual(body.spec.visibility, { members: ["alice"], allowGuests: false });
});

test("storedDocument__dropsStatusAndTheReadEnvelope", () => {
  const projection = projectionOf(storedApplication);
  const visibility = visibilityBody(projection, "shop", "bob", false);
  const owner = ownerBody(projection, "shop", "alice");

  for (const body of [visibility, owner]) {
    assert.equal(body.status, undefined, "请求体带上了由调和器写入的 status");
    assert.equal(body.ref, undefined, "请求体带上了读取信封");
    assert.equal(body.observedAt, undefined, "请求体带上了读取信封");
    assert.equal(body.stale, undefined, "请求体带上了读取信封");
  }
});

test("storedDocument__fallsBackToTheGivenNameWhenMetadataCarriesNone", () => {
  const object = {
    metadata: { namespace: "default" },
    spec: { visibility: { members: [] } },
  };
  const body = visibilityBody({ object }, "fallback-name", "", false);
  assert.equal(body.metadata.name, "fallback-name");
  assert.equal(body.metadata.namespace, "default");
  assert.equal(body.apiVersion, undefined);
  assert.equal(body.kind, undefined);
});

test("storedDocument__throwsWhenTheReadCarriesNoObject", () => {
  for (const projection of [undefined, null, {}, { object: null }, { object: "text" }]) {
    assert.throws(
      () => visibilityBody(projection, "shop", "alice", false),
      (error) => {
        assert.equal(error.code, "internal");
        assert.equal(error.message, READ_FAILED);
        return true;
      },
    );
    assert.throws(
      () => ownerBody(projection, "shop", "alice"),
      (error) => {
        assert.equal(error.code, "internal");
        assert.equal(error.message, READ_FAILED);
        return true;
      },
    );
  }
});

test("ownerBody__replacesTheOwnerKeepsVisibilityAndTrimsTheName", () => {
  const body = ownerBody(projectionOf(storedApplication), "shop", " alice ");

  assert.equal(body.spec.owner, "alice");
  assert.deepEqual(body.spec.visibility, { members: ["bob", "carol"], allowGuests: false });
  assert.equal(body.spec.definitionRef, "shop");
  assert.equal(body.metadata.name, "shop");
  assert.equal(body.metadata.resourceVersion, "42");

  const empty = ownerBody(projectionOf(storedApplication), "shop", null);
  assert.equal(empty.spec.owner, "");
});
