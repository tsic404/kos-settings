// Projection shapes the control plane answers for the two browser pages,
// trimmed to the session's role the way the rendered pages judge them
// (SETTINGS-C-1, SETTINGS-C-36, KOSD-C-59). They mirror the projection the
// control plane serves without importing the old fixtures, so a unit case owns
// its own data.

export const OBSERVED_AT = "2026-03-01T12:00:00Z";
export const WINDOW = "Sun 02:00-04:00,Wed 01:00-02:30";
export const OBSERVED_REASON = "该项由 kos-settings 按集群事实读取，用户不能修改";
export const NODE_CONFIGURATION_REASON = "该项是节点主机的配置（如资源预留），不在对象模型内，KOS 不提供读取或修改";
export const MISSING_SAMPLE_REASON = "资源指标缺少节点样本：node-b";
export const DATABASE_REASON = "控制面数据库不可用，成员与角色暂不可读";

const WINDOW_ENTRY = { method: "PUT", path: "/api/v1/settings/cluster-maintenance-window" };
const MEMBER_ENTRY = { method: "PUT", path: "/api/v1/accounts/{username}" };
const VISIBILITY_ENTRY = { method: "PUT", path: "/api/v1/resources/Application/{name}?namespace={namespace}" };
const OWNER_ENTRY = { method: "PUT", path: "/api/v1/resources/{kind}/{name}?namespace={namespace}" };

const CLUSTER_CAPACITY = { cpu: "6", memory: "12Gi" };
const NODE_CAPACITY = [
  { name: "node-a", cpu: "4", memory: "8Gi" },
  { name: "node-b", cpu: "2", memory: "4Gi" },
];

function settingsItem({ id, label, source, value, action = "", entry, reason = OBSERVED_REASON }) {
  return {
    id,
    label,
    source,
    value,
    observedAt: OBSERVED_AT,
    stale: false,
    action,
    reason,
    ...(entry ? { entry } : {}),
  };
}

