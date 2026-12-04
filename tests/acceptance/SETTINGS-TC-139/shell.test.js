// The rendered browser half of SETTINGS-TC-139: the settings page read from the
// start shows an unwritten maintenance window as unconfigured and writable, the
// same row shows the value the control plane read back after the save, the node
// group keeps capacity readable while the metric source leaves node-b out, a
// read-only row stays visible with its reason, and a narrow window returns to
// the group list and reads the current value again; the Member's visibility
// rows offer the write on the application it owns alone
// (SETTINGS-AC-66, SETTINGS-TC-139, SETTINGS-C-71, SETTINGS-C-73, KOSD-C-59).

import test from "node:test";
import assert from "node:assert/strict";

import { renderSettingsPage, sourceLabel } from "../../../assets/settings/render.js";
import { renderUsersPage } from "../../../assets/users/render-users.js";
import {
  MISSING_SAMPLE_REASON,
  NODE_CONFIGURATION_REASON,
  WINDOW,
  memberUsersPage,
  ownerUsersPage,
  savedSettingsPage,
  unwrittenSettingsPage,
} from "./page.fixtures.js";

const NARROW = { narrow: true, group: null };
const WINDOW_ITEM = "cluster-maintenance-window";
const NODE_CAPACITY_ITEM = "node-allocatable";
const NODE_USAGE_ITEM = "node-usage";
const READ_ONLY_OWNER = "只读：仅应用所有者可修改";

function countOf(html, needle) {
  return html.split(needle).length - 1;
}

// articleOf returns one item's rendered article.
function articleOf(html, id) {
  const marker = `data-item="${id}"`;
  const start = html.indexOf(marker);
  if (start < 0) return "";
  const open = html.lastIndexOf("<article", start);
  const close = html.indexOf("</article>", start);
  return html.slice(open, close < 0 ? undefined : close);
}

// valueOf returns one item's rendered current value.
function valueOf(html, id) {
  const matched = articleOf(html, id).match(/<p class="item-value" data-value>([\s\S]*?)<\/p>/);
  return matched ? matched[1].trim() : "";
}

// navOf returns the narrow window's group list.
function navOf(html) {
  const start = html.indexOf("data-group-nav");
  if (start < 0) return "";
  return html.slice(start, html.indexOf("</nav>", start));
}

// rowOf returns one user-page row of the rendered article.
function rowOf(html, label) {
  const marker = `data-row="${label}"`;
  const start = html.indexOf(marker);
  if (start < 0) return "";
  const open = html.lastIndexOf("<li", start);
  const close = html.indexOf("</li>", start);
  return html.slice(open, close < 0 ? undefined : close);
}

test("未配置的维护窗口行__标为未配置并给出保存入口", () => {
  const html = renderSettingsPage(unwrittenSettingsPage);
  const row = articleOf(html, WINDOW_ITEM);

  assert.equal(valueOf(html, WINDOW_ITEM), "未配置", "未写入的窗口没有标为未配置");
  assert.match(row, /data-source="database"/, "窗口行未保留数据库来源");
  assert.ok(row.includes(`来源类型：${sourceLabel("database")}`), "窗口行未显示来源类型");
  assert.ok(row.includes('data-path="/api/v1/settings/cluster-maintenance-window"'), "窗口行未给出写入路径");
  assert.ok(row.includes('data-method="PUT"'), "窗口行未给出写入方法");
  assert.match(row, /<input type="text" name="value" value="">/, "未写入的窗口没有留出空的编辑框");
  assert.equal(row.includes("data-reason"), false, "可写的窗口行带上了只读原因");
});

test("保存后的同一行__读回已保存的窗口值与数据库来源", () => {
  const html = renderSettingsPage(savedSettingsPage);
  const row = articleOf(html, WINDOW_ITEM);

  assert.equal(valueOf(html, WINDOW_ITEM), WINDOW, "保存后的行未显示读回值");
  assert.match(row, /data-source="database"/, "读回的行未保留数据库来源");
  assert.ok(row.includes(`value="${WINDOW}"`), "编辑框未回填已保存的窗口值");
  assert.equal(row.includes("data-reason"), false, "可写的窗口行带上了只读原因");
});

test("只读的节点级配置行__可见并给出原因且没有入口", () => {
  const html = renderSettingsPage(savedSettingsPage, { narrow: true, group: "node" });
  const row = articleOf(html, "node-level-configuration");

  assert.notEqual(row, "", "只读的节点级配置行未渲染");
  assert.equal(countOf(row, NODE_CONFIGURATION_REASON), 1, "只读行把同一个原因显示了两次");
  assert.match(row, /data-modifiable="false"/, "只读行被标为可修改");
  assert.equal(row.includes("data-form"), false, "只读行给出了表单入口");
  assert.equal(row.includes("data-entry"), false, "只读行给出了入口按钮");
  assert.ok(valueOf(html, "node-level-configuration").startsWith("不可用："), "只读行未说明不可读");
});

