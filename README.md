# kos-settings

KOS 系统应用项目：设置与成员扩展包 — 集群与节点设置、维护窗口、成员与角色入口。

- 设计：`tsic/kos-design` 仓的 `kos-settings/`（`01-scope.md`、`02-contracts.md` SETTINGS-C-36、`03-acceptance.md`）
- 设计依据：`tsic/kos-design@a641b403619efcf957e4220053e89d61ba00c8d2`
- 交付物：经 kos-sdk 打包的扩展包（KOSD-C-17、KOSD-C-18）；本产品是系统应用扩展，不是独立进程（KOSD ADR-033）

## 边界

- 设置项由扩展贡献，内核不硬编码（KOSD-C-23）；本仓的 `pkg/kossettings` 是这份声明的唯一来源。
- 不提供未声明或未安装贡献的项（KOSD-F-16）：页面与设置项随系统组件出现与消失。
- 不下发 kubeconfig 或服务账号令牌（KOSD-F-9）；产品只经控制面 API 读写，不持有集群凭据。
- 用户页（SETTINGS-C-1）在本仓交付：成员与角色（数据库源）、应用可见性、应用与卷所有者（对象源）；维护窗口的项、入口与读写用例（`SETTINGS-TC-136`）在本仓交付，窗口外拒绝的边界由 kosd 的维护发起按 KOSD-C-65 判窗（`SETTINGS-TC-137`，用例落在 `tsic404/kosd`）。

## 包布局

| 路径 | 内容 | 契约 |
|---|---|---|
| `pkg/kossettings/declaration.go` | 设置项与设置页声明：集群组与节点组的项、来源类型、动作与不可修改原因 | SETTINGS-C-36、KOSD-C-18、KOSD-C-23 |
| `pkg/kossettings/readings.go` | 设置页的读模型：按声明的来源类型读取当前值，容量与用量分开 | SETTINGS-C-36、SETTINGS-C-71、KOSD-C-53 |
| `pkg/kossettings/users.go` | 用户页的读模型：成员与角色（数据库源）、应用可见性与所有者（对象源）；数据库不可用时给出原因 | SETTINGS-C-1、KOSD-C-53、KOSD-C-59、KOSD-C-60、KOSD-C-61 |
| `assets/settings/` | 设置页前端资源：逐项渲染当前值、来源类型、入口与不可修改原因；未写入的可选项标为未配置；窄窗经分组导航逐组读取并可返回分组；维护入口只对 Owner 出现 | SETTINGS-C-36、KOSD-C-17、KOSD-C-59、SETTINGS-C-73、DASH-C-80 |
| `assets/users/` | 用户页前端资源：三项逐项渲染当前值与来源类型，写入入口按角色与行所有者给出 | SETTINGS-C-1、KOSD-C-17、KOSD-C-59 |
| `pkg/kossettings/manifest.go` | 同一份声明生成的 kos-sdk 清单：KOSD-C-18 的封闭字段集合 | SDK-C-3 |
| `pkg/kossettings/package.go` | 经 kos-sdk 打包：清单、UI 资产与包摘要 | SDK-C-4、KOSD-C-17 |
| `cmd/kos-settings-pack/` | 打包入口：写出扩展包与摘要 | KOSD-C-17 |
| `tests/acceptance/SETTINGS-TC-1/` | 用户页三项的来源、写入入口按角色与行所有者收敛、数据库不可用给原因、页面随组件消失 | SETTINGS-AC-1、SETTINGS-TC-1 |
| `tests/acceptance/SETTINGS-TC-62/` | 设置页两组的项、来源类型与修改入口 | SETTINGS-AC-31、SETTINGS-TC-62 |
| `tests/acceptance/SETTINGS-TC-135/` | 资源占用的四态：完整样本、空样本集、缺一个节点样本、未接入指标源；容量在四态都可读，页面把不可用的用量项渲染成原因且不带用量 | SETTINGS-AC-64、SETTINGS-TC-135 |
| `tests/acceptance/SETTINGS-TC-139/` | 维护窗口未配置→保存→读回、缺样本时容量可读且用量给原因、只读行给原因、窄窗返回分组后仍读到当前值、Member 的可见性行按所有者可写（Go 读模型与浏览器渲染两半） | SETTINGS-AC-66、SETTINGS-TC-139 |
| `tests/acceptance/SETTINGS-TC-138/` | 来源类型唯一：对象源随对象、数据库源随数据库、不可用给原因 | SETTINGS-AC-31、SETTINGS-TC-138 |
| `tests/acceptance/KOSD-TC-155/` | 单独装载、卸载与重装；包结构与摘要；其余产品与内核对象不受影响 | KOSD-AC-72、KOSD-TC-155 |

