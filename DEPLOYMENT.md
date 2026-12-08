# 部署指南

[返回 README](README.md)

本文适用于支持 Docker Compose v2 的服务器和 NAS。镜像支持 `linux/amd64`、`linux/arm64`；不依赖特定 NAS 品牌、固定 IP 或磁盘目录。

## 选择部署方式

| 方式 | Compose 文件 | 需要配置 |
| --- | --- | --- |
| 应用与新数据库一起运行 | `docker-compose.yml` | `JWT_SECRET`、`MYSQL_ROOT_PASSWORD`、`MYSQL_PASSWORD` |
| 连接已有 MySQL 8.x | `docker-compose.external.yml` | `JWT_SECRET`、`DATABASE_DSN` |

前端静态文件包含在应用镜像内，由 Go 服务提供。默认端口为 `18080`，容器内端口为 `8080`。

## 标准部署

按 [README 的快速开始](README.md#快速开始)获取文件并生成 `.env`，然后在项目根目录运行：

```sh
docker compose pull
docker compose up -d --no-build
docker compose ps
```

默认 Compose 使用 MySQL 8.4，创建 `family_ledger` 数据库及同名应用账号。数据库端口不发布到宿主机，应用通过 Compose 网络连接 MySQL。

数据库保存在 `mysql_data` 命名卷中，默认完整名称为 `family-ledger_mysql_data`。不要把数据库挂载到容器临时目录，也不要在升级时删除数据卷。

MySQL 初始化环境变量仅在数据目录为空时生效。修改 `.env` 中的 `MYSQL_PASSWORD` 不会自动修改已有数据库用户的密码；已有实例需先在 MySQL 中完成密码变更，再同步应用配置。

## 连接已有 MySQL

先由数据库管理员创建独立数据库和应用账号。下方密码为占位内容，请替换为独立随机密码：

```sql
CREATE DATABASE family_ledger CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER 'family_ledger'@'%' IDENTIFIED BY '<随机数据库密码>';
GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES
ON family_ledger.* TO 'family_ledger'@'%';
```

应用启动时会自动迁移表结构，因此需要相应的建表、修改表和索引权限。可根据实际网络范围限制该数据库账号允许连接的来源地址。

在项目目录创建 `.env`，或修改已有 `.env`：

```dotenv
APP_IMAGE=stevensign/family-ledger:1.2.0
APP_PORT=18080
JWT_SECRET=<独立随机密钥，至少16字节>
DATABASE_DSN=family_ledger:<随机数据库密码>@tcp(mysql.example.com:3306)/family_ledger?charset=utf8mb4&parseTime=true&loc=UTC
ACCESS_TOKEN_HOURS=24
REFRESH_TOKEN_DAYS=30
COOKIE_SECURE=false
```

把 `mysql.example.com` 替换为**应用容器能够访问到的数据库主机名或地址**。容器里的 `localhost` 指向容器自身，不能用来访问另一个数据库容器或宿主机数据库。若数据库在其他容器中，可连接到双方共用的 Docker 网络并使用数据库服务名。

示例中的尖括号内容均需替换，不能直接用于启动。使用十六进制随机密码可避免 `.env` 插值和 DSN 特殊字符转义问题。

```sh
docker compose -f docker-compose.external.yml pull
docker compose -f docker-compose.external.yml up -d
docker compose -f docker-compose.external.yml ps
```

此方式只创建应用容器；数据的持久化和备份由已有 MySQL 实例负责。后续管理该部署时，也应使用同一个 `-f docker-compose.external.yml` 参数。

正常启动会执行 GORM 迁移，无需重复导入 SQL。需要手动初始化空库时，可参考 [`db/schema.sql`](db/schema.sql)。

## NAS 图形化部署

在支持 Compose 的 NAS 容器管理界面中：

1. 创建一个自己的项目目录，放入所选 Compose 文件和 `.env`。
2. 在界面中导入该 Compose 文件，或创建项目并粘贴其内容。
3. 确认工具从项目目录读取 `.env`；若不支持，使用界面提供的环境变量设置。
4. 标准部署需保留 MySQL 的 `mysql_data:/var/lib/mysql` 卷挂载。
5. 拉取镜像并启动，通过 `http://<NAS地址>:<APP_PORT>` 访问。

默认 `docker-compose.yml` 同时提供 `image` 和 `build`。只有 YAML 文件、没有源码时，应选择从镜像拉取；如果图形界面会强制构建，可删除文件中的 `build: .` 一行。外部 MySQL 方案的 Compose 文件只使用预构建镜像。

若端口已被其他应用占用，修改 `APP_PORT` 后重新创建容器。具体项目目录和端口可自行选择，无需使用特定磁盘路径。

## HTTPS 与反向代理

将自有域名代理到应用的 Web 端口，并配置 TLS 证书。HTTPS 部署需要在 `.env` 中设置：

```dotenv
COOKIE_SECURE=true
```

然后重新执行对应的 `docker compose up -d`。通过普通 HTTP 访问时不要启用此项，否则浏览器不会发送用于续期登录的安全 cookie。

前端与 `/api` 必须保持同源，代理应保留访问时的原始 Host（包括非标准端口）。Nginx 示例片段如下；`app:8080` 仅适用于代理与应用位于同一个 Docker 网络时：

```nginx
location / {
    proxy_pass http://app:8080;
    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```

代理位于宿主机或另一台服务器时，请将上游替换为可达的应用地址。建议使用独立域名的根路径，前端构建默认使用 `/` 和 `/api`。

## 环境变量参考

| 变量 | 默认值或要求 | 说明 |
| --- | --- | --- |
| `APP_IMAGE` | `stevensign/family-ledger:1.2.0` | Compose 使用的应用镜像；`.env` 中的值优先于 YAML 默认值 |
| `APP_PORT` | `18080` | Compose 对外发布的 Web 端口 |
| `JWT_SECRET` | 必填，至少 16 字节 | 推荐随机 32 字节以上；缺失或过短时应用拒绝启动 |
| `MYSQL_ROOT_PASSWORD` | 标准部署必填 | 初始化新 MySQL 实例的 root 密码 |
| `MYSQL_PASSWORD` | 标准部署必填 | 初始化应用数据库用户的密码，并用于应用连接 |
| `DATABASE_DSN` | 外部 MySQL 或源码运行时必填 | Go MySQL 连接串；需要 `parseTime=true`，建议 `charset=utf8mb4&loc=UTC` |
| `ACCESS_TOKEN_HOURS` | `24`，范围 `1–8760` | access token 有效小时数，对新签发 token 生效 |
| `REFRESH_TOKEN_DAYS` | `30`，范围 `1–365` | refresh token 有效天数，每次轮换续期 |
| `COOKIE_SECURE` | `false` | 浏览器通过 HTTPS 访问时设为 `true` |
| `LISTEN_ADDR` | `:8080` | Go 服务监听地址；Dockerfile 固定默认值 |
| `WEB_DIR` | 源码运行时 `web/dist`，镜像内 `/app/web/dist` | 前端静态文件目录 |
| `GIN_MODE` | 镜像内 `release` | Gin 运行模式 |

`APP_IMAGE`、`APP_PORT` 由 Compose 消费；`LISTEN_ADDR`、`WEB_DIR`、`GIN_MODE` 则由应用进程读取。若要在容器中修改后者，应在 Compose 的 `environment` 中显式设置，仅写入 `.env` 不会自动传入容器。

标准部署中的 `DATABASE_DSN` 由 Compose 使用 `MYSQL_PASSWORD` 自动拼接；要使用自己的 DSN，请选择外部 MySQL 部署文件。

## 备份、恢复与升级

### 备份

先备份数据库，再保存 `.env` 和实际使用的 Compose 文件。以下命令适用于标准双服务部署，在项目根目录执行：

```sh
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump -u family_ledger --single-transaction --no-tablespaces --set-gtid-purged=OFF family_ledger' > family-ledger-backup.sql
```

确认命令成功退出，备份文件非空，并定期在独立测试库中验证恢复。备份含账单及用户数据，`.env` 含访问密钥，应妥善保管且不要提交到公开仓库。

使用外部 MySQL 时，通过该实例的管理工具备份应用数据库。

### 恢复

以下命令会把 SQL 导入目标应用数据库。请先停止应用写入，确认选中了准备恢复的实例，并保留目标库当前备份。恢复期间可能覆盖目标库中的同名表与数据。

标准部署已初始化 MySQL 且应用已停止时：

```sh
docker compose stop app
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u family_ledger family_ledger' < family-ledger-backup.sql
docker compose up -d --no-build app
```

恢复到新服务器时，先配置 `.env` 并执行 `docker compose up -d mysql`，等待 MySQL healthy 后再导入。外部 MySQL 部署使用对应数据库工具恢复。

### 升级

1. 备份数据库和配置。
2. 查看目标版本的变更说明，修改 `.env` 中的 `APP_IMAGE`。
3. 拉取镜像并重建应用：

```sh
docker compose pull app
docker compose up -d --no-build app
docker compose ps
```

外部 MySQL 部署的命令需加入 `-f docker-compose.external.yml`。仅执行 `docker compose restart` 不会更新镜像或环境变量。

应用启动时会自动迁移表结构。回滚前应确认旧版本兼容当前数据库；若升级涉及不兼容的结构变化，需要停机并恢复升级前的数据库备份。不要仅切换镜像后就认定数据已回滚。

## 常见问题

| 现象 | 检查方向 |
| --- | --- |
| 新版镜像已发布，但运行的仍是旧版 | 检查 `.env` 的 `APP_IMAGE`，修改后重新 pull 和 up |
| 无法连接数据库 | 检查 DSN、数据库用户权限、网络连通性；容器内 localhost 不是宿主机 |
| `JWT_SECRET` 校验失败 | 检查变量是否传入应用容器，以及长度是否至少 16 字节 |
| 重载页面后无法恢复登录 | 检查 HTTP/HTTPS 与 `COOKIE_SECURE` 是否匹配，以及代理是否保持同源 |
| 写请求返回 `ORIGIN_REJECTED` | 检查反向代理是否保留浏览器访问时的原始 Host |
| 无法注册新用户 | 由系统管理员检查注册开关 |
| 已加入家人的账本，但看不到共享记录 | 在顶部账本选择器切换到共享账本；注册时创建的个人账本是独立的 |

查看应用日志：

```sh
docker compose logs --tail=100 app
```

`GET /api/health` 返回 healthy 表示应用可连接数据库；功能验收还应包含登录、记账和统计操作。
