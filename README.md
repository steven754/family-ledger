# 家庭账本 · Family Ledger

一款可自行部署的家庭共享记账 Web 应用，适合情侣和 2–6 人家庭。家人各自登录、共用账本，随时查看家庭收支、每个人的支出和分类占比。

手机浏览器打开即可使用，也支持桌面浏览器。可通过 Docker 部署在 NAS、家庭服务器或云服务器上，数据保存在自己的 MySQL 数据库中。

[快速开始](#快速开始) · [部署指南](DEPLOYMENT.md) · [开发与测试](TEST-REPORT.md) · [API 文档](docs/api.md) · [Docker Hub](https://hub.docker.com/r/stevensign/family-ledger)

## 功能

| 功能 | 说明 |
| --- | --- |
| 家庭共享 | 创建多个账本，通过六位邀请码邀请家人加入，每个账本最多六人 |
| 日常记账 | 支出、收入和账户间转账；支持分类、账户、付款人、日期及备注 |
| 移动端操作 | 日历点选日期、下拉刷新、左滑编辑和删除，记账时可直接创建分类 |
| 明细筛选 | 按记账日期展示，支持备注搜索、成员、收支类型和日期范围筛选 |
| 收支统计 | 本月、上月、近 30 天或自定义范围，查看总额、家人支出、分类占比和每日趋势 |
| 个人支出 | 点击家人支出条形查看该人在同一日期范围内的支出明细，返回后保留筛选 |
| 分类占比 | 可切换全部家人或指定成员，按所选成员的支出总额计算占比 |
| 管理设置 | 分类和账户管理、用户停用与启用、注册开关 |

所有统计均按**记账日期**计算，使用折算后的本位币金额；转账不计入收入或支出。

同一账本的成员共同查看和编辑账目，适合家庭协作。不同账本通过成员权限隔离；如需单独管理个人收支，可创建独立账本。

### 界面示例

下图使用演示数据展示手机端明细页。

<img src="screenshots/mobile-entries.png" alt="手机端收支汇总与按日期分组的账单明细" width="320">

## 快速开始

需要 Docker Engine 或 Docker Desktop，以及 Docker Compose v2。预构建镜像支持 `linux/amd64` 和 `linux/arm64`；使用镜像部署无需安装 Go、Node.js 或自行编译。

### 1. 获取项目

```sh
git clone https://github.com/steven754/family-ledger.git
cd family-ledger
```

也可以通过 GitHub 的 **Code → Download ZIP** 下载并解压，然后进入项目目录。

### 2. 生成配置

在 Linux、macOS 或提供 POSIX Shell 的环境中，安装 OpenSSL 后执行：

```sh
sh scripts/init-env.sh
```

脚本会生成 `.env`，为 JWT 和数据库创建独立随机密钥；已有 `.env` 时不会覆盖。

如果使用 Windows 或 NAS 的图形化部署工具，可将 [`.env.example`](.env.example) 复制为 `.env`，填写 `JWT_SECRET`、`MYSQL_ROOT_PASSWORD` 和 `MYSQL_PASSWORD`。请使用密码管理器生成独立随机值；`JWT_SECRET` 至少 16 字节，推荐 32 字节以上。

### 3. 启动服务

```sh
docker compose pull
docker compose up -d --no-build
```

默认启动 `app` 和 `mysql` 两个服务，MySQL 数据保存在命名卷中。第一次启动需要等待数据库完成初始化。

本机访问 [http://localhost:18080](http://localhost:18080)；从其他设备访问 `http://<服务器地址>:18080`。端口可在 `.env` 中通过 `APP_PORT` 调整。

```sh
docker compose ps
```

`app` 和 `mysql` 显示 healthy 后即可使用。健康检查接口为 `GET /api/health`。

### 4. 邀请家人

没有默认账号或默认密码。**第一个注册的用户自动成为系统管理员**，后续用户为普通用户。

1. 注册账号，系统会创建“昵称的账本”，并初始化生活分类与常用账户。
2. 在“我的 → 家庭成员与邀请”中查看邀请码。
3. 家人注册后，通过顶部账本选择器中的“加入账本”输入邀请码。
4. 管理员可在系统设置中关闭新用户注册。

## 部署与配置

| 场景 | 使用方式 |
| --- | --- |
| 同时部署应用和数据库 | 默认 [`docker-compose.yml`](docker-compose.yml) |
| 连接已有 MySQL 8.x | [`docker-compose.external.yml`](docker-compose.external.yml)，配置 `DATABASE_DSN` |
| NAS 图形化部署 | 导入 Compose 文件，并配置其中引用的环境变量，见[部署指南](DEPLOYMENT.md#nas-图形化部署) |
| HTTPS 与自有域名 | 使用反向代理并设置 `COOKIE_SECURE=true`，见[反向代理](DEPLOYMENT.md#https-与反向代理) |
| 从源码构建镜像 | 在项目根目录执行 `docker compose up -d --build` |

常用配置放在项目根目录的 `.env` 中：

| 变量 | 默认值 | 用途 |
| --- | --- | --- |
| `APP_IMAGE` | `stevensign/family-ledger:1.2.0` | 应用镜像，建议固定版本 |
| `APP_PORT` | `18080` | 对外 Web 端口 |
| `JWT_SECRET` | 必填 | JWT 签名密钥 |
| `MYSQL_ROOT_PASSWORD` | 标准部署必填 | 新 MySQL 实例的 root 密码 |
| `MYSQL_PASSWORD` | 标准部署必填 | 新 MySQL 实例的应用账号密码 |
| `DATABASE_DSN` | 外部 MySQL 部署必填 | 已有数据库的连接配置 |
| `ACCESS_TOKEN_HOURS` | `24` | access token 有效小时数 |
| `REFRESH_TOKEN_DAYS` | `30` | refresh token 有效天数 |
| `COOKIE_SECURE` | `false` | 使用 HTTPS 时设为 `true` |

完整说明见[部署指南](DEPLOYMENT.md)。修改环境变量后，需要重新执行对应的 `docker compose up -d`，仅重启容器不会加载新配置。

## 数据持久化与升级

默认 MySQL 数据卷为 `family-ledger_mysql_data`（修改 Compose 项目名后卷名也会改变）。正常重启、重建应用或执行 `docker compose down` 不会删除该卷；**`docker compose down -v` 会删除数据库卷**。

升级前备份数据库与 `.env`，然后修改 `.env` 中的 `APP_IMAGE` 为目标版本，再执行：

```sh
docker compose pull app
docker compose up -d --no-build app
```

已有 `.env` 中的 `APP_IMAGE` 优先于 Compose 文件里的默认版本；仅更新源码不会改变它。连接已有 MySQL 的部署，以上命令都需加上 `-f docker-compose.external.yml`。

备份、恢复和回滚步骤见[部署指南](DEPLOYMENT.md#备份恢复与升级)。

## 技术栈与开发

- 后端：Go、Gin、GORM。
- 前端：Vue 3、Vant 4、Vite。
- 数据库：MySQL 8.x。
- 认证：JWT access token、轮换 refresh token、bcrypt 密码哈希。
- 数据约定：整数分存储金额、按记账日期统计、软删除、乐观锁和游标分页。

开发环境、测试数据库及浏览器测试步骤见[开发与测试](TEST-REPORT.md)；接口参数与统计口径见 [API 文档](docs/api.md)。

当前主要面向中文家庭记账场景。附件上传、银行同步和其他记账系统的数据自动导入尚未实现；数据模型中的相关字段仅作预留。

## 反馈

欢迎通过 [GitHub Issues](https://github.com/steven754/family-ledger/issues) 提交问题或建议。报告问题时请附上应用版本、部署方式、浏览器版本和复现步骤；分享日志或配置前请移除密码、令牌及个人账单数据。
