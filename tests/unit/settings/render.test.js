import test from "node:test";
import assert from "node:assert/strict";

import {
  entryPath,
  escapeHtml,
  formatValue,
  groupOf,
  nodeNames,
  renderBanner,
  renderSettingsPage,
  sourceLabel,
} from "../../../assets/settings/render.js";
import {
  MISSING_SAMPLE_REASON,
  NODE_CONFIGURATION_REASON,
  OBSERVED_REASON,
  WINDOW,
  memberSettingsPage,
  savedSettingsPage,
  unwrittenSettingsPage,
} from "../fixtures.js";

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

function groupSection(html, id) {
  const start = html.indexOf(`data-group="${id}"`);
  if (start < 0) return "";
  const end = html.indexOf("</section>", start);
  return html.slice(start, end < 0 ? undefined : end);
}

function actionsSection(html) {
  const start = html.indexOf("data-page-actions");
  if (start < 0) return "";
  return html.slice(html.lastIndexOf("<section", start), html.indexOf("</section>", start));
}

function valueOf(html, id) {
  const matched = articleOf(html, id).match(/<p class="item-value" data-value>([\s\S]*?)<\/p>/);
  return matched ? matched[1].trim() : "";
}

function clone(page) {
  return JSON.parse(JSON.stringify(page));
}

test("escapeHtml__encodesMarkupCharactersAndRendersNonStrings", () => {
  assert.equal(escapeHtml(`&<>"'`), "&amp;&lt;&gt;&quot;&#39;");
  assert.equal(escapeHtml(`<a href="x">Tom & Jerry's</a>`), "&lt;a href=&quot;x&quot;&gt;Tom &amp; Jerry&#39;s&lt;/a&gt;");
  assert.equal(escapeHtml(42), "42");
  assert.equal(escapeHtml(0), "0");
  assert.equal(escapeHtml(false), "false");
  assert.equal(escapeHtml(null), "");
  assert.equal(escapeHtml(undefined), "");
});

test("sourceLabel__mapsEveryDeclaredSourceAndFallsBack", () => {
  const labels = new Map([
    ["object", "对象源"],
    ["computed", "计算源"],
    ["metric", "指标源"],
    ["probe", "探测源"],
    ["read", "读取源"],
    ["local", "本地源"],
    ["database", "数据库源"],
  ]);
  for (const [source, label] of labels) {
    assert.equal(sourceLabel(source), label);
  }
  assert.equal(sourceLabel("plugin"), "plugin", "未知来源没有保留原值");
  assert.equal(sourceLabel(""), "未知来源", "空来源没有回退");
  assert.equal(sourceLabel(undefined), "未知来源", "缺失来源没有回退");
});

test("groupOf__splitsClusterAndNodeIdentitiesFromEverythingElse", () => {
  assert.equal(groupOf("cluster-version"), "cluster");
  assert.equal(groupOf("node-status"), "node");
  assert.equal(groupOf("users-members-and-roles"), "other");
  assert.equal(groupOf(""), "other");
  assert.equal(groupOf(null), "other");
});

test("formatValue__rendersEmptyScalarsAndBooleans", () => {
  assert.equal(formatValue(null), "暂无数据");
  assert.equal(formatValue(undefined), "暂无数据");
  assert.equal(formatValue(""), "暂无数据");
  assert.equal(formatValue(true), "是");
  assert.equal(formatValue(false), "否");
  assert.equal(formatValue("healthy"), "healthy");
  assert.equal(formatValue(0), "0");
  assert.equal(formatValue(12), "12");
  assert.equal(formatValue(10n), "10");
});

test("formatValue__rendersArraysAndEntriesWithTheirIdentity", () => {
  assert.equal(formatValue([]), "暂无数据");
  assert.equal(formatValue([{ name: "node-a", roles: ["control-plane"] }]), "node-a：roles=control-plane");
  assert.equal(formatValue([{ name: "node-a", roles: ["a", "b"] }]), "node-a：roles=a、b");
  assert.equal(formatValue([{ name: "node-b" }]), "node-b");
  assert.equal(formatValue([["a", "b"], { foo: "bar" }]), "a、b；foo=bar");
  assert.equal(formatValue([1, true, null]), "1；是；暂无数据");
});

