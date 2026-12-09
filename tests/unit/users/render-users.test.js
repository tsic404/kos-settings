import test from "node:test";
import assert from "node:assert/strict";

import { renderUsersPage } from "../../../assets/users/render-users.js";
import { visibilityBody } from "../../../assets/users/write-body.js";
import { sourceLabel } from "../../../assets/settings/render.js";
import {
  DATABASE_REASON,
  OWNER_ENTRY,
  VISIBILITY_ENTRY,
  databaseDownUsersPage,
  guestUsersPage,
  memberOwnerUsersPage,
  memberUsersPage,
  ownerUsersPage,
  projectionOf,
  storedApplication,
} from "../fixtures.js";

const READ_ONLY_BY_ROLE = "当前角色只读，无修改入口";
const READ_ONLY_BY_OWNER = "只读：仅应用所有者可修改";
const NO_ROWS = "该项当前没有可修改的行";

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

function rowOf(html, label) {
  const marker = `data-row="${label}"`;
  const start = html.indexOf(marker);
  if (start < 0) return "";
  const open = html.lastIndexOf("<li", start);
  const close = html.indexOf("</li>", start);
  return html.slice(open, close < 0 ? undefined : close);
}

function membersValueOf(html, path) {
  const start = html.indexOf(path);
  if (start < 0) return null;
  const match = /<textarea name="members"[^>]*>([^<]*)<\/textarea>/.exec(html.slice(start));
  return match ? match[1] : null;
}

function clone(page) {
  return JSON.parse(JSON.stringify(page));
}

function visibilityPage(members) {
  return {
    ...ownerUsersPage,
    items: ownerUsersPage.items.map((item) =>
      item.id === "users-app-visibility"
        ? {
            ...item,
            value: [{ namespace: "default", name: "shop", members, allowGuests: false, writable: true }],
          }
        : item,
    ),
  };
}

function roundTripMembers(members) {
  const html = renderUsersPage(visibilityPage(members));
  const value = membersValueOf(html, 'data-path="/api/v1/resources/Application/shop?namespace=default"');
  const body = visibilityBody(projectionOf(storedApplication), "shop", value, false);
  return { value, members: body.spec.visibility.members };
}

test("usersPage__rendersThreeItemsWithSourceLabelsAndValues", () => {
  const html = renderUsersPage(ownerUsersPage);
  assert.equal(countOf(html, '<article class="setting-item"'), 3);

  for (const item of ownerUsersPage.items) {
    const article = articleOf(html, item.id);
    assert.notEqual(article, "", `条目 ${item.id} 未渲染`);
    assert.match(article, new RegExp(`data-source="${item.source}"`));
    assert.ok(article.includes(`来源类型：${sourceLabel(item.source)}`), `条目 ${item.id} 未显示来源标签`);
  }

  const members = articleOf(html, "users-members-and-roles");
  assert.ok(members.includes("alice") && members.includes("角色：Owner"), "成员与角色未显示账号与角色");
  assert.ok(members.includes("carol") && members.includes("已停用"), "成员与角色未显示停用状态");

  const visibility = articleOf(html, "users-app-visibility");
  assert.ok(visibility.includes("default/shop") && visibility.includes("成员：bob、carol"), "应用可见性未显示列名成员");
  assert.ok(visibility.includes("default/blog") && visibility.includes("访客：是"), "应用可见性未显示访客开关");

  const owners = articleOf(html, "users-app-and-volume-owners");
  assert.ok(owners.includes("Application default/shop") && owners.includes("所有者：bob"), "所有者项未显示应用所有者");
  assert.ok(owners.includes("Volume default/data") && owners.includes("所有者：alice"), "所有者项未显示卷所有者");
});

test("ownerEntries__renderEveryRowWithItsIdentityFilledIntoThePath", () => {
  const html = renderUsersPage(ownerUsersPage);
  for (const item of ownerUsersPage.items) {
    assert.match(articleOf(html, item.id), /data-modifiable="true"/, `条目 ${item.id} 不是可修改的`);
  }

  const members = articleOf(html, "users-members-and-roles");
  assert.equal(countOf(members, 'data-form="member-role"'), 3);
  assert.ok(members.includes('data-path="/api/v1/accounts/alice"'), "角色入口未填入账号身份");
  assert.ok(members.includes('data-username="alice"'), "角色入口未携带账号身份属性");
  assert.ok(members.includes('<option value="Owner" selected>Owner</option>'), "角色入口未选中当前角色");

  const visibility = articleOf(html, "users-app-visibility");
  assert.equal(countOf(visibility, 'data-form="app-visibility"'), 2);
  assert.ok(visibility.includes('data-path="/api/v1/resources/Application/shop?namespace=default"'));
  assert.ok(visibility.includes('data-name="shop"') && visibility.includes('data-namespace="default"'));

  const owners = articleOf(html, "users-app-and-volume-owners");
  assert.equal(countOf(owners, 'data-form="transfer-owner"'), 3);
  assert.ok(owners.includes('data-path="/api/v1/resources/Volume/data?namespace=default"'));
  assert.ok(owners.includes('data-kind="Volume" data-namespace="default" data-name="data"'));

  for (const placeholder of ["{username}", "{name}", "{namespace}", "{kind}"]) {
    assert.equal(html.includes(placeholder), false, `页面保留未填的占位符 ${placeholder}`);
  }
});