设置页是服务端数据投影（KOSD-C-22、KOSD-C-53）：页面外壳按声明的来源类型读取每一项，本仓提供声明、读模型与页面资源。
前端资源位于 `assets/settings/`，按 `assets/<path>` 入包并计入摘要：`index.html` 是入口文档，`app.js` 读取页面投影并提交声明的写入，`render.js` 逐项渲染当前值、来源类型、入口与不可修改原因，`settings.css` 提供样式。
窄窗（≤720px）把两组收成分组导航：列表列出投影里的每组与项数，进入一组只渲染该组，返回分组后重新进入仍读到同一次读取的当前值（SETTINGS-C-73、DASH-C-80）。未写入的可选项在行上标为未配置，不当作缺少数据。
入口按投影裁剪：Owner 的投影带维护窗口写入与维护发起/恢复入口，Member 的投影不带任何 action 或 entry，页面因此只读且无入口（KOSD-C-59）。
用户页（SETTINGS-C-1）由 `users` 页承接：`pkg/kossettings/users.go` 按声明的来源读取三项，前端资源位于 `assets/users/`，逐行渲染账号、可见性与所有者，并只对会话可写的行给出写入表单。
用户页的写入入口按角色与行判定：账号与角色、所有者转移只由 Owner 写（KOSD-C-59、KOSD-C-60），页面只对 Owner 给出这两项的入口；应用可见性按行所有者判定（KOSD-C-59），Member 只在自己拥有的应用行看到入口，Guest 与其余行按只读显示。两项对象源都按会话的可见性谓词裁剪（KOSD-C-53）。
可见性行的成员一栏每行一个登录名，登录名内的顿号、空格与逗号原样保留；回填与保存是同一个分隔符，逐名不变。

## 构建与测试

```sh
make lint        # gofmt 检查 + go vet + 前端模块语法检查
make test        # 单元与验收用例（Go 与 Node）
make acceptance  # 只跑 tests/acceptance/（Go 与 Node），-v
make pack        # 写出 dist/kos-settings.tar 与 dist/kos-settings.tar.digest
```

`make pack` 读 `assets/`（缺失即无 UI 资产）、校验声明、生成包与 `sha256:<hex>` 摘要；同一清单与资产总是产出同一结构与同一摘要。

## 声明要点

- 设置贡献一项：集群级维护窗口（集群作用域、用户写者、可修改），写入口为 `/api/v1/settings/cluster-maintenance-window`（SETTINGS-C-72）。
- 维护窗口的值是一周内允许发起维护的时段，写作 `<周几> HH:MM-HH:MM`（UTC），多个时段以逗号分隔，例如 `Sun 02:00-04:00,Wed 01:00-02:30`；未写入时值为空，维护发起不设时间限制。
- 设置页 20 项：集群组 9 项、节点组 11 项，逐项一个来源类型（object / computed / database / metric / read）。
- 可分配容量与实测用量是两项：容量读节点对象，用量读指标源；用量仅在样本覆盖全部节点时给出，其余状态标为不可用并给出原因（SETTINGS-C-71）。
- 节点级配置（资源预留等）不在对象模型内，列为不可修改项并给出原因。
- 维护发起与恢复入口只对 Owner 出现（KOSD-C-59）。
