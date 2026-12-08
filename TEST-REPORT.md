# 开发与测试

[返回 README](README.md)

本文提供可重复执行的开发与测试步骤。测试结果取决于代码版本、数据库和浏览器环境，请以本次执行输出为准。

## 环境要求

- Go 1.24 或更高版本。
- Node.js 22.12 或更高版本，以及 npm。
- MySQL 8.x，使用独立的开发和测试数据库。
- 浏览器测试默认使用已安装的 Google Chrome，也可使用 Playwright WebKit。

下面的终端示例使用 POSIX Shell 语法。在 PowerShell 等环境中，请用相应的方式设置环境变量。

## 源码运行

从项目根目录安装前端依赖并构建：

```sh
cd web
npm ci
npm run build
cd ..
```

按[部署指南](DEPLOYMENT.md#连接已有-mysql)创建一个开发数据库和账号。设置数据库连接与随机签名密钥后启动 Go 服务；请替换示例 DSN 中的主机与密码：

```sh
export DATABASE_DSN='family_ledger:<开发数据库密码>@tcp(mysql.example.com:3306)/family_ledger?charset=utf8mb4&parseTime=true&loc=UTC'
export JWT_SECRET="$(openssl rand -hex 32)"
export LISTEN_ADDR='127.0.0.1:18080'
go run ./cmd/server
```

访问 [http://localhost:18080](http://localhost:18080)。源码运行不会自动加载项目中的 `.env`，需要通过进程环境传入配置。

需要前端热更新时，保留 Go 服务运行，在另一个终端执行：

```sh
cd web
npm run dev
```

打开 Vite 输出的地址。Vite 默认将 `/api` 代理到 `127.0.0.1:18080`。如果后端使用其他地址，可设置：

```sh
DEV_API_TARGET=http://127.0.0.1:18082 npm run dev
```

## 单元测试与构建

项目根目录：

```sh
go test ./...
go vet ./...
cd web
npm test
npm run build
```

未设置 `TEST_DATABASE_DSN` 时，Go 测试会跳过 MySQL 集成测试。仅单元测试通过不代表已经验证数据库功能。

## MySQL 集成测试

测试数据库名称必须为 `family_ledger_test`。**集成测试会清空该库中的业务表，请勿指向生产数据库或存有需要保留数据的实例。**

创建独立的 MySQL 测试容器，可选用任意空闲的本机端口。以下示例使用 `13316`，测试密码随机生成：

```sh
export LEDGER_TEST_PASSWORD="$(openssl rand -hex 24)"
docker run -d --name family-ledger-test-db \
  -p 127.0.0.1:13316:3306 \
  -e MYSQL_ROOT_PASSWORD="$LEDGER_TEST_PASSWORD" \
  -e MYSQL_DATABASE=family_ledger_test \
  mysql:8.4
```

等待以下命令成功，再运行测试：

```sh
docker exec -e MYSQL_PWD="$LEDGER_TEST_PASSWORD" family-ledger-test-db \
  mysqladmin -h 127.0.0.1 -u root ping
```

在项目根目录运行：

```sh
TEST_DATABASE_DSN="root:${LEDGER_TEST_PASSWORD}@tcp(127.0.0.1:13316)/family_ledger_test?parseTime=true&loc=UTC" \
  go test ./... -race -count=1
```

完成后，可删除这个专门创建的测试容器及其匿名数据卷：

```sh
docker rm -f -v family-ledger-test-db
```

## 浏览器测试

先启动一个独立测试应用实例，使用专门的测试数据库并开启注册。**浏览器测试会注册账号并写入账目，不要把 `TEST_BASE_URL` 指向生产应用。** 不要在同一个数据库上同时运行会清表的 Go 集成测试和浏览器测试。

默认测试地址为 `http://127.0.0.1:18080`，使用已安装的 Google Chrome：

```sh
cd web
npm run test:e2e
```

使用其他测试服务地址：

```sh
TEST_BASE_URL=http://127.0.0.1:18083 npm run test:e2e
```

使用 WebKit：

```sh
npx playwright install webkit
TEST_BROWSER=webkit npm run test:e2e
```

在需要额外浏览器系统依赖的环境中，按 Playwright 的安装提示补齐依赖。

默认采用 390×844 视口，相关用例还检查小屏手机、横屏、平板及桌面尺寸。浏览器引擎与触屏视口模拟不能替代真实 iPhone、Android 设备验收。

失败截图和 trace 写入 `web/test-results/`。部分用例会更新 `screenshots/` 下的演示截图；提交代码前请检查这些图片是否需要一并更新。

## 测试覆盖

| 范围 | 主要检查内容 |
| --- | --- |
| 认证与权限 | 首位管理员、账本成员权限、refresh 轮换、登录失败锁定、停用用户、注册开关 |
| 记账与金额 | 整数金额、本位币折算、记账日期、转账排除、乐观锁、软删除 |
| 查询与统计 | 游标分页、成员与分类统计、类型过滤、分类筛选不影响账本总额、无支出成员 |
| 前端流程 | 注册、共享账本、快速分类、日历、收支与转账、编辑删除、刷新恢复登录 |
| 成员统计 | 个人占比分母、点击成员查看同日期范围支出、跨页加载、返回保留筛选、迟到请求防覆盖 |
| 交互与布局 | 搜索防抖、重复提交保护、并发刷新、小屏布局、日历按钮可达性 |

## 项目结构

```text
cmd/server/          服务入口与优雅关闭
internal/config/     环境变量校验
internal/model/      GORM 数据模型
internal/app/        HTTP 接口、认证和业务逻辑
pkg/money/           整数金额换算
web/src/             Vue 页面、组件与前端单元测试
web/tests/           Playwright 浏览器测试
scripts/             配置初始化
db/schema.sql        MySQL 建表 SQL
docs/api.md          API 与数据约定
```
