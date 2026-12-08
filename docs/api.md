# API 与数据约定

[返回 README](../README.md)

接口与前端由同一个 Go 服务提供。除健康检查、注册配置及认证入口外，业务接口需要登录；账本接口还会校验当前用户的成员身份。

## 认证与响应格式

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


## 金额、日期与并发更新

1. 所有金额用 BIGINT 整数分；`amount_base_minor = round_half_up(amount_minor * fx_rate_micros / 1000000)`。后端用大整数中间运算，前端从十进制字符串解析分。每笔原币/本位币上限 1e12 分（100 亿元）；汇率最多 6 位小数。本位币汇率必须为 1。
2. 所有汇总/统计只使用 `amount_base_minor`；仅 EXPENSE 和 INCOME 参与，TRANSFER 排除。
3. 所有日期聚合/过滤使用 `day`（YYYY-MM-DD）。`occurred_at` 是发生时刻，`created_at` 是写入时间，两者都不作为统计日期。后端六项汇总中的「今天」和「本月」使用 Asia/Shanghai。
4. `deleted_at` 非空的账目不出现在浏览列表和统计中；增量同步保留删除墓碑。
5. 修改必须提供 `version`；删除必须提供 `?version=N`。同版本只允许一次更新成功，失败返回 HTTP 409 / `VERSION_CONFLICT`，不会覆盖家人修改。


前端日历和统计范围使用浏览器本地日期；后端六项汇总中的“今天”“本月”固定按 `Asia/Shanghai` 计算。跨时区使用时应留意两者的日期边界，当前没有按用户配置统计时区的功能。

## 权限与认证实现

- 同一账本的成员共同查看、创建和修改账目，以及维护分类和账户；`OWNER` 额外拥有账本重命名和邀请码更换权限。
- 系统 `ADMIN` 管理用户和注册开关，但访问账本仍需具有该账本的成员身份。
- 密码使用 bcrypt；access token 使用 JWT HS256。默认有效期 24 小时，可通过 `ACCESS_TOKEN_HOURS` 配置。
- refresh token 通过 HttpOnly、SameSite=Strict cookie 传递，数据库仅保存 SHA-256 摘要，轮换通过事务行锁完成。
- 同邮箱连续登录失败 10 次锁定 60 分钟，状态保存在数据库中。
- 退出登录撤销当前 refresh token；已签发的 access token 在到期前有效。停用用户会立即阻止其后续认证请求。

## 数据表

建表 SQL 位于 [`db/schema.sql`](../db/schema.sql)，GORM 模型位于 [`internal/model/models.go`](../internal/model/models.go)。正常启动会自动迁移表结构。

| 表 | 用途 |
| --- | --- |
| `users` | 用户、角色与停用状态 |
| `refresh_tokens` | refresh token 摘要及轮换状态 |
| `ledgers` | 账本、本位币与邀请码 |
| `members` | 账本成员及角色 |
| `categories` | 按账本隔离的分类，支持软删除 |
| `accounts` | 账本账户及预留同步字段 |
| `entries` | 收支、转账、版本与软删除状态 |
| `attachments` | 附件元数据预留，当前没有上传接口 |
| `system_settings` | 系统设置 |
| `login_attempts` | 登录失败次数与锁定期限 |

转账在 `account_id` 保存转出账户，在 `meta.to_account_id` 保存转入账户，两者必须属于同一账本且不同。转账不计入收支统计。账户当前仅提供手动管理，不连接银行，也不自动对账。

导入其他系统的数据需要自行完成字段映射、账本与成员归属、分类及账户 ID 重映射；当前没有自动迁移工具。请先在独立测试数据库中验证。
