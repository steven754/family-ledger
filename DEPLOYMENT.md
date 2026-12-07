# 飞牛部署信息

- 设备：192.168.31.6
- 项目：family-ledger
- 项目目录：`/vol1/1000/system/docker/family-ledger`
- Web 端口：18081
- 镜像：`stevensign/family-ledger:1.1.0`（已拉取 amd64）
- 数据库：复用现有 MySQL 8.4.9，数据库 `zhangdan`，专用用户 `zhangdan`
- MySQL 持久化：已有挂载 `/vol1/1000/system/docker/mysql/mysql/data` → `/var/lib/mysql`
- access token 默认24小时，refresh默认30天；在项目 `.env` 中修改 `ACCESS_TOKEN_HOURS` / `REFRESH_TOKEN_DAYS` 后重建 app 生效
- 配置 `.env` 已保存在 NAS 项目目录，不包含在源码压缩包中

已部署并验证：Compose 项目状态 ready，`family-ledger-app-1` 容器 healthy。访问地址：**http://192.168.31.6:18081/**。已验证应用重启后数据库健康，手机和桌面首页正常加载。生产库未创建测试账号，首次注册自动成为管理员。

此项目与原 Sr小账本应用并存，不修改旧账目。

## 发布摘要

`sha256:f769f7d0702ad0f96f450d93169dedb8c3a408b85672e6e03d9891d2dd5fd1ae`

MySQL 专用用户权限限定为 `zhangdan.*` 的 SELECT / INSERT / UPDATE / DELETE / CREATE / ALTER / INDEX / REFERENCES，应用不使用数据库管理员账号。

## 1.1.0 界面更新

按原 SR 小账本还原蓝色汇总、日期分组、四栏底部导航、文字分类和横向条形统计；保留日历选日期等改进。2026-12-07 已更新现有 Docker 项目，MySQL 配置与持久化路径保持不变。升级前后均为 10 张表、0 个用户、0 条账目，未创建线上测试账号。首次真实注册自动成为管理员。
