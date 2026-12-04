// The page projections the browser half of SETTINGS-TC-139 renders, shaped the
// way the control plane answers GET /api/v1/pages/settings and
// GET /api/v1/pages/users (SETTINGS-C-36, SETTINGS-C-1). Both settings groups
// arrive in one read; the window row is the database item the Owner writes; the
// node group carries capacity for two nodes while the metric source leaves one
// node out; the Member's visibility rows carry the application it owns and the
// application it may only see (SETTINGS-AC-66, SETTINGS-C-71, SETTINGS-C-72).

export const OBSERVED_AT = "2026-03-01T12:00:00Z";

// WINDOW is the legal weekly period the Owner saves, the value shape
// SETTINGS-C-72 settles on.
export const WINDOW = "Sun 02:00-04:00,Wed 01:00-02:30";

export const OBSERVED_REASON = "该项由 kos-settings 按集群事实读取，用户不能修改";
export const NODE_CONFIGURATION_REASON =
  "该项是节点主机的配置（如资源预留），不在对象模型内，KOS 不提供读取或修改";
export const MISSING_SAMPLE_REASON = "资源指标缺少节点样本：node-b";

const WINDOW_ENTRY = { method: "PUT", path: "/api/v1/settings/cluster-maintenance-window" };
const MEMBER_ENTRY = { method: "PUT", path: "/api/v1/accounts/{username}" };
const VISIBILITY_ENTRY = { method: "PUT", path: "/api/v1/resources/Application/{name}?namespace={namespace}" };
const OWNER_ENTRY = { method: "PUT", path: "/api/v1/resources/{kind}/{name}?namespace={namespace}" };

const CLUSTER_CAPACITY = { cpu: "6", memory: "12Gi" };
const NODE_CAPACITY = [
  { name: "node-a", cpu: "4", memory: "8Gi" },
  { name: "node-b", cpu: "2", memory: "4Gi" },
];