// buildSettingsPage renders the twenty items SETTINGS-C-36 declares for one
// maintenance-window value, in the cluster-then-node order the page keeps.
export function buildSettingsPage(windowValue) {
  return {
    id: "settings",
    title: "系统设置",
    location: "panel",
    requiredRole: "",
    readOnly: false,
    readOnlyReason: "",
    sources: ["object", "computed", "database", "metric", "read"],
    items: [
      settingsItem({
        id: "cluster-nodes-and-roles",
        label: "节点与角色",
        source: "object",
        value: [
          { name: "node-a", roles: ["control-plane"] },
          { name: "node-b", roles: ["worker"] },
        ],
      }),
      settingsItem({
        id: "cluster-system-components",
        label: "系统组件",
        source: "object",
        value: [{ name: "kosd", phase: "running", health: "healthy" }],
      }),
      settingsItem({
        id: "cluster-network-and-storage",
        label: "网络与存储能力",
        source: "object",
        value: [{ name: "default", capabilities: ["Network", "Storage"] }],
      }),
      settingsItem({ id: "cluster-version", label: "集群版本", source: "computed", value: { version: "v1.1.0" } }),
      settingsItem({
        id: "cluster-capabilities",
        label: "已装能力",
        source: "object",
        value: [{ provider: "default", capability: "Network", version: "v1" }],
      }),
      settingsItem({ id: "cluster-health", label: "集群健康", source: "computed", value: { health: "healthy", reasons: [] } }),
      settingsItem({
        id: "cluster-maintenance-window",
        label: "集群级策略（维护窗口）",
        source: "database",
        value: windowValue,
        action: "set-cluster-maintenance-window",
        entry: WINDOW_ENTRY,
        reason: "",
      }),
      settingsItem({
        id: "cluster-allocatable",
        label: "可分配容量",
        source: "object",
        value: {
          allocatable: { ...CLUSTER_CAPACITY },
          nodes: NODE_CAPACITY.map((node) => ({
            name: node.name,
            allocatable: { cpu: node.cpu, memory: node.memory },
          })),
        },
      }),
      settingsItem({
        id: "cluster-usage",
        label: "实测用量",
        source: "metric",
        value: { available: false, reason: MISSING_SAMPLE_REASON },
      }),
      settingsItem({
        id: "node-identity",
        label: "身份与标签",
        source: "object",
        value: [
          { name: "node-a", labels: { zone: "a" } },
          { name: "node-b", labels: { zone: "b" } },
        ],
      }),
      settingsItem({
        id: "node-status",
        label: "状态",
        source: "object",
        value: [
          { name: "node-a", ready: true, schedulable: true },
          { name: "node-b", ready: true, schedulable: true },
        ],
      }),
      settingsItem({
        id: "node-scheduling-constraints",
        label: "调度约束",
        source: "object",
        value: [
          { name: "node-a", taints: [], schedulable: true },
          { name: "node-b", taints: [], schedulable: true },
        ],
      }),
      settingsItem({
        id: "node-devices",
        label: "设备清单",
        source: "object",
        value: [
          { name: "node-a", devices: 0, occupied: 0 },
          { name: "node-b", devices: 0, occupied: 0 },
        ],
      }),
      settingsItem({
        id: "node-provider-status",
        label: "节点级 Provider 状态",
        source: "object",
        value: [
          { name: "node-a", providers: [] },
          { name: "node-b", providers: [] },
        ],
      }),
      settingsItem({
        id: "node-allocatable",
        label: "可分配容量",
        source: "object",
        value: NODE_CAPACITY.map((node) => ({ ...node })),
      }),
      settingsItem({
        id: "node-usage",
        label: "实测用量",
        source: "metric",
        value: { available: false, reason: MISSING_SAMPLE_REASON },
      }),
      settingsItem({
        id: "node-maintenance-state",
        label: "不可调度状态",
        source: "object",
        value: [
          { name: "node-a", unschedulable: false },
          { name: "node-b", unschedulable: false },
        ],
      }),
      settingsItem({
        id: "node-maintenance-affected-apps",
        label: "维护受影响的应用",
        source: "computed",
        value: [
          { name: "node-a", apps: [] },
          { name: "node-b", apps: [] },
        ],
      }),
      settingsItem({
        id: "node-maintenance-origin",
        label: "维护归属",
        source: "database",
        value: [
          { name: "node-a", origin: "none" },
          { name: "node-b", origin: "none" },
        ],
      }),
      settingsItem({
        id: "node-level-configuration",
        label: "节点级配置（资源预留等）",
        source: "read",
        value: { available: false, reason: NODE_CONFIGURATION_REASON },
        reason: NODE_CONFIGURATION_REASON,
      }),
    ],
    actions: [
      { id: "set-cluster-maintenance-window", entry: WINDOW_ENTRY },
      {
        id: "start-node-maintenance",
        entry: { method: "POST", path: "/api/v1/node-maintenance?node={node}&downtime={downtime}" },
      },
      { id: "restore-node-maintenance", entry: { method: "DELETE", path: "/api/v1/node-maintenance/{node}" } },
    ],
  };
}

export const unwrittenSettingsPage = buildSettingsPage("");
export const savedSettingsPage = buildSettingsPage(WINDOW);

// memberSettingsPage is the same read trimmed to a Member: the server omits
// every entry and every action, so the window row is read-only by role.
export const memberSettingsPage = {
  ...savedSettingsPage,
  items: savedSettingsPage.items.map(({ entry: _entry, ...item }) => item),
  actions: [],
};

const MEMBERS = [
  { username: "alice", role: "Owner" },
  { username: "bob", role: "Member" },
  { username: "carol", role: "Guest", disabled: true },
];

const OWNER_VISIBILITY_ROWS = [
  { namespace: "default", name: "blog", members: [], allowGuests: true, writable: true },
  { namespace: "default", name: "shop", members: ["bob", "carol"], allowGuests: false, writable: true },
];

