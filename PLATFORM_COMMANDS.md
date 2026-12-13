# Gin/GORM 任务 API：PowerShell 与 bash/zsh 命令

在 `go.mod` 所在目录运行命令。MySQL 只使用课程专用的 `mszlu_task_api_lab` 与 `mszlu_task_api_restore`；应用只接受本机回环数据库地址。

## 检查和构建

Windows PowerShell、macOS zsh、Linux bash 均运行：

```text
go version
go mod verify
go test -count=1 ./...
go vet ./...
go build .
```

默认测试使用临时 SQLite，单独启用 MySQL 集成测试时才会连接指定的练习实例。

## 设置练习库并启动

先按第 2 课创建两个课程数据库与受限账号。启动终端设置连接变量；不要在另一终端启动第二份服务并指向相同库。

Windows PowerShell：

```powershell
$env:DB_ADDR = '127.0.0.1:3306'
$env:DB_NAME = 'mszlu_task_api_lab'
$env:DB_USER = 'task_lab'
$secret = Read-Host 'MySQL 练习账号密码' -AsSecureString
$env:DB_PASSWORD = [Net.NetworkCredential]::new('', $secret).Password
go run .
```

macOS / Linux，Bash：

```bash
export DB_ADDR='127.0.0.1:3306'
export DB_NAME='mszlu_task_api_lab'
export DB_USER='task_lab'
read -r -s -p 'MySQL 练习账号密码: ' DB_PASSWORD; printf '\n'
export DB_PASSWORD
go run .
```

macOS，Zsh：

```zsh
export DB_ADDR='127.0.0.1:3306'
export DB_NAME='mszlu_task_api_lab'
export DB_USER='task_lab'
read -r -s 'DB_PASSWORD?MySQL 练习账号密码: '
export DB_PASSWORD
go run .
```

应用前台运行时，另开终端请求。创建响应含真实任务 ID；把 `1` 换成实际值：

Windows PowerShell：

```powershell
$body = [System.Text.Encoding]::UTF8.GetBytes('{"title":"检查 MySQL 读写"}')
$task = Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/tasks -ContentType 'application/json; charset=utf-8' -Body $body
$task | ConvertTo-Json
Invoke-RestMethod 'http://127.0.0.1:8080/tasks?page=1&pageSize=10' | ConvertTo-Json -Depth 5
$id = $task.id
Invoke-RestMethod "http://127.0.0.1:8080/tasks/$id" | ConvertTo-Json
Invoke-RestMethod -Method Patch -Uri "http://127.0.0.1:8080/tasks/$id/done" | ConvertTo-Json
```

macOS / Linux：

```bash
curl -i -X POST http://127.0.0.1:8080/tasks \
  -H 'Content-Type: application/json' --data-binary '{"title":"检查 MySQL 读写"}'
curl -i 'http://127.0.0.1:8080/tasks?page=1&pageSize=10'
curl -i http://127.0.0.1:8080/tasks/替换为实际ID
curl -i -X PATCH http://127.0.0.1:8080/tasks/替换为实际ID/done
```

按 Ctrl+C 停止服务，等待进程退出。重新启动后查询同一个 ID，确认 `done` 状态仍存在。

## 把任务和事件一起导出

先停止服务。在 MySQL 终端检查两个库。源库 `mszlu_task_api_lab` 里有刚才写入的任务，目标库 `mszlu_task_api_restore` 应当一直留空。

```sql
USE mszlu_task_api_lab;
SELECT DATABASE(),COUNT(*) AS tasks_before FROM tasks;
SELECT COUNT(*) AS events_before FROM task_events;
SHOW TABLES FROM mszlu_task_api_restore;
```

记下任务数 N、事件数 E 和刚才完成的任务编号。若最后一条查询列出了表，停止导入，先查清目标库的用途。备份只需要导出两张表。`--single-transaction` 让 InnoDB 的两张表使用同一个一致性快照，导出时保持表结构不变。`--skip-add-drop-table` 和 `--skip-add-locks` 避免在恢复文件里生成删表和锁表语句，练习账号没有这两项权限。`--password` 会提示输入口令。

Windows PowerShell 7 在项目根目录执行以下命令。

```powershell
if (Test-Path -LiteralPath .\task-api-before.sql) { throw '备份文件已存在，换一个文件名' }
mysqldump --host=127.0.0.1 --port=3306 --user=task_lab --password --single-transaction --no-tablespaces --skip-add-drop-table --skip-add-locks --skip-triggers --set-gtid-purged=OFF --default-character-set=utf8mb4 --result-file=task-api-before.sql mszlu_task_api_lab tasks task_events
if ($LASTEXITCODE -ne 0) { throw '导出失败，暂停恢复' }
Get-FileHash .\task-api-before.sql -Algorithm SHA256
```

macOS 和 Linux 在项目根目录执行以下命令。圆括号让出错退出只影响这一组命令。

