# 家庭账本 · Go 家庭共享版

面向 2–6 人的家庭共享记账应用。Go + Gin + GORM，Vue 3 + Vant 4 + Vite，MySQL 8.x。前端构建后由 Go 服务同源提供，手机浏览器直接使用。

## 启动

首次生成本机独有的配置（需要 Docker Compose v2、openssl）：

```sh
./scripts/init-env.sh
```

之后一条命令启动 app + mysql：

```sh
docker compose up -d
```

访问 `http://localhost:18080`，NAS 上使用 `http://NAS_IP:18080`。镜像包含 amd64 / arm64，Compose 默认从 Docker Hub 拉取 `stevensign/family-ledger:1.2.0`。从源码构建使用 `docker compose up -d --build`。

没有默认账号或默认密码。**首次注册者自动成为 ADMIN**，后续注册者为 USER；注册时建立「昵称的账本」、15 个生活分类和现金/微信/支付宝/银行卡账户。默认允许注册，管理员可在设置中关闭。

MySQL 使用命名卷 `family-ledger_mysql_data`。普通 `docker compose down`、重启、重建 app 都不会删除数据。不要使用 `docker compose down -v`，它会删除数据库卷。数据库端口默认不发布到宿主机。

健康检查：`GET /api/health` 会检查 MySQL 连接。

## 复用已有 MySQL（飞牛）

用数据库管理员在现有 MySQL 8.x 中新建独立库与专用用户，替换下方密码：

```sql
CREATE DATABASE family_ledger CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER 'family_ledger'@'%' IDENTIFIED BY '独立的随机强密码';
GRANT ALL PRIVILEGES ON family_ledger.* TO 'family_ledger'@'%';
```

在 `.env` 中增加：

```dotenv
DATABASE_DSN=family_ledger:独立的随机强密码@tcp(192.168.31.6:3306)/family_ledger?charset=utf8mb4&parseTime=true&loc=UTC
```

然后使用单 app 服务连接已有数据库：

```sh
docker compose -f docker-compose.external.yml up -d
```

原 MySQL 的持久化目录继续承担存储。app 本身无状态，配置中的 JWT_SECRET 应长期保持不变。无需复制或重置旧 SR 应用数据。

`db/schema.sql` 是完整 MySQL 8 建表 SQL，可用于空库手动初始化；正常启动会自动执行 GORM 迁移并初始化系统设置，无需重复导入。上线升级前应备份数据库，自动迁移不能替代数据备份。

## 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| JWT_SECRET | 无 | 必填，至少 16 字节；建议随机 32 字节以上。缺失或过短直接启动失败 |
| DATABASE_DSN | 无 | Go MySQL DSN；必须设置 parseTime=true，建议 loc=UTC、utf8mb4 |
| ACCESS_TOKEN_HOURS | **24** | access token 有效小时数，1–8760；改动对新签发 token 生效 |
| REFRESH_TOKEN_DAYS | 30 | refresh token 有效天数，1–365，每次轮换续期 |
| COOKIE_SECURE | false | 局域网 HTTP 使用 false；HTTPS 反向代理部署设为 true |
| APP_PORT | 18080 | Compose 的宿主机 Web 端口 |
| APP_IMAGE | stevensign/family-ledger:1.2.0 | Compose 镜像 |
| MYSQL_PASSWORD | 无 | 标准双服务 Compose 的应用数据库密码 |
| MYSQL_ROOT_PASSWORD | 无 | 标准双服务 Compose 的数据库 root 密码 |
| LISTEN_ADDR | :8080 | Go HTTP 监听地址 |
| WEB_DIR | web/dist | 前端产物目录，容器固定 `/app/web/dist` |
| GIN_MODE | 容器 release | 本地开发可不设置 |

不要使用共享的示例密钥。`scripts/init-env.sh` 只在 `.env` 不存在时生成配置，不会覆盖已有配置。凭据文件不进入镜像或源码压缩包。

## 界面

1.1.0 对照原 SR 小账本的实际页面实现：蓝色六项汇总卡、日期分组账单、文字分类网格、成员与分类横向条形图，以及「明细 / 记一笔 / 统计 / 我的」四栏导航。保留新应用名称「家庭账本」。

搜索与筛选从明细右上角打开；创建或加入账本可点顶部账本名称，或从「我的 → 切换 / 加入」进入。记账日期使用日历点选，页面明确标注按记账日期统计。

## 功能与交互

