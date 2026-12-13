# Gin/GORM 任务 API 源码参考

正文的 `memory/main.go` 对应 `checkpoints/01/main.go`。最终版把 `models.go` 中的两个结构体放在了 `main.go` 开头。

## 课程项目包含什么

- `checkpoints/01`：将内存任务 API 迁移到 Gin，保持 HTTP 契约。
- `checkpoints/02`：独立的内存版标题校验示例，方便比较写入数据库前的输入处理。
- 根目录程序：连接课程专用 MySQL，使用 GORM 建立任务和事件表，提供创建、分页列表、详情、完成和事务处理。
- `schema-reference.sql`：用于对照 `AutoMigrate` 之后的表、索引和外键，不是学习步骤的替代品。
- 单元测试使用隔离 SQLite；MySQL 集成测试必须显式启用，并且仅连接本机专用非默认端口，使用随机测试库。

## 在新目录验证

先确认 `go version` 和 `go.mod` 中的依赖，再执行：

```text
go mod verify
go test -count=1 ./...
go vet ./...
go build .
```

启动服务需要设置 `DB_ADDR`、`DB_NAME`、`DB_USER` 和 `DB_PASSWORD`。程序拒绝远程数据库地址；仅将 `DB_NAME` 设置为本课程创建的数据库。PowerShell 与 bash/zsh 的启动、接口、停止、导出和隔离恢复命令见 [PLATFORM_COMMANDS.md](PLATFORM_COMMANDS.md)。

源码不提供对现有数据库的迁移或清理命令。不要在生产库或网站数据库上运行课程程序。