test("memberOwnedApplication__offersTheEntryOnTheOwnedRowOnly", () => {
  const html = renderUsersPage(memberOwnerUsersPage);
  const visibility = articleOf(html, "users-app-visibility");

  assert.match(visibility, /data-modifiable="true"/);
  assert.equal(countOf(visibility, 'data-form="app-visibility"'), 1);
  assert.ok(
    visibility.includes('data-path="/api/v1/resources/Application/shop?namespace=default"'),
    "可见性入口未落在拥有的应用行",
  );

  const shared = rowOf(visibility, "default/shared");
  assert.notEqual(shared, "", "他人拥有的可见行未渲染");
  assert.equal(shared.includes("data-form"), false, "他人拥有的应用行给出了入口");
  assert.ok(shared.includes("data-row-readonly"), "他人拥有的应用行未说明只读");
  assert.ok(shared.includes(READ_ONLY_BY_OWNER), "他人拥有的应用行未给出只读原因");
  assert.equal(visibility.includes("Application/shared"), false, "他人拥有的应用行给出了入口");

  assert.ok(articleOf(html, "users-members-and-roles").includes(READ_ONLY_BY_ROLE));
  assert.ok(articleOf(html, "users-app-and-volume-owners").includes(READ_ONLY_BY_ROLE));
});

test("memberAndGuestPages__offerNoEntriesOnAccountsOrObjects", () => {
  for (const [name, page] of [
    ["Member", memberUsersPage],
    ["Guest", guestUsersPage],
  ]) {
    const html = renderUsersPage(page);
    assert.equal(countOf(html, "data-entry"), 0, `${name} 收到修改入口`);
    assert.equal(countOf(html, 'data-modifiable="true"'), 0, `${name} 的条目被标为可修改`);

    const visibility = articleOf(html, "users-app-visibility");
    assert.ok(visibility.includes(READ_ONLY_BY_OWNER), `${name} 的可见性项未说明按所有者只读`);

    for (const id of ["users-members-and-roles", "users-app-and-volume-owners"]) {
      const article = articleOf(html, id);
      assert.match(article, /data-modifiable="false"/, `${name} 的条目 ${id} 未标为只读`);
      assert.ok(article.includes(READ_ONLY_BY_ROLE), `${name} 的条目 ${id} 未说明角色只读`);
      assert.equal(article.includes("data-entry"), false, `${name} 的条目 ${id} 带上了修改入口`);
    }
  }
});

test("emptyRowList__marksTheItemReadOnlyWithTheNoRowsReason", () => {
  const page = clone(ownerUsersPage);
  page.items = page.items.map((item) => (item.id === "users-app-visibility" ? { ...item, value: [] } : item));

  const visibility = articleOf(renderUsersPage(page), "users-app-visibility");
  assert.match(visibility, /data-modifiable="false"/, "没有可写行的项被标为可修改");
  assert.ok(visibility.includes(NO_ROWS), "没有可写行的项未说明只读");
  assert.equal(visibility.includes("data-entry"), false, "没有可写行的项给出了入口");
});

test("roleNote__appearsOnlyWhenAWritableRowExists", () => {
  assert.ok(renderUsersPage(ownerUsersPage).includes("data-role-note"), "Owner 页缺少角色说明");
  assert.equal(renderUsersPage(memberUsersPage).includes("data-role-note"), false, "只读页仍给出角色说明");
  assert.equal(renderUsersPage(guestUsersPage).includes("data-role-note"), false, "Guest 页仍给出角色说明");
});

test("usersBannerAndReadOnlyMarker__renderWithEscaping", () => {
  const page = clone(ownerUsersPage);
  page.readOnly = true;
  page.readOnlyReason = "仅 Owner 可写";
  page.banner = { message: "<b>维护中</b>" };

  const html = renderUsersPage(page);
  assert.ok(html.includes("data-page-readonly"), "只读页缺少页面标记");
  assert.ok(html.includes("只读：仅 Owner 可写"), "只读页缺少原因");
  assert.ok(html.includes("&lt;b&gt;维护中&lt;/b&gt;"), "横幅未按文本转义");

  const defaulted = clone(ownerUsersPage);
  defaulted.readOnly = true;
  delete defaulted.readOnlyReason;
  assert.ok(renderUsersPage(defaulted).includes("只读：本页只提供读取"));
});