test("formatValue__rendersRecordsKeyValueAndNestedMaps", () => {
  assert.equal(formatValue({ cpu: "4", memory: "8Gi" }), "cpu=4；memory=8Gi");
  assert.equal(
    formatValue({ used: { cpu: "1", memory: "2Gi" }, allocatable: { cpu: "4" } }),
    "used=cpu=1；memory=2Gi；allocatable=cpu=4",
  );
  assert.equal(formatValue({ tags: ["a", "b"], empty: [] }), "tags=a、b；empty=暂无数据");
  assert.equal(formatValue({ something: null }), "something=暂无数据");
  assert.equal(formatValue({ available: true, reason: "ok" }), "available=是；reason=ok");
});

test("formatValue__rendersUnavailableProjectionAsReasonOnly", () => {
  assert.equal(formatValue({ available: false, reason: "缺少样本" }), "不可用：缺少样本");
  assert.equal(formatValue({ available: false }), "不可用：该项当前不可读");
});

test("nodeNames__collectsDistinctNodeNamesFromPageItems", () => {
  const page = {
    items: [
      { value: [{ name: "node-a" }, { name: "node-b" }, { name: "node-a" }, { bad: true }, "plain"] },
      { value: "not-a-list" },
      {},
    ],
  };
  assert.deepEqual(nodeNames(page), ["node-a", "node-b"]);
  assert.deepEqual(nodeNames({}), []);
  assert.deepEqual(nodeNames({ items: [{ value: [null, { name: 7 }] }] }), []);
});

test("entryPath__fillsAndEncodesEveryDeclaredPlaceholder", () => {
  assert.equal(
    entryPath("/api/v1/resources/{kind}/{name}?namespace={namespace}", {
      kind: "Application",
      name: "shop/a b",
      namespace: "default",
    }),
    "/api/v1/resources/Application/shop%2Fa%20b?namespace=default",
  );
  assert.equal(entryPath("/nodes/{node}/{node}", { node: "节点 a" }), "/nodes/%E8%8A%82%E7%82%B9%20a/%E8%8A%82%E7%82%B9%20a");
  assert.equal(
    entryPath("/api/v1/node-maintenance?node={node}&downtime={downtime}", { node: "node-a", downtime: "30m" }),
    "/api/v1/node-maintenance?node=node-a&downtime=30m",
  );
  assert.equal(entryPath("/api/v1/settings/cluster-maintenance-window", {}), "/api/v1/settings/cluster-maintenance-window");
  assert.equal(entryPath(undefined, { node: "x" }), "");
  assert.equal(entryPath("/fixed"), "/fixed");
});

test("renderBanner__showsMessageOrReasonAndEscapesIt", () => {
  assert.equal(renderBanner({ message: "维护中" }), `<p class="banner" data-banner>维护中</p>`);
  assert.equal(renderBanner({ reason: "数据库不可用" }), `<p class="banner" data-banner>数据库不可用</p>`);
  assert.equal(renderBanner({ message: "<b>维护</b>" }), `<p class="banner" data-banner>&lt;b&gt;维护&lt;/b&gt;</p>`);
  assert.equal(renderBanner({}), "");
  assert.equal(renderBanner({ message: "" }), "");
});

test("wideSettingsPage__rendersBothGroupsWithCountsSourcesAndValues", () => {
  const html = renderSettingsPage(savedSettingsPage);

  assert.equal(countOf(html, '<article class="setting-item"'), 20);
  assert.equal(countOf(groupSection(html, "cluster"), '<article class="setting-item"'), 9);
  assert.equal(countOf(groupSection(html, "node"), '<article class="setting-item"'), 11);
  assert.ok(html.includes("集群组 9 项 · 节点组 11 项"), "页头没有给出两组条目数");
  assert.equal(html.includes("data-group-nav"), false, "宽窗显示了分组导航");
  assert.equal(html.includes('data-action="group-back"'), false, "宽窗显示了返回分组的入口");

  for (const item of savedSettingsPage.items) {
    const article = articleOf(html, item.id);
    assert.notEqual(article, "", `条目 ${item.id} 未渲染`);
    assert.match(article, new RegExp(`data-source="${item.source}"`), `条目 ${item.id} 未带来源类型`);
    assert.ok(article.includes(`来源类型：${sourceLabel(item.source)}`), `条目 ${item.id} 未显示来源标签`);
    assert.notEqual(valueOf(html, item.id), "", `条目 ${item.id} 未显示当前值`);
  }

  assert.ok(valueOf(html, "cluster-version").includes("v1.1.0"), "集群版本未显示当前值");
  assert.ok(valueOf(html, "cluster-maintenance-window").includes(WINDOW), "维护窗口未显示当前值");
  assert.ok(valueOf(html, "node-status").includes("node-b：ready=是；schedulable=是"), "节点状态未显示当前值");
});