function item({ id, label, source, value, action = "", entry, reason = OBSERVED_REASON }) {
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

// settingsPage is the whole settings page for one window value: the twenty
// items SETTINGS-C-36 declares, the cluster group first, the node group second.
function settingsPage(windowValue) {
  return {
    id: "settings",
    title: "系统设置",
    location: "panel",
    requiredRole: "",
    readOnly: false,
    readOnlyReason: "",
    sources: ["object", "computed", "database", "metric", "read"],
    items: [
      item({
        id: "cluster-nodes-and-roles",
        label: "节点与角色",
        source: "object",
        value: [
          { name: "node-a", roles: ["control-plane"] },
          { name: "node-b", roles: ["worker"] },
        ],
      }),
      item({
        id: "cluster-system-components",
        label: "系统组件",
        source: "object",
        value: [{ name: "kosd", phase: "running", health: "healthy" }],
      }),
      item({
        id: "cluster-network-and-storage",
        label: "网络与存储能力",
        source: "object",
        value: [{ name: "default", capabilities: ["Network", "Storage"] }],
      }),
      item({ id: "cluster-version", label: "集群版本", source: "computed", value: { version: "v1.1.0" } }),
      item({
        id: "cluster-capabilities",
        label: "已装能力",
        source: "object",
        value: [{ provider: "default", capability: "Network", version: "v1" }],
      }),
      item({ id: "cluster-health", label: "集群健康", source: "computed", value: { health: "healthy", reasons: [] } }),
      item({
        id: "cluster-maintenance-window",
        label: "集群级策略（维护窗口）",
        source: "database",
        value: windowValue,
        action: "set-cluster-maintenance-window",
        entry: WINDOW_ENTRY,
        reason: "",
      }),
      item({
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
      item({
        id: "cluster-usage",
        label: "实测用量",
        source: "metric",
        value: { available: false, reason: MISSING_SAMPLE_REASON },
      }),
      item({
        id: "node-identity",
        label: "身份与标签",
        source: "object",
        value: [
          { name: "node-a", labels: { zone: "a" } },
          { name: "node-b", labels: { zone: "b" } },
        ],
      }),
      item({
        id: "node-status",
        label: "状态",
        source: "object",
        value: [
          { name: "node-a", ready: true, schedulable: true },
          { name: "node-b", ready: true, schedulable: true },
        ],
      }),
      item({
        id: "node-scheduling-constraints",
        label: "调度约束",
        source: "object",
        value: [
          { name: "node-a", taints: [], schedulable: true },
          { name: "node-b", taints: [], schedulable: true },
        ],
      }),
      item({
        id: "node-devices",
        label: "设备清单",
        source: "object",
        value: [
          { name: "node-a", devices: 0, occupied: 0 },
          { name: "node-b", devices: 0, occupied: 0 },
        ],
      }),
      item({
        id: "node-provider-status",
        label: "节点级 Provider 状态",
        source: "object",
        value: [
          { name: "node-a", providers: [] },
          { name: "node-b", providers: [] },
        ],
      }),
      item({
        id: "node-allocatable",
        label: "可分配容量",
        source: "object",
        value: NODE_CAPACITY.map((node) => ({ ...node })),
      }),
      item({
        id: "node-usage",
        label: "实测用量",
        source: "metric",
        value: { available: false, reason: MISSING_SAMPLE_REASON },
      }),
      item({
        id: "node-maintenance-state",
        label: "不可调度状态",
        source: "object",
        value: [
          { name: "node-a", unschedulable: false },
          { name: "node-b", unschedulable: false },
        ],
      }),
      item({
        id: "node-maintenance-affected-apps",
        label: "维护受影响的应用",
        source: "computed",
        value: [
          { name: "node-a", apps: [] },
          { name: "node-b", apps: [] },
        ],
      }),
      item({
        id: "node-maintenance-origin",
        label: "维护归属",
        source: "database",
        value: [
          { name: "node-a", origin: "none" },
          { name: "node-b", origin: "none" },
        ],
      }),
      item({
        id: "node-level-configuration",
        label: "节点级配置（资源预留等）",
        source: "read",
        value: { available: false, reason: NODE_CONFIGURATION_REASON },
        reason: NODE_CONFIGURATION_REASON,
      }),
    ],
    actions: [
      { id: "set-cluster-maintenance-window", entry: WINDOW_ENTRY },
      { id: "start-node-maintenance", entry: { method: "POST", path: "/api/v1/node-maintenance?node={node}&downtime={downtime}" } },
      { id: "restore-node-maintenance", entry: { method: "DELETE", path: "/api/v1/node-maintenance/{node}" } },
    ],
  };
}

// unwrittenSettingsPage is the page from the start: the window row exists, is
// writable, and holds no value (C-72, C-73).
export const unwrittenSettingsPage = settingsPage("");

// savedSettingsPage is the same read after the Owner saved WINDOW and the
// metric source kept covering node-a alone (C-71, C-72).
export const savedSettingsPage = settingsPage(WINDOW);

const MEMBERS = [
  { username: "alice", role: "Owner" },
  { username: "bob", role: "Member" },
  { username: "carol", role: "Guest", disabled: true },
];

// VISIBILITY_ROWS are the applications a Member may see: the one it owns and
// the one that names it, which it may read but not write (KOSD-C-59). The
// application outside its visibility is absent from the projection.
const MEMBER_VISIBILITY_ROWS = [
  { namespace: "default", name: "mine", members: [], allowGuests: false, writable: true },
  { namespace: "default", name: "shared", members: ["bob"], allowGuests: false, writable: false },
];

const OWNER_VISIBILITY_ROWS = [
  { namespace: "default", name: "mine", members: [], allowGuests: false, writable: true },
  { namespace: "default", name: "shared", members: ["bob"], allowGuests: false, writable: true },
  { namespace: "default", name: "private", members: [], allowGuests: false, writable: true },
];

const OWNED_OBJECTS = [
  { kind: "Application", namespace: "default", name: "mine", owner: "member" },
  { kind: "Application", namespace: "default", name: "shared", owner: "owner" },
  { kind: "Volume", namespace: "default", name: "data", owner: "member" },
];

// usersPage is the user page for one session: an item the role may not write
// carries its action but no entry, exactly as the control plane trims the
// projection (SETTINGS-C-1, KOSD-C-59).
function usersPage({ visibilityRows, entryByItem }) {
  return {
    id: "users",
    title: "用户",
    location: "panel",
    readOnly: false,
    sources: ["database", "object"],
    items: [
      item({
        id: "users-members-and-roles",
        label: "成员与角色",
        source: "database",
        value: MEMBERS,
        action: "set-member-role",
        entry: entryByItem.members ? MEMBER_ENTRY : undefined,
        reason: "",
      }),
      item({
        id: "users-app-visibility",
        label: "应用可见性",
        source: "object",
        value: visibilityRows,
        action: "set-app-visibility",
        entry: VISIBILITY_ENTRY,
        reason: "",
      }),
      item({
        id: "users-app-and-volume-owners",
        label: "应用与卷所有者",
        source: "object",
        value: OWNED_OBJECTS,
        action: "transfer-owner",
        entry: entryByItem.owners ? OWNER_ENTRY : undefined,
        reason: "",
      }),
    ],
    actions: [],
  };
}

// memberUsersPage is a Member's page: the visibility entry is declared for the
// role, and each row carries whether this session writes it (KOSD-C-59).
export const memberUsersPage = usersPage({
  visibilityRows: MEMBER_VISIBILITY_ROWS,
  entryByItem: { members: false, owners: false },
});

// ownerUsersPage is an Owner's page: every row and every item is writable.
export const ownerUsersPage = usersPage({
  visibilityRows: OWNER_VISIBILITY_ROWS,
  entryByItem: { members: true, owners: true },
});