- 认证：bcrypt 密码；JWT HS256 access；HttpOnly、SameSite=Strict 的 refresh cookie；数据库仅保存 refresh 的 SHA-256 摘要；轮换在事务行锁中完成，旧 token 立即失效。
- 登录失败：同邮箱连续失败 10 次，锁定 60 分钟；失败次数及到期时间保存在 MySQL，重启不能绕过。成功登录清零。
- 账本：创建、六位邀请码加入、成员列表、所有者重命名/更换邀请码，最多六人。邀请码排除 0/O/1/I。普通成员也可共同维护分类、账户和账目；系统 ADMIN 不会绕过账本成员权限。
- 记账：支出、收入、转账；成员作为付款/收款人；日历点选记账日期；原币金额和汇率；备注；就地快速新建分类；未提交的新记录草稿保存在当前浏览器，按用户与账本隔离。
- 防抖：搜索 300ms，分类成员筛选 250ms；快速切换筛选时忽略过期响应；提交、删除、登录、创建/加入账本等异步操作使用同步进行中锁及 loading 按钮，连续点击复用当前操作。
- 明细：按 day 倒序分组，组内 occurred_at 倒序、id 倒序；游标分页、手机下拉刷新/左滑编辑删除；桌面提供编辑删除按钮；搜索备注、成员/类型筛选、日历日期范围；六项汇总卡片。
- 统计：本月、上月、近30天、自定义（每次最多367天）；期间收支及结余；成员支出条形可点击，查看同账本、同日期范围内该付款人的支出明细（支持分页），返回统计保留时间与成员选择；分类占比可按家人筛选，显示统计对象与其支出合计，占比分母为该人的支出；该筛选只影响分类区块；每日收支柱形，点击查看具体值。
- 分类：15 个家庭生活预置分类；新增、图标、颜色、排序、编辑、软删除。统计保留已删分类的历史名称。
- 账户：手动账户新增、编辑、排序、软删除。转账在 `account_id` 保存转出账户，在 `meta.to_account_id` 保存转入账户，两个账户必须属于同一账本且不同；转账不计入收入或支出。账户同步字段预留，当前不连接银行，也不做自动余额对账。
- 管理：用户列表、停用/启用、注册开关；禁止停用自己。停用用户会撤销 refresh token，后续 access 请求也即时拒绝。

## 不可变的业务口径

1. 所有金额用 BIGINT 整数分；`amount_base_minor = round_half_up(amount_minor * fx_rate_micros / 1000000)`。后端用大整数中间运算，前端从十进制字符串解析分。每笔原币/本位币上限 1e12 分（100 亿元）；汇率最多 6 位小数。本位币汇率必须为 1。
2. 所有汇总/统计只使用 `amount_base_minor`；仅 EXPENSE 和 INCOME 参与，TRANSFER 排除。
3. 所有日期聚合/过滤使用 `day`（YYYY-MM-DD）。`occurred_at` 是发生时刻，`created_at` 是写入时间，两者都不作为统计日期。默认「今天」和本月口径使用 Asia/Shanghai。
4. `deleted_at` 非空的账目不出现在浏览列表和统计中；增量同步保留删除墓碑。
5. 修改必须提供 `version`；删除必须提供 `?version=N`。同版本只允许一次更新成功，失败返回 HTTP 409 / `VERSION_CONFLICT`，不会覆盖家人修改。

## REST API

统一返回：

```json
{"code":"OK","message":"成功","data":{}}
```

错误示例：

```json
{"code":"VERSION_CONFLICT","message":"这笔记录已被家人修改，请刷新后重试","data":null}
```

认证头为 `Authorization: Bearer <access_token>`。refresh cookie 由浏览器自动携带，不暴露给 JavaScript。前端 access token 仅保存在内存；刷新页面通过 refresh cookie 恢复会话。并发 401 共用一个刷新 Promise，迟到的 401 复用已刷新的 access token。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | /api/health | 数据库健康检查 |
| GET | /api/auth/config | 注册开关 |
| POST | /api/auth/register | email / display_name / password |
| POST | /api/auth/login | email / password |
| POST | /api/auth/refresh | 轮换 refresh，返回新 access |
| POST | /api/auth/logout | 撤销当前 refresh 并清 cookie |
| GET | /api/auth/me | 当前用户 |
| GET / POST | /api/ledgers | 列出 / 创建 |
| POST | /api/ledgers/join | invite_code 加入 |
| PATCH | /api/ledgers/:ledger | OWNER 重命名 |
| POST | /api/ledgers/:ledger/invite/rotate | OWNER 更换邀请码 |
| GET | /api/ledgers/:ledger/members | 成员列表 |
| GET / POST | /api/ledgers/:ledger/categories | 分类列表 / 新建 |
| PUT / DELETE | /api/ledgers/:ledger/categories/:id | 编辑 / 软删 |
| GET / POST | /api/ledgers/:ledger/accounts | 账户列表 / 新建 |
| PUT / DELETE | /api/ledgers/:ledger/accounts/:id | 编辑 / 软删 |
| GET / POST | /api/ledgers/:ledger/entries | 游标列表 / 新建 |
| PUT / DELETE | /api/ledgers/:ledger/entries/:id | 乐观锁更新 / 软删 |
| GET | /api/ledgers/:ledger/summary | 六项汇总 |
| GET | /api/ledgers/:ledger/statistics?from=YYYY-MM-DD&to=YYYY-MM-DD | 按记账日期统计 |
| GET | /api/admin/users | 用户列表（最多500条，满足家庭场景） |
| PATCH | /api/admin/users/:id | disabled 布尔值 |
| GET / PUT | /api/admin/settings | registration_enabled 布尔值 |

列表参数：`limit=1..200`（默认50）、`cursor`、`from`、`to`、`q`（备注）、`paid_by_user_id`、`type`（`EXPENSE` / `INCOME` / `TRANSFER`，不传为全部）。