test("unavailableValue__rendersTheReasonAndNoRowEntry", () => {
  const html = renderUsersPage(databaseDownUsersPage);
  const members = articleOf(html, "users-members-and-roles");
  assert.ok(members.includes(`不可用：${DATABASE_REASON}`), "成员与角色未给出数据库不可用的原因");
  assert.ok(members.includes(NO_ROWS), "不可用的成员列表未说明没有可修改的行");
  assert.equal(countOf(members, "data-entry"), 0, "不可用的成员列表仍带修改入口");
  assert.ok(articleOf(html, "users-app-visibility").includes("default/shop"));
  assert.ok(articleOf(html, "users-app-and-volume-owners").includes("所有者：alice"));
});

test("hostileValues__renderAsTextWithoutMarkup", () => {
  const page = {
    ...ownerUsersPage,
    items: [
      {
        ...ownerUsersPage.items[1],
        value: [
          {
            namespace: "default",
            name: "<script>alert(1)</script>",
            members: ["<b>bob</b>"],
            allowGuests: false,
            writable: true,
          },
        ],
      },
    ],
  };
  const html = renderUsersPage(page);
  assert.equal(html.includes("<script>"), false, "页面注入了值里的标记");
  assert.ok(html.includes("&lt;script&gt;"), "路径未按文本转义");
  assert.ok(html.includes("&lt;b&gt;bob&lt;/b&gt;"), "成员名未按文本转义");
});

test("visibilityMembersRoundTrip__twoMembersKeepBothNames", () => {
  const { value, members } = roundTripMembers(["alice", "bob"]);
  assert.equal(value, "alice\nbob", "成员输入框的回填改动了登录名");
  assert.deepEqual(members, ["alice", "bob"], "保存把两个成员并成了一个名字");
});

test("visibilityMembersRoundTrip__loginWithSpaceKept", () => {
  const { value, members } = roundTripMembers(["a b", "bob"]);
  assert.equal(value, "a b\nbob", "成员输入框的回填改动了登录名");
  assert.deepEqual(members, ["a b", "bob"], "保存按空白切开了登录名");
});

test("visibilityMembersRoundTrip__loginWithCommaKept", () => {
  const { value, members } = roundTripMembers(["x,y", "bob"]);
  assert.equal(value, "x,y\nbob", "成员输入框的回填改动了登录名");
  assert.deepEqual(members, ["x,y", "bob"], "保存按逗号切开了登录名");
});

test("visibilityMembersRoundTrip__loginWithIdeographicCommaKept", () => {
  const { value, members } = roundTripMembers(["a、b", "bob"]);
  assert.equal(value, "a、b\nbob", "成员输入框的回填改动了登录名");
  assert.deepEqual(members, ["a、b", "bob"], "保存按顿号切开了登录名");
});

test("visibilityMembersRoundTrip__emptyListStaysEmpty", () => {
  const { value, members } = roundTripMembers([]);
  assert.equal(value, "", "没有成员的行把说明文字填进了成员输入框");
  assert.deepEqual(members, [], "保存把说明文字写成了成员");
});

test("emptyEntryPaths__leaveTheDeclaredPathWithoutIdentity", () => {
  const page = clone(ownerUsersPage);
  const item = page.items.find((candidate) => candidate.id === "users-app-visibility");
  item.entry = { method: "PUT", path: VISIBILITY_ENTRY.path.replace("/{name}", "") };
  const html = renderUsersPage(page);
  assert.ok(html.includes('data-path="/api/v1/resources/Application?namespace=default"'));
});

test("missingEntryMethodAndAction__renderWithoutUndefinedText", () => {
  const page = clone(ownerUsersPage);
  page.items = page.items.map((item) => {
    if (!item.entry) return item;
    return { ...item, action: undefined, entry: { path: OWNER_ENTRY.path } };
  });
  const html = renderUsersPage(page);
  assert.equal(html.includes("undefined"), false, "页面出现了 undefined");
  assert.match(html, /data-method=""/);
});

test("plainRowWithEntry__rendersNoRowControl", () => {
  const page = clone(ownerUsersPage);
  const item = page.items.find((candidate) => candidate.id === "users-members-and-roles");
  item.value = [{ note: "plain" }];
  const html = renderUsersPage(page);
  const article = articleOf(html, "users-members-and-roles");
  assert.match(article, /data-row-kind="plain"/);
  assert.ok(article.includes("note=plain"));
  assert.equal(article.includes("data-entry"), false, "普通行给出了入口");
  assert.match(article, /data-modifiable="true"/);
});