```bash
(
set -euo pipefail
set -C
mysqldump --host=127.0.0.1 --port=3306 --user=task_lab --password --single-transaction --no-tablespaces --skip-add-drop-table --skip-add-locks --skip-triggers --set-gtid-purged=OFF --default-character-set=utf8mb4 mszlu_task_api_lab tasks task_events > task-api-before.sql
if command -v sha256sum >/dev/null; then sha256sum task-api-before.sql; else shasum -a 256 task-api-before.sql; fi
)
```

确认导出成功并记下哈希。在原服务终端执行 `go run .`，把上面的创建请求标题换成 `after-backup`，只发一次 POST，记下它的编号 C。源库现在有 N+1 条任务。停止服务，在 MySQL 终端再次执行 `SHOW TABLES FROM mszlu_task_api_restore`，确认空集后再导入。

## 从空库恢复

Windows PowerShell 7 用 `cmd.exe` 将文件直接送给 MySQL，避免先把中文 SQL 转为 PowerShell 字符串。

```powershell
cmd.exe /d /c 'mysql --host=127.0.0.1 --port=3306 --user=task_lab --password --default-character-set=utf8mb4 --database=mszlu_task_api_restore < task-api-before.sql'
if ($LASTEXITCODE -ne 0) { throw '导入失败，先检查已建的表' }
```

macOS 和 Linux 用下面的命令。

```bash
mysql --host=127.0.0.1 --port=3306 --user=task_lab --password --default-character-set=utf8mb4 --database=mszlu_task_api_restore < task-api-before.sql
```

如果导入报错，先保留源库和备份文件，核对报错行。建表语句可能已经生效，重新导入要用新的空库。导入成功后，先在 MySQL 终端执行以下查询，再启动应用。否则 `AutoMigrate` 可能会把缺失的表建成空表。

```sql
USE mszlu_task_api_restore;
SELECT DATABASE(), COUNT(*) AS restored_tasks FROM tasks;
SELECT COUNT(*) AS restored_events FROM task_events;
SELECT id,title,done FROM tasks ORDER BY id DESC LIMIT 3;
```

数量应当分别是 N 和 E。在启动服务的终端里，PowerShell 执行 `$env:DB_NAME = 'mszlu_task_api_restore'`，Bash 和 Zsh 执行 `export DB_NAME=mszlu_task_api_restore`。其余三个变量保持原值，然后运行 `go run .`。


## 运行 MySQL 集成测试

集成测试读取专用的 `MSZLU_MYSQL_TEST_*` 变量，并要求显式允许创建测试库。它会在指定实例中创建随机数据库，结束后删除该数据库。只能连接一次性、课程专用且运行在非默认端口的 MySQL 实例；不要连接本机或服务器的 3306、业务库或含有重要数据的实例。

PowerShell：

```powershell
$env:MSZLU_MYSQL_TEST_ADDR = '127.0.0.1:13318'
$env:MSZLU_MYSQL_TEST_USER = '课程测试账号'
$secret = Read-Host 'MySQL 测试密码' -AsSecureString
$env:MSZLU_MYSQL_TEST_PASSWORD = [Net.NetworkCredential]::new('', $secret).Password
$env:MSZLU_MYSQL_TEST_ALLOW_SCHEMA_CREATE = 'yes'
go test -count=1 -run '^TestMySQLTaskAPIIntegration$' .
```

Linux / macOS，Bash：

```bash
read -r -s -p 'MySQL 测试密码: ' MSZLU_MYSQL_TEST_PASSWORD; printf '\n'
export MSZLU_MYSQL_TEST_ADDR='127.0.0.1:13318'
export MSZLU_MYSQL_TEST_USER='课程测试账号'
export MSZLU_MYSQL_TEST_PASSWORD
export MSZLU_MYSQL_TEST_ALLOW_SCHEMA_CREATE='yes'
go test -count=1 -run '^TestMySQLTaskAPIIntegration$' .
```

macOS，Zsh：

```zsh
export MSZLU_MYSQL_TEST_ADDR='127.0.0.1:13318'
export MSZLU_MYSQL_TEST_USER='课程测试账号'
read -r -s 'MSZLU_MYSQL_TEST_PASSWORD?MySQL 测试密码: '
export MSZLU_MYSQL_TEST_PASSWORD
export MSZLU_MYSQL_TEST_ALLOW_SCHEMA_CREATE='yes'
go test -count=1 -run '^TestMySQLTaskAPIIntegration$' .
```

测试账号需要在这个隔离实例中创建和删除随机数据库的权限。未设置四个变量时，MySQL 集成测试会跳过；跳过不表示 MySQL 行为已验证。测试结束后可清除当前终端里的变量：PowerShell 使用 `Remove-Item Env:MSZLU_MYSQL_TEST_ADDR,Env:MSZLU_MYSQL_TEST_USER,Env:MSZLU_MYSQL_TEST_PASSWORD,Env:MSZLU_MYSQL_TEST_ALLOW_SCHEMA_CREATE`；bash/zsh 使用 `unset MSZLU_MYSQL_TEST_ADDR MSZLU_MYSQL_TEST_USER MSZLU_MYSQL_TEST_PASSWORD MSZLU_MYSQL_TEST_ALLOW_SCHEMA_CREATE`。
