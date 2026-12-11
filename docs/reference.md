# kos-settings 参考

本页承载从根 README 移出的包布局、声明字段与页面资源细节。读者入口与最短示例留在 [根 README](../README.md)。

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
| `tests/unit/` | 迁移后的单测：声明、集群与节点读模型、打包与资产、用户页、两个浏览器入口 | SETTINGS-AC-1、SETTINGS-AC-31、SETTINGS-AC-64、SETTINGS-AC-65、SETTINGS-AC-66、KOSD-AC-72 |
| `tests/integration/` | 页壳角色裁剪、安装/卸载/重装与摘要门禁、设置域写后读回等需要进程组合的证据 | SETTINGS-AC-31、SETTINGS-AC-66、KOSD-AC-72 |

## 页面资源

设置页是服务端数据投影（KOSD-C-22、KOSD-C-53）：页面外壳按声明的来源类型读取每一项，本仓提供声明、读模型与页面资源。

前端资源位于 `assets/settings/`，按 `assets/<path>` 入包并计入摘要：`index.html` 是入口文档，`app.js` 读取页面投影并提交声明的写入，`render.js` 逐项渲染当前值、来源类型、入口与不可修改原因，`settings.css` 提供样式。

窄窗（≤720px）把两组收成分组导航：列表列出投影里的每组与项数，进入一组只渲染该组，返回分组后重新进入仍读到同一次读取的当前值（SETTINGS-C-73、DASH-C-80）。未写入的可选项在行上标为未配置，不当作缺少数据。

入口按投影裁剪：Owner 的投影带维护窗口的条目动作与页级维护发起/恢复入口；Member 的投影没有可执行 entry，但条目上的 action 标识可能仍在——标识是声明，不是可执行入口（KOSD-C-59）。当前桌面会为维护窗口条目渲染「修改」控件，页级节点维护没有对应按钮；控件有无不等于后端授权。

用户页（SETTINGS-C-1）由 `users` 页承接：`pkg/kossettings/users.go` 按声明的来源读取三项，前端资源位于 `assets/users/`。

用户页的写入按角色与行声明：账号与角色、所有者转移只由 Owner 写（KOSD-C-59、KOSD-C-60）；应用可见性按行所有者判定（KOSD-C-59），所属 Member 的行为可写，投影里每行带 `writable`。注意 `assets/users/render-users.js` 的逐行表单不是当前桌面（kos-dashboard 通用 renderer，不使用 `row.writable`）的已交付行为；桌面核对以投影字段与只读值为准。两项对象源都按会话的可见性谓词裁剪（KOSD-C-53）。

可见性行的成员一栏每行一个登录名，登录名内的顿号、空格与逗号原样保留；回填与保存是同一个分隔符，逐名不变。

## 声明要点

- 设置贡献一项：集群级维护窗口（集群作用域、用户写者、可修改），写入口为 `/api/v1/settings/cluster-maintenance-window`（SETTINGS-C-72）。
- 维护窗口的值是一周内允许发起维护的时段，写作 `<周几> HH:MM-HH:MM`（UTC），多个时段以逗号分隔，例如 `Sun 02:00-04:00,Wed 01:00-02:30`；未写入时值为空，维护发起不设时间限制。
- 设置页 20 项：集群组 9 项、节点组 11 项，逐项一个来源类型（object / computed / database / metric / read）。
- 可分配容量与实测用量是两项：容量读节点对象，用量读指标源；用量仅在样本覆盖全部节点时给出，其余状态标为不可用并给出原因（SETTINGS-C-71）。
- 节点级配置（资源预留等）不在对象模型内，列为不可修改项并给出原因。
- 维护发起与恢复入口只对 Owner 出现（KOSD-C-59）。
- 验证归属：维护窗口的读写用例由本仓的 `SETTINGS-TC-136` 承载；窗口外拒绝由 kosd 的维护发起按 KOSD-C-65 判窗，`SETTINGS-TC-137` 的用例落在 `tsic404/kosd`。两者是独立用例，不能互相代替。
