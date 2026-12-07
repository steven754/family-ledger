# 验证记录

验证日期：2026-12-07（Asia/Shanghai）。

## 1.1.0 界面与 Docker 回归

- 对照 NAS 原版 1.0.7 的实际界面布局与颜色，使用现有 Vue 3 + Vant 4 重新实现；参考文件不包含在交付包中。
- 新镜像上 Chrome、WebKit 各 3 条 Playwright 用例通过，共 6 条；覆盖完整双人记账、收入/转账、账户管理，以及触屏日历与导航滚动复位。
- 320/360/375/390/430px 手机、844×390 横屏、768px 平板、1440px 桌面的四个主页面共 32 项布局检查通过；无页面横向溢出。
- Vitest 3 个用例再次通过，搜索防抖、并发 refresh 与金额解析保持正常。
- app 与 MySQL 同时重启后，账号、账本及 12345 分记录仍保留，命名卷持久化正常。
- 这是浏览器引擎和触屏视口模拟验证，未做真实 iPhone / Android 硬件验收。

## 首版后端与基础验证（后端本次未改动）

- `go test ./... -race -count=1` 通过，包括真实 MySQL 8.0 集成测试、整数金额和环境变量校验。
- `go vet ./...` 通过。
- Vitest：2 个测试文件、3 个用例通过（金额解析、300ms 防抖、8 个并发 401 只发一次 refresh）。
- Vite 生产构建通过。
- Playwright：2 条浏览器端到端用例通过，分别在本地 Go 服务及最终 Docker 镜像上执行；覆盖手机/桌面、双人共享、日历点选、分类快速新建、收入/支出/转账、账户新增删除、编辑删除、统计、页面刷新恢复登录。
- 连续三次点击记账保存仅发送一次 POST，且只生成一条账目。
- 手机 390×844 无横向溢出；桌面 1440px 布局检查通过。截图在 `screenshots/`。
- Docker app + mysql 健康检查通过。MySQL 8.4 拉取遇到停滞，因此本地 Compose 使用独立临时 override 指向已缓存的 MySQL 8.0；交付 Compose 默认仍是 MySQL 8.4。
- 同时重启 app 和 MySQL 后重新登录，原账号、账本、12345 分测试记录保留；确认使用 `family-ledger_mysql_data` 命名卷。

## 后端集成覆盖

首位管理员与默认账本；15 个预置分类；成员权限与重复加入；付款人/分类跨账本校验；整数本位币统计；day 与 occurred_at/created_at 分离；转账排除；按 day 游标翻页；VERSION_CONFLICT；软删除和同步墓碑；成员/分类/每日统计；refresh 两个并发请求只有一个成功、摘要存储；连续十次失败锁定；注册开关；停用用户即时拒绝；跨来源写请求拒绝。

## 镜像

已推送 `stevensign/family-ledger:1.1.0` 与 `latest`，两者 OCI 索引摘要：

`sha256:f769f7d0702ad0f96f450d93169dedb8c3a408b85672e6e03d9891d2dd5fd1ae`

已从 Docker Hub 读取 manifest，确认 `linux/amd64`、`linux/arm64` 均存在。

## 边界

未迁移旧 SR 小账本数据。附件和银行同步字段按要求保留，未增加附件上传或银行连接功能。

## 飞牛现场验证

- 现有 MySQL 8.4.9 的 zhangdan 库完成 10 张表迁移。
- 专用账号事务内写入/读取测试成功，测试事务回滚，不留下测试数据。
- Compose 项目 family-ledger 为 ready，app 容器为 healthy。
- 容器重启后 `/api/health` 返回 healthy，注册配置正常读取。
- 真实 NAS 地址分别以手机及桌面视口加载首页，标题为「家庭账本」，无 JavaScript 异常和横向溢出。
- 线上未注册测试用户，保留首次注册管理员入口。
- 原 Sr小账本应用和旧数据未修改；本次临时旧名称 Compose 项目及其配置目录已移除。

## 1.1.0 上线复核

- NAS 容器实际运行 stevensign/family-ledger:1.1.0，状态 healthy，接口返回数据库 healthy。
- Chrome 直接访问 NAS 的登录页，320/390/430/844/1440px 五种视口无横向溢出，无 JavaScript 异常。
- 线上 JS/CSS 资源文件摘要与已完成 Chrome/WebKit 流程测试的本机 Docker 镜像一致。
- WebKit 直连 NAS 时浏览器报告 offline，未计入线上通过；WebKit 的三条流程验收在本机 Docker 上通过。尚未在真实手机硬件上验收。
- 更新前后生产库均为 10 张表、0 用户、0 条账目；原 SR 应用保持 1.0.7 running。临时只读参考服务已清理。