test("wideSettingsPage__givesEveryUnmodifiableFactItsReason", () => {
  const html = renderSettingsPage(savedSettingsPage);
  const facts = savedSettingsPage.items.filter((item) => !item.entry);
  assert.equal(facts.length, 19);

  for (const item of facts) {
    const article = articleOf(html, item.id);
    assert.equal(article.includes('data-form="item"'), false, `条目 ${item.id} 提供了表单入口`);
    assert.equal(article.includes("data-entry"), false, `条目 ${item.id} 提供了修改入口`);
    assert.ok(article.includes(item.reason), `条目 ${item.id} 没有给出原因`);
  }
  assert.ok(html.includes(OBSERVED_REASON), "公共原因不可读");
  assert.ok(html.includes(NODE_CONFIGURATION_REASON), "节点级配置没有给出原因");
});

test("wideSettingsPage__rendersWindowFormAndTwoUnboundMaintenanceActions", () => {
  const html = renderSettingsPage(savedSettingsPage);
  const window = articleOf(html, "cluster-maintenance-window");

  assert.match(window, /data-form="item"/);
  assert.match(window, /data-method="PUT"/);
  assert.ok(window.includes('data-path="/api/v1/settings/cluster-maintenance-window"'));
  assert.equal(countOf(window, `value="${WINDOW}"`), 1, "维护窗口没有回填当前值");
  assert.equal(window.includes("data-reason"), false, "可写的窗口行带上了只读原因");

  const actions = actionsSection(html);
  assert.notEqual(actions, "", "页面没有维护操作区");
  assert.match(actions, /data-action-id="start-node-maintenance"/);
  assert.match(actions, /data-action-id="restore-node-maintenance"/);
  assert.equal(countOf(actions, "data-action-id="), 2, "已绑定到条目的动作被重复渲染");
  assert.ok(actions.includes('data-method="POST"'));
  assert.ok(actions.includes('data-method="DELETE"'));
  assert.ok(actions.includes('data-path="/api/v1/node-maintenance?node={node}&amp;downtime={downtime}"'));
  assert.ok(actions.includes('data-path="/api/v1/node-maintenance/{node}"'));
  assert.ok(actions.includes("发起维护"));
  assert.ok(actions.includes("恢复维护"));
  assert.ok(actions.includes('name="node"'));
  assert.ok(actions.includes('name="downtime"'));
  assert.ok(actions.includes("维护发起与恢复仅对 Owner 提供入口。"));
  assert.equal(countOf(html, 'data-path="/api/v1/settings/cluster-maintenance-window"'), 1);
});

test("narrowGroupNav__listsBothGroupsWithCountsAndNoItems", () => {
  const html = renderSettingsPage(savedSettingsPage, { narrow: true, group: null });
  assert.ok(html.includes("data-group-nav"), "窄窗未给出分组导航");
  assert.ok(html.includes('data-group-link="cluster"'), "分组导航缺集群组");
  assert.ok(html.includes('data-group-link="node"'), "分组导航缺节点组");
  assert.equal(countOf(html, "data-group-link="), 2, "分组导航列出的组数与投影不符");
  assert.ok(html.includes('集群组<span class="group-count">9 项</span>'), "集群组计数不符");
  assert.ok(html.includes('节点组<span class="group-count">11 项</span>'), "节点组计数不符");
  assert.equal(html.includes('<article class="setting-item"'), false, "分组列表仍渲染了组内条目");
});

test("narrowGroupView__showsOnlyThatGroupAndABackControl", () => {
  const cluster = renderSettingsPage(savedSettingsPage, { narrow: true, group: "cluster" });
  assert.match(cluster, /data-action="group-back"/, "组内视图没有返回分组的入口");
  assert.ok(cluster.includes("返回分组"));
  assert.ok(cluster.includes('data-group="cluster"'));
  assert.equal(cluster.includes('data-group="node"'), false, "窄窗一次显示了两个组");
  assert.equal(countOf(cluster, '<article class="setting-item"'), 9);
  assert.ok(valueOf(cluster, "cluster-maintenance-window").includes(WINDOW), "进入集群组后未读到当前值");

  const node = renderSettingsPage(savedSettingsPage, { narrow: true, group: "node" });
  assert.ok(node.includes('data-group="node"'));
  assert.equal(node.includes('data-group="cluster"'), false, "节点组视图仍渲染了集群组");
  assert.equal(countOf(node, '<article class="setting-item"'), 11);
});