const MEMBER_VISIBILITY_ROWS = [
  { namespace: "default", name: "shared", members: ["bob"], allowGuests: false, writable: false },
  { namespace: "default", name: "shop", members: ["bob", "carol"], allowGuests: false, writable: true },
];

const MEMBER_ONLY_READABLE_ROWS = [
  { namespace: "default", name: "shared", members: ["bob"], allowGuests: false, writable: false },
  { namespace: "default", name: "shop", members: ["bob", "carol"], allowGuests: false, writable: false },
];

const OWNED_OBJECTS = [
  { kind: "Application", namespace: "default", name: "blog", owner: "alice" },
  { kind: "Application", namespace: "default", name: "shop", owner: "bob" },
  { kind: "Volume", namespace: "default", name: "data", owner: "alice" },
];

function usersItem({ id, label, source, value, action = "", entry, reason = "" }) {
  return {
    id,
    label,
    source,
    value,
    observedAt: OBSERVED_AT,
    stale: false,
    action,
    reason,
    ...(entry ? { entry } : {}),
  };
}

export function makeUsersPage({ visibilityRows, membersEntry, ownersEntry }) {
  return {
    id: "users",
    title: "用户",
    location: "panel",
    readOnly: false,
    sources: ["database", "object"],
    items: [
      usersItem({
        id: "users-members-and-roles",
        label: "成员与角色",
        source: "database",
        value: MEMBERS,
        action: "set-member-role",
        entry: membersEntry ? MEMBER_ENTRY : undefined,
      }),
      usersItem({
        id: "users-app-visibility",
        label: "应用可见性",
        source: "object",
        value: visibilityRows,
        action: "set-app-visibility",
        entry: VISIBILITY_ENTRY,
      }),
      usersItem({
        id: "users-app-and-volume-owners",
        label: "应用与卷所有者",
        source: "object",
        value: OWNED_OBJECTS,
        action: "transfer-owner",
        entry: ownersEntry ? OWNER_ENTRY : undefined,
      }),
    ],
    actions: [],
  };
}

export const ownerUsersPage = makeUsersPage({
  visibilityRows: OWNER_VISIBILITY_ROWS,
  membersEntry: true,
  ownersEntry: true,
});

export const memberOwnerUsersPage = makeUsersPage({
  visibilityRows: MEMBER_VISIBILITY_ROWS,
  membersEntry: false,
  ownersEntry: false,
});

export const memberUsersPage = makeUsersPage({
  visibilityRows: MEMBER_ONLY_READABLE_ROWS,
  membersEntry: false,
  ownersEntry: false,
});

export const guestUsersPage = makeUsersPage({
  visibilityRows: [{ namespace: "default", name: "blog", members: [], allowGuests: true, writable: false }],
  membersEntry: false,
  ownersEntry: false,
});

export const databaseDownUsersPage = {
  ...ownerUsersPage,
  items: ownerUsersPage.items.map((item) =>
    item.id === "users-members-and-roles"
      ? { ...item, value: { available: false, reason: DATABASE_REASON } }
      : item,
  ),
};

export const storedApplication = {
  apiVersion: "kos.gokos.dev/v1",
  kind: "Application",
  metadata: {
    name: "shop",
    namespace: "default",
    resourceVersion: "42",
    labels: { "kos.gokos.dev/managed-by": "kos" },
  },
  spec: {
    definitionRef: "shop",
    owner: "bob",
    visibility: { members: ["bob", "carol"], allowGuests: false },
  },
  status: { phase: "Ready" },
};

export function projectionOf(object) {
  return { ref: { kind: object.kind, name: object.metadata.name }, observedAt: OBSERVED_AT, stale: false, object };
}

export { MEMBER_ENTRY, VISIBILITY_ENTRY, OWNER_ENTRY, MEMBERS, OWNER_VISIBILITY_ROWS };