test("缺一个节点样本的节点组__容量仍可读且用量给出原因不补零", () => {
  const html = renderSettingsPage(savedSettingsPage, { narrow: true, group: "node" });

  assert.equal(html.includes('data-group="cluster"'), false, "窄窗节点组仍渲染了集群组");
  const capacity = valueOf(html, NODE_CAPACITY_ITEM);
  for (const node of [
    ["node-a", "4", "8Gi"],
    ["node-b", "2", "4Gi"],
  ]) {
    assert.ok(capacity.includes(`${node[0]}：cpu=${node[1]}；memory=${node[2]}`), `节点容量未点名 ${node[0]} 的 ${node[1]}/${node[2]}`);
  }
  assert.equal(capacity.includes("不可用"), false, "缺样本的容量被标为不可用");
  assert.equal(capacity.includes("0"), false, "缺样本的容量被显示为零");

  const usage = valueOf(html, NODE_USAGE_ITEM);
  assert.ok(usage.startsWith("不可用："), `缺样本的用量未标为不可用：${usage}`);
  assert.ok(usage.includes(MISSING_SAMPLE_REASON), "缺样本的用量未点名未覆盖的节点");
  assert.equal(usage.includes("used="), false, "缺样本的用量带出了用量字段");
});

test("窄窗分组导航__列出两组并返回后仍读到当前值", () => {
  const index = renderSettingsPage(savedSettingsPage, NARROW);
  const nav = navOf(index);
  assert.notEqual(nav, "", "窄窗未给出分组导航");
  assert.ok(nav.includes('data-group-link="cluster"'), "分组导航缺集群组");
  assert.ok(nav.includes('data-group-link="node"'), "分组导航缺节点组");
  assert.equal(countOf(nav, "data-group-link="), 2, "分组导航列出的组数与投影不符");
  assert.equal(index.includes('data-group="cluster"'), false, "窄窗分组列表仍渲染了组内条目");

  const cluster = renderSettingsPage(savedSettingsPage, { narrow: true, group: "cluster" });
  assert.match(cluster, /data-action="group-back"/, "组内视图没有返回分组的入口");
  assert.ok(cluster.includes("返回分组"), "返回分组的入口没有文案");
  assert.equal(valueOf(cluster, WINDOW_ITEM), WINDOW, "进入集群组后未读到当前值");
  assert.equal(cluster.includes('data-group="node"'), false, "窄窗一次显示了两个组");

  // Returning to the list and entering the group again reads the same current
  // value from the one projection the page was read with (C-73).
  const again = renderSettingsPage(savedSettingsPage, { narrow: true, group: "cluster" });
  assert.equal(valueOf(again, WINDOW_ITEM), WINDOW, "返回分组后重新进入未读到当前值");
});

test("窄窗未知分组__回到分组列表而不是空白页", () => {
  const html = renderSettingsPage(savedSettingsPage, { narrow: true, group: "other" });
  assert.notEqual(navOf(html), "", "未知分组没有回退到分组列表");
  assert.equal(valueOf(html, WINDOW_ITEM), "", "未知分组仍渲染了条目");
});

test("宽窗__两组同页渲染且不显示分组导航", () => {
  const html = renderSettingsPage(savedSettingsPage);
  assert.equal(countOf(html, '<article class="setting-item"'), 20, "宽窗没有渲染投影的全部条目");
  assert.ok(html.includes('data-group="cluster"'), "宽窗缺集群组");
  assert.ok(html.includes('data-group="node"'), "宽窗缺节点组");
  assert.equal(html.includes("data-group-nav"), false, "宽窗显示了分组导航");
  assert.equal(html.includes('data-action="group-back"'), false, "宽窗显示了返回分组的入口");
});

test("Member 的可见性行__只在自己拥有的行给出入口，他人行给出只读原因", () => {
  const html = renderUsersPage(memberUsersPage);
  const visibility = articleOf(html, "users-app-visibility");

  assert.equal(countOf(visibility, 'data-form="app-visibility"'), 1, "可见性入口未按行所有者收敛");
  assert.ok(
    visibility.includes('data-path="/api/v1/resources/Application/mine?namespace=default"'),
    "可见性入口未落在自己拥有的应用行",
  );

  const shared = rowOf(visibility, "default/shared");
  assert.notEqual(shared, "", "他人拥有的可见行未渲染");
  assert.equal(shared.includes("data-form"), false, "他人拥有的应用行给出了入口");
  assert.ok(shared.includes("data-row-readonly"), "他人拥有的应用行未说明只读");
  assert.ok(shared.includes(READ_ONLY_OWNER), "他人拥有的应用行未给出只读原因");
  assert.equal(html.includes("default/private"), false, "不可见的应用出现在页面上");

  assert.ok(
    articleOf(html, "users-members-and-roles").includes("当前角色只读，无修改入口"),
    "成员与角色未说明角色只读",
  );
  assert.ok(
    articleOf(html, "users-app-and-volume-owners").includes("当前角色只读，无修改入口"),
    "所有者项未说明角色只读",
  );
});

test("Owner 的可见性行__每行都给出入口", () => {
  const visibility = articleOf(renderUsersPage(ownerUsersPage), "users-app-visibility");
  assert.equal(countOf(visibility, 'data-form="app-visibility"'), 3, "Owner 的可见性入口未覆盖每行");
  for (const name of ["mine", "shared", "private"]) {
    assert.ok(
      visibility.includes(`/Application/${name}?namespace=default`),
      `Owner 的可见性入口缺 ${name}`,
    );
  }
  assert.equal(visibility.includes("data-row-readonly"), false, "Owner 的可见行被标为只读");
});