统计参数：`from`、`to` 必填；可选 `category_paid_by_user_id`，必须是当前账本成员，不传表示全部家人。响应的 `category_expense` 是分类占比的分母，`category_paid_by_user_id` 为当前统计对象（0 表示全部家人）。此参数只过滤 `categories`，期间总额、成员对比与每日趋势仍为整个账本。

- 浏览：默认 `mode=browse&order=desc`。游标为 `(day, occurred_at, id)`，与展示排序一致；否则只用 updated_at 分页会漏读按日期排序的记录。
- 同步：`mode=sync&order=asc` 或 `desc`。严格使用 `(updated_at, id)` 组合游标，包含软删除记录。响应有 `items`、`has_more`、`next_cursor`，以及即使最后一页也可保存的 `checkpoint`。下一轮增量同步以 checkpoint 作为 cursor，筛选条件和方向须一致。
- 游标携带账本、模式、方向、筛选摘要，不能跨账本/筛选复用。活跃账目在浏览期间修改日期时，应下拉刷新重新排序；同步方按 id/version 合并。

常用错误码：`INVALID_INPUT`、`INVALID_RANGE`、`INVALID_CURSOR`、`INVALID_CREDENTIALS`、`UNAUTHORIZED`、`REFRESH_EXPIRED`、`LOGIN_LOCKED`、`EMAIL_EXISTS`、`REGISTRATION_CLOSED`、`NOT_A_MEMBER`、`OWNER_REQUIRED`、`ADMIN_REQUIRED`、`LEDGER_FULL`、`VERSION_REQUIRED`、`VERSION_CONFLICT`。

## 结构与迁移兼容

```text
cmd/server/         入口与优雅关闭
internal/config/    环境变量校验
internal/model/     GORM / MySQL 数据模型
internal/app/       Gin 路由、认证、账本、记账、统计
pkg/money/          整数金额换算
web/src/            Vue 3 / Vant 4 界面
web/tests/          Playwright 浏览器验收
scripts/            环境初始化
db/schema.sql      MySQL 8 建表 SQL
```

保留用户提供的所有表与字段。为实现家庭间分类隔离，`categories` 额外增加 `ledger_id`；迁移旧数据时需要按账本复制/归属分类并重映射 entry.category_id。增加 `login_attempts` 表存储登录失败锁定。`attachments` 表及账户的 provider 字段完整预留；本版本未提供附件上传或银行接入功能。旧 SR 小账本数据迁移不在本次执行范围内，不会修改旧应用数据库。

## 本地开发与测试

Go 1.24+、Node 22.12+、MySQL 8.x。

```sh
cd web
npm ci
npm run build
cd ..
export DATABASE_DSN='family_ledger:password@tcp(127.0.0.1:3306)/family_ledger?charset=utf8mb4&parseTime=true&loc=UTC'
export JWT_SECRET='replace-with-a-random-secret-at-least-16-bytes'
go run ./cmd/server
```

前端热更新：`cd web && npm run dev`；开发代理指向 `127.0.0.1:18080`，因此 Go 开发时设置 `LISTEN_ADDR=127.0.0.1:18080`。连接其他端口可设置 `DEV_API_TARGET=http://127.0.0.1:18082 npm run dev`；代理保留 Host，以满足后端同源校验。

```sh
go test ./...
# 必须是隔离库 family_ledger_test；测试会清空这个测试库，不得指向业务库。
TEST_DATABASE_DSN='root:test-password@tcp(127.0.0.1:13316)/family_ledger_test?parseTime=true&loc=UTC' go test ./... -count=1
cd web
npm test
# 先启动本地服务，测试会注册临时账号，仅指向隔离测试实例。
npm run test:e2e
```

Playwright 默认使用本机 Chrome，覆盖 320/360/375/390/430px 手机、844×390 横屏、768px 平板及 1440px 桌面。Safari 内核测试先运行 `npx playwright install webkit`，再执行 `TEST_BROWSER=webkit npm run test:e2e`。可通过 `TEST_BASE_URL` 指定隔离测试服务。已覆盖注册、双人共享、日历、快速分类、重复提交、搜索防抖、统计、编辑删除和刷新后会话恢复；新增分类成员筛选、个人占比分母、跨页个人支出、无支出成员、返回保留筛选、迟到请求防覆盖。MySQL 集成测试验证本位币、记账日期、软删除、收入/转账排除与类型游标绑定。

## 更新与备份

固定版本镜像便于回滚，更新后只需拉取并重建 app。先备份 MySQL，再进行版本升级。

```sh
docker compose pull app
docker compose up -d app
# 标准双服务部署的数据库备份（输出含业务数据，请妥善保存）
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump -u family_ledger --single-transaction family_ledger' > family-ledger-backup.sql
```

家庭局域网可直接 HTTP；需要远程访问时使用已有 HTTPS 反向代理，并启用 COOKIE_SECURE。代理需保留原始 Host，以供同源检查。退出登录撤销 refresh；已签发的 access token 在到期前有效，停用账号则立即阻止所有请求。
