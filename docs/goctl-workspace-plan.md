# 实现计划：goctl workspace

> 对应需求：[goctl-workspace.md](goctl-workspace.md)、[goctl.yaml](goctl.yaml)
> 日期：2026-11-27
> 状态：**全部完成**。代码在工作区，尚未提交。

## 概述

新增 `goctl workspace [goctl.yaml]`，按配置一次生成一个项目的 model、rpc、api，以及 api 衍生的 swagger、dart、ts、js。包名一律取自配置，不读 go.mod，也不执行 `go mod init`。同时新增 JavaScript 生成器 `goctl api js`，并把 `cli-gorm-gen`（GORM model 生成）并入 goctl。

## 关键决定

- **现有命令不变**：`goctl api go`、`goctl rpc protoc`、`api ts`、`api swagger`、`api dart` 保持原行为。包名读配置只通过新增的可选参数生效，不传时走原来的 go.mod 路径。已用改动前后的 goctl 对同一批输入逐字节对比确认。
- **pb 的导入路径**：`rpc/generator` 现在把 pb 目录按服务所在的 module 计算（`mkdir.go`、`SetPbDir`），pb 和服务端分属两个 module 时就算错。增加了“pb 所属 module”的可选信息，由它计算。
- **GORM 生成**：`model` 一节改为驱动 `gorm.io/gen`，行为以 `cli-gorm-gen` 为基准。goctl 因此新增依赖 `gorm.io/gen`、`gorm.io/gorm`、`gorm.io/driver/postgres`，版本与 `cli-gorm-gen` 一致。
- **JS 生成器**：`ts` 的主体内容是 Go 代码拼出来的，不能靠换模板得到 JavaScript，所以新增 `api/jsgen`，产出的三个文件都由模板渲染，可用 `dir_tpl/js/` 覆盖。
- **不提交**：改动留在工作区，是否提交由你决定。

## 任务列表

### 阶段 1：包名读配置

- [x] **T1 `util/ctx` 增加不读 go.mod 的构造方式**
  - `ctx.NewProjectContext(workDir, moduleDir, modulePath)`。目录还不存在时也做符号链接归一化，保证首次生成和后续生成的包路径一致（`pathx.ResolvePath`）。
- [x] **T2 `api go` 支持外部传入包名**
  - `gogen.DoGenProjectWithContext`，同时把 `type_group` 从包级变量变成参数；原入口行为不变。
- [x] **T3 `rpc` 生成器支持外部传入包名和 pb 所属 module**
  - `ZRpcContext` 增加 `ProjectContext`、`PbModulePath`、`PbModuleDir`；包路径的计算集中到 `dirPackage`。
- [x] **附带：修复 `pathx.ReadLink`**。macOS 上 `/tmp` 是相对符号链接，原实现把相对目标当成了相对工作目录，导致 `/tmp` 下的项目读 go.mod 失败并回退去执行 `go mod init`。

### 检查点 1

- [x] `go build ./...`、`go test ./rpc/... ./api/... ./util/... ./pkg/...` 通过
- [x] `goctl rpc protoc` 的输出与改动前逐字节一致（基本、多服务、流式、client-only 四个场景）

### 阶段 2：给 swagger / dart / ts 增加带参数的入口

- [x] **T4 三个 `Command` 抽出 `Gen` 函数**，`Command` 委托给 `Gen`；输出不变。

### 阶段 3：workspace 命令主体

- [x] **T5 配置结构与解析**：`generate` 内未知字段报错并带行号；顶层其它节点被忽略；`${VAR}` 只在 model 的 `url` 和 `password` 里展开，变量未设置时报错。
- [x] **T6 预检查、路径解析、go.mod 处理**：任一条目不合法时列出全部错误且不生成任何文件；没有 go.mod 时不创建；`module` 行不一致时只改写那一行。
- [x] **T7 api / rpc 执行编排、命令注册、帮助文本**：`--dry-run`、`--only`、`--verbose` 可用。

### 检查点 2

- [x] api、rpc 两类端到端可用，导入路径全部取自配置，生成的代码里不出现文件系统路径

### 阶段 4：GORM model

- [x] **T8 `model/gormgen` 包**：表过滤、连接串拼装、类型映射、model 导入路径修正、过期文件清理、依赖检查，均有单元测试。
  - 与 `cli-gorm-gen` 的一处不同：它的过期清理只匹配 `*.utils_gen.go`，而 gorm gen v0.3.29 不产生这种文件，所以它的 `prune` 实际上什么都不删。这里按它文档的意图实现：删除 `*.gen.go`，保留入口文件 `gen.go`。
- [x] **T9 接入 workspace 的 `model` 一节**：包名取自配置，不再要求目标目录有 go.mod。日志和报错里不出现连接串和密码。

### 阶段 5：JavaScript 生成器

- [x] **T10 `api/jsgen` 包与 `goctl api js`**：产出的 `.js` 通过 `node --check`；与 `goctl api ts` 的导出函数、参数一致；`dir_tpl/js/` 下的模板能改变产出。
  - 与语法无关的路由逻辑移到了 `api/util/route.go`，由 `tsgen` 和 `jsgen` 共用；`goctl api ts` 的输出与改动前逐字节一致。
- [x] **T11 接入 workspace 的 `js_*` 字段**

### 阶段 6：收尾

- [x] **T12 更新文档**：`goctl-workspace.md`、`goctl.yaml`、`CLAUDE.md`
- [x] **T13 全量验证**：goctl 模块 47 个测试包全部通过（含连库的集成测试）；改动和新增的文件 `go vet`、`gofmt` 干净；`go mod tidy` 无差异

### 检查点 3

- [x] 需求文档的 12 条验收标准都有自动化测试覆盖

## 验证方式

- 现有命令不变：从当前提交另建工作树构建改动前的 goctl，与现在的 goctl 对同一批输入生成，逐字节对比。`rpc protoc`、`api go`、`api ts`、`api swagger`、`api dart` 均一致（swagger 只有生成时间戳不同）。
- 连库生成：用 Docker 起一个一次性的 PostgreSQL 19 容器（独立名称和端口，数据在内存盘），对真实表生成并编译生成的代码，验证后删除容器。没有连接你的开发库。
- JavaScript：本机的 node v24 对三个产出文件做 `node --check`。

## 与原计划的出入

| 原计划 | 实际 |
| --- | --- |
| `model` 对应 `goctl model`（sqlx） | 改为 GORM 生成，取代 `cli-gorm-gen` |
| 包名：没有 go.mod 时自动 `go mod init` | 从不执行 `go mod init`，也不创建 go.mod；go.mod 的 `module` 行以配置为准 |
| swagger 挂在顶层 | 挂在 `apis[]` 条目下 |
| `ts`、`js` 的产物每次都重新生成 | 接口文件和类型文件每次重新生成；`gocliRequest.ts`、`gocliRequest.js` 只在不存在时创建（沿用 `ts` 的行为） |

## 留给后续的事

- `kt`、`java`、`doc` 客户端和部署文件（`docker`、`kube`、`gateway`）没有纳入 workspace。
- GORM 生成只支持 PostgreSQL。
- `goctl workspace` 没有 `model gorm` 这样的独立子命令，GORM 生成目前只能通过 `goctl workspace --only model` 使用。