test("narrowUnknownGroup__fallsBackToTheGroupList", () => {
  const html = renderSettingsPage(savedSettingsPage, { narrow: true, group: "other" });
  assert.ok(html.includes("data-group-nav"), "未知分组没有回退到分组列表");
  assert.equal(html.includes('<article class="setting-item"'), false, "未知分组仍渲染了条目");
});

test("memberProjection__rendersAllItemsWithoutAnyEntryOrAction", () => {
  const html = renderSettingsPage(memberSettingsPage);
  assert.equal(countOf(html, '<article class="setting-item"'), 20);
  assert.equal(countOf(html, 'data-form="item"'), 0);
  assert.equal(countOf(html, "data-entry"), 0);
  assert.equal(countOf(html, "data-action-id"), 0);
  assert.equal(countOf(html, "data-page-actions"), 0);

  const window = articleOf(html, "cluster-maintenance-window");
  assert.match(window, /data-readonly/);
  assert.ok(window.includes("当前角色只读，无修改入口"), "Member 的策略项未说明只读");
  assert.ok(window.includes(WINDOW), "Member 读取不到策略的当前值");
});

test("readOnlyPage__rendersThePageMarkerAndSuppressesActions", () => {
  const page = clone(savedSettingsPage);
  page.readOnly = true;
  page.readOnlyReason = "仅维护模式可写";
  page.banner = { message: "<b>维护中</b>" };

  const html = renderSettingsPage(page);
  assert.ok(html.includes("data-page-readonly"), "只读页缺少页面标记");
  assert.ok(html.includes("只读：仅维护模式可写"), "只读页缺少原因");
  assert.ok(html.includes("&lt;b&gt;维护中&lt;/b&gt;"), "横幅未按文本转义");
  assert.equal(html.includes("data-page-actions"), false, "只读页仍渲染了维护操作");

  const defaulted = clone(savedSettingsPage);
  defaulted.readOnly = true;
  delete defaulted.readOnlyReason;
  assert.ok(renderSettingsPage(defaulted).includes("只读：本页只提供读取"));
});

test("unconfiguredOptionalValue__rendersAsUnconfiguredWithAnEmptyInput", () => {
  const html = renderSettingsPage(unwrittenSettingsPage);
  const window = articleOf(html, "cluster-maintenance-window");
  assert.equal(valueOf(html, "cluster-maintenance-window"), "未配置", "未写入的窗口没有标为未配置");
  assert.ok(window.includes('<input type="text" name="value" value="">'), "未写入的窗口没有留出空的编辑框");
  assert.match(window, /data-source="database"/);
  assert.equal(window.includes("data-reason"), false, "可写的窗口行带上了只读原因");
});

test("nodeConfigurationReason__appearsOnceInTheReadOnlyRow", () => {
  const html = renderSettingsPage(savedSettingsPage);
  const article = articleOf(html, "node-level-configuration");
  assert.equal(countOf(article, NODE_CONFIGURATION_REASON), 1, "只读行把同一个原因显示了两次");
  assert.match(article, /data-modifiable="false"/);
  assert.equal(article.includes("data-form"), false, "只读行给出了表单入口");
  assert.equal(article.includes("data-entry"), false, "只读行给出了入口按钮");
  assert.ok(valueOf(html, "node-level-configuration").startsWith("不可用："), "只读行未说明不可读");
});

test("staleItem__rendersTheStaleMarker", () => {
  const page = clone(savedSettingsPage);
  const item = page.items.find((candidate) => candidate.id === "cluster-version");
  item.stale = true;
  const article = articleOf(renderSettingsPage(page), "cluster-version");
  assert.ok(article.includes('data-stale'), "陈旧数据没有标记");
  assert.ok(article.includes("数据已陈旧"), "陈旧标记没有文案");
});

test("hostileValues__renderAsTextWithoutMarkup", () => {
  const page = clone(savedSettingsPage);
  page.banner = { message: '<img src=x onerror="alert(1)">' };
  page.items[0].label = '<img src=x onerror="alert(1)">';
  page.items[0].value[0].roles = ["<script>alert(1)</script>"];

  const html = renderSettingsPage(page);
  assert.equal(html.includes("<img"), false, "标签被原样注入");
  assert.equal(html.includes("<script>alert"), false, "值被原样注入");
  assert.ok(html.includes("&lt;img"), "标签未被转义");
  assert.ok(html.includes("&lt;script&gt;"), "值未被转义");
});

test("defaultPageTitle__fallsBackToTheSystemTitle", () => {
  const page = clone(savedSettingsPage);
  delete page.title;
  assert.ok(renderSettingsPage(page).includes("<h1>系统设置</h1>"));
});

test("emptyProjection__rendersASummaryWithoutGroups", () => {
  const html = renderSettingsPage({ items: [] });
  assert.equal(countOf(html, '<article class="setting-item"'), 0);
  assert.ok(html.includes('data-summary></p>'), "空投影的摘要不为空");
});

test("nonDatabaseEntry__rendersAButtonInsteadOfAForm", () => {
  const page = clone(savedSettingsPage);
  const item = page.items.find((candidate) => candidate.id === "cluster-version");
  item.source = "object";
  item.entry = { method: "PATCH", path: "/api/v1/settings/version" };
  const article = articleOf(renderSettingsPage(page), "cluster-version");
  assert.match(article, /data-entry/);
  assert.match(article, /data-method="PATCH"/);
  assert.ok(article.includes("修改"));
  assert.equal(article.includes("data-form"), false);
});

test("pageActionWithoutNodeNames__rendersAFreeTextNodeControl", () => {
  const page = clone(savedSettingsPage);
  page.items = page.items.filter((item) => !Array.isArray(item.value));
  page.actions = [
    { id: "start-node-maintenance", entry: { method: "POST", path: "/api/v1/node-maintenance?node={node}" } },
  ];
  const actions = actionsSection(renderSettingsPage(page));
  assert.ok(actions.includes('<input type="text" name="node" data-field="node" required>'));
  assert.equal(actions.includes("<select"), false, "没有节点名时仍渲染了选择框");
});

function withUsage(page, clusterUsage, nodeUsage) {
  const next = clone(page);
  for (const item of next.items) {
    if (item.id === "cluster-usage") item.value = clusterUsage;
    if (item.id === "node-usage") item.value = nodeUsage;
  }
  return next;
}

test("usageFullSamples__rendersClusterTotalAndEveryNodesSample", () => {
  const html = renderSettingsPage(
    withUsage(
      savedSettingsPage,
      {
        available: true,
        used: { cpu: "3", memory: "3Gi" },
        nodes: [
          { name: "node-a", used: { cpu: "1", memory: "1Gi" } },
          { name: "node-b", used: { cpu: "2", memory: "2Gi" } },
        ],
      },
      {
        available: true,
        nodes: [
          { name: "node-a", cpu: "1", memory: "1Gi" },
          { name: "node-b", cpu: "2", memory: "2Gi" },
        ],
      },
    ),
  );
  const cluster = articleOf(html, "cluster-usage");
  const node = articleOf(html, "node-usage");
  assert.ok(cluster.includes("used=cpu=3；memory=3Gi"), "集群用量未给出合计");
  const clusterCapacity = articleOf(html, "cluster-allocatable");
  assert.ok(clusterCapacity.includes("allocatable=cpu=6；memory=12Gi"), "完整样本时集群容量不可读");
  const nodeCapacity = articleOf(html, "node-allocatable");
  assert.ok(nodeCapacity.includes("node-a：cpu=4；memory=8Gi"), "完整样本时 node-a 容量不可读");
  assert.ok(nodeCapacity.includes("node-b：cpu=2；memory=4Gi"), "完整样本时 node-b 容量不可读");
  assert.equal(clusterCapacity.includes("不可用"), false, "完整样本时集群容量被标成不可用");
  assert.equal(nodeCapacity.includes("不可用"), false, "完整样本时节点容量被标成不可用");
  assert.ok(cluster.includes("name=node-a；used=cpu=1；memory=1Gi"), "集群用量未给出 node-a 样本");
  assert.ok(cluster.includes("name=node-b；used=cpu=2；memory=2Gi"), "集群用量未给出 node-b 样本");
  assert.ok(node.includes("name=node-a；cpu=1；memory=1Gi"), "节点用量未给出 node-a 样本");
  assert.ok(node.includes("name=node-b；cpu=2；memory=2Gi"), "节点用量未给出 node-b 样本");
  assert.equal(cluster.includes("不可用"), false, "完整样本被标成不可用");
  assert.equal(node.includes("不可用"), false, "完整样本被标成不可用");
});

const usageStates = [
  {
    name: "empty sample set",
    reason: "资源指标缺少节点样本：node-a, node-b",
  },
  {
    name: "one node sample missing",
    reason: "资源指标缺少节点样本：node-b",
  },
  {
    name: "no metric source",
    reason: "发行版没有接入资源指标来源，KOS 不采集节点用量",
  },
];

for (const state of usageStates) {
  test(`usageUnavailable__rendersReasonOnBothLevelsAndNeverCapacityAsUsage (${state.name})`, () => {
    const html = renderSettingsPage(
      withUsage(
        savedSettingsPage,
        { available: false, reason: state.reason },
        { available: false, reason: state.reason },
      ),
    );
    for (const id of ["cluster-usage", "node-usage"]) {
      const article = articleOf(html, id);
      assert.equal(valueOf(html, id), `不可用：${state.reason}`, `${id} 的可见值必须只显示对应原因`);
      for (const field of ["cpu=", "memory=", "used=", "nodes=", "allocatable="]) {
        assert.equal(article.includes(field), false, `${id} 在不可用时带出了 ${field}`);
      }
    }
    const clusterCapacity = articleOf(html, "cluster-allocatable");
    assert.ok(clusterCapacity.includes("allocatable=cpu=6；memory=12Gi"), "集群 CPU/内存容量在用量不可用时不可读");
    assert.equal(clusterCapacity.includes("不可用"), false, "集群容量被标成不可用");
    const nodeCapacity = articleOf(html, "node-allocatable");
    assert.ok(nodeCapacity.includes("node-a：cpu=4；memory=8Gi"), "node-a 容量在用量不可用时不可读");
    assert.ok(nodeCapacity.includes("node-b：cpu=2；memory=4Gi"), "node-b 容量在用量不可用时不可读");
    assert.equal(nodeCapacity.includes("不可用"), false, "节点容量被标成不可用");
  });
}

test("narrowNodeGroup__keepsBothNodeCapacitiesWhileNamingTheMissingSample", () => {
  const html = renderSettingsPage(savedSettingsPage, { narrow: true, group: "node" });
  const capacity = articleOf(html, "node-allocatable");
  assert.notEqual(capacity, "", "窄窗节点组没有渲染容量行");
  assert.equal(
    valueOf(html, "node-allocatable"),
    "node-a：cpu=4；memory=8Gi；node-b：cpu=2；memory=4Gi",
    "窄窗没有保留两个节点的真实容量",
  );
  assert.equal(capacity.includes("不可用"), false, "窄窗容量行被标成不可用");

  assert.equal(
    valueOf(html, "node-usage"),
    `不可用：${MISSING_SAMPLE_REASON}`,
    "窄窗用量行没有只显示缺样本原因",
  );
  const usage = articleOf(html, "node-usage");
  for (const field of ["cpu=", "memory=", "used=", "nodes=", "allocatable="]) {
    assert.equal(usage.includes(field), false, `窄窗用量行带出了 ${field}`);
  }
});

test("formatValue__rendersAvailableSamplesAsKeyValues", () => {
  const rendered = formatValue({
    available: true,
    used: { cpu: "3", memory: "3Gi" },
    nodes: [{ name: "node-a", used: { cpu: "1", memory: "1Gi" } }],
  });
  assert.equal(rendered.includes("不可用"), false, "可用样本被渲染为不可用");
  assert.ok(rendered.includes("used=cpu=3；memory=3Gi"), "可用样本未给出集群键值");
  assert.ok(rendered.includes("name=node-a；used=cpu=1；memory=1Gi"), "可用样本未给出节点键值");
});

test("narrowGroupReentry__readsTheSameCurrentValueFromTheSameProjection", () => {
  const list = renderSettingsPage(savedSettingsPage, { narrow: true, group: null });
  assert.notEqual(list.indexOf('data-group-link="cluster"'), -1, "分组列表没有集群组入口");

  const entered = renderSettingsPage(savedSettingsPage, { narrow: true, group: "cluster" });
  assert.equal(valueOf(entered, "cluster-maintenance-window"), WINDOW, "进入集群组后未读到当前值");

  // The back control returns to the list; entering the same group again reads
  // the same value from the one projection the page was read with (C-73).
  const back = renderSettingsPage(savedSettingsPage, { narrow: true, group: null });
  assert.equal(back.includes("cluster-maintenance-window"), false, "返回分组后仍渲染了组内条目");
  const reentered = renderSettingsPage(savedSettingsPage, { narrow: true, group: "cluster" });
  assert.equal(valueOf(reentered, "cluster-maintenance-window"), WINDOW, "返回后重新进入未读到当前值");
});
