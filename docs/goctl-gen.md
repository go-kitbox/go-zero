# 需求文档：通过 goctl.yaml 一键生成项目代码

> 状态：**待确认**（设计稿，尚未实现）
> 日期：2026-11-27

## 1. 背景与目标

**现状**：goctl 的 api、rpc、model、swagger 以及前端客户端（dart、ts）各自是一条独立的命令行。同一个 `.api` 文件要分别交给 `api go`、`api swagger`、`api dart`、`api ts`，一个项目有几项就要敲几条，IDL 路径、输出目录、包名、命名风格这些参数全靠手写，容易出错，也没法随项目沉淀下来。

**目标**：把一个项目要生成的全部内容写进一份 `goctl.yaml`，执行时只需把这份文件传给 goctl：

```bash
goctl gen             # 读取当前目录的 goctl.yaml
goctl gen goctl.yaml  # 显式指定配置文件
```

**设计原则**

1. **纯编排，不新增生成逻辑。** 配置里的每一项都对应一条现有命令，生成结果与手动执行那条命令完全一致。
2. **字段名和默认值沿用现有命令行。** 由同一个 `.api` 衍生出的产物（Go 服务、swagger、dart、ts）归在同一个 `api` 条目下。
3. **可重复执行。** 多次执行不会改动用户需要手工维护的文件。

## 2. 命令定义

```bash
goctl gen [配置文件] [选项]
```

| 参数 | 说明 |
| --- | --- |
| `配置文件`（位置参数，可选） | `goctl.yaml` 的路径。不传时读取**当前目录**的 `goctl.yaml` |
| `--dry-run`（可选） | 只校验配置和输入文件，不生成任何东西 |
| `--only api,rpc`（可选） | 只执行指定的类别，可选值 `api`、`rpc`、`model` |
| `--verbose`（可选） | 输出每一步对应的等价命令行 |

退出码：全部成功为 `0`，任一步失败为 `1`。

> 命令名 `gen` 是建议值，见第 10 节。

## 3. goctl.yaml 格式

[goctl.yaml](goctl.yaml)

## 4. 字段说明

### 4.1 全局字段

| 字段 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `module` | 否 | 无 | 包名，即 Go module 名。仅当输出目录向上找不到 `go.mod` 时使用，规则见 5.2 |
| `output` | 否 | `.` | 输出根目录，相对于配置文件所在目录 |
| `style` | 否 | `gozero` | 文件命名风格，条目可覆盖 |
| `home` / `remote` / `branch` | 否 | 无 | 自定义模板来源，与现有命令的 `-home`、`-remote`、`-branch` 含义相同 |

`api`、`rpc`、`model` 三个列表都可为空或不写。

### 4.2 `api[]`

**Go 服务**，对应一条 `goctl api go`：

| 字段 | 必填 | 默认值 | 对应的命令行参数 |
| --- | --- | --- | --- |
| `idl` | 是 | — | `-api` |
| `dir` | 是 | — | `-dir` |
| `module` | 否 | 继承全局 | `--module` |
| `style` | 否 | 继承全局 | `-style` |
| `test` | 否 | `false` | `-test` |
| `type_group` | 否 | `false` | `-type-group` |

下面三组都是可选的，输入都是本条目的 `idl`，**没有设置 `*_dir` 就不执行**。

**swagger**，对应一条 `goctl api swagger`：

| 字段 | 必填 | 默认值 | 对应的命令行参数 |
| --- | --- | --- | --- |
| `swagger_dir` | 否 | 不生成 | `-dir` |
| `swagger_filename` | 否 | `idl` 的文件名（不含扩展名） | `-filename` |
| `swagger_yaml` | 否 | `false` | `-yaml` |

**dart**，对应一条 `goctl api dart`，产出 `data/`、`api/`、`vars/` 三个子目录：

| 字段 | 必填 | 默认值 | 对应的命令行参数 |
| --- | --- | --- | --- |
| `dart_dir` | 否 | 不生成 | `-dir` |
| `dart_hostname` | 否 | 与命令行一致 | `-hostname`，服务端地址 |
| `dart_scheme` | 否 | 与命令行一致 | `-scheme` |
| `dart_legacy` | 否 | `false` | `-legacy`，兼容 flutter v1 |

**ts**，对应一条 `goctl api ts`，产出 TypeScript（`.ts`）文件：

| 字段 | 必填 | 默认值 | 对应的命令行参数 |
| --- | --- | --- | --- |
| `ts_dir` | 否 | 不生成 | `-dir` |
| `ts_caller` | 否 | 与命令行一致（`webapi`） | `-caller` |
| `ts_unwrap` | 否 | `false` | `-unwrap` |

### 4.3 `rpc[]`

| 字段 | 必填 | 默认值 | 对应的命令行参数 |
| --- | --- | --- | --- |
| `idl` | 是 | — | 位置参数（`.proto` 文件） |
| `dir` | 是 | — | `--go_out`、`--go-grpc_out`、`--zrpc_out`，三者都取 `dir` |
| `proto_path` | 否 | 无 | `-I` |
| `multiple` | 否 | `false` | `-multiple` |
| `client` | 否 | `true` | `--client` |
| `client_only` | 否 | `false` | `--client-only` |
| `module` | 否 | 继承全局 | `--module` |
| `style` | 否 | 继承全局 | `-style` |

约束：`client_only: true` 与 `client: false` 不能同时出现（与现有命令一致）。

### 4.4 `model[]`

| 字段 | 必填 | 默认值 | 对应的命令行参数 |
| --- | --- | --- | --- |
| `driver` | 是 | — | 子命令：`mysql`、`pg`、`mongo` |
| `dir` | 是 | — | `-dir` |
| `cache` | 否 | `false` | `-cache` |
| `style` | 否 | 继承全局 | `-style` |
| `ddl` | 条件必填 | 无 | `-src`，支持通配符。mysql 专用 |
| `datasource` | 条件必填 | 无 | 见下表。mysql、pg 可用 |
| `database` | 否 | 无 | `-database`，仅 mysql 的 `ddl` 方式 |
| `strict` | 否 | `false` | `-strict` |
| `ignore_columns` | 否 | `create_at, created_at, create_time, update_at, updated_at, update_time` | `-ignore-columns` |
| `prefix` | 否 | 与对应命令行一致 | `-prefix` |
| `types` | mongo 必填 | 无 | `-type` |
| `easy` | 否 | `false` | `-easy` |

`datasource` 的子字段：

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `url` | 是 | 数据源 DSN，支持 `${VAR}` 形式的环境变量 |
| `table` | 是 | 表名或通配符列表，对应 `-table` |
| `schema` | 否 | 仅 pg，默认 `public` |

约束：
- mysql：`ddl` 与 `datasource` 必须且只能提供一个。
- pg：只支持 `datasource`。
- mongo：不需要 `ddl` 和 `datasource`，`types` 必填。

## 5. 执行规则

### 5.1 路径解析

- 所有相对路径都相对于**配置文件所在的目录**解析，与在哪个目录执行 `goctl gen` 无关。
- 先解析 `output`，各条目的 `dir`、`swagger_dir`、`dart_dir`、`ts_dir` 再相对于 `output`。
- `idl`、`ddl`、`proto_path` 是输入，始终相对于配置文件所在目录。

### 5.2 包名（`module`）的处理

生成前先确定包名，按顺序判断：

1. 从 `output` 向上能找到 `go.mod`：直接使用，`module` 配置不参与；两者不一致时输出一条提示。所有条目都在这个 module 内。
2. 找不到，且设置了全局 `module`：在 `output` 下执行 `go mod init <module>`，所有条目共用。适用于新建的单 module 项目。
3. 找不到，也没有全局 `module`：按"每个服务各自一个 module"处理。`api`、`rpc` 条目必须各自设置 `module`，缺失则报错；生成该条目前在其 `dir` 下执行 `go mod init <module>`。

`model` 条目不涉及包名。

### 5.3 预检查

在生成任何文件之前，先校验**全部**条目，任何一项不合法则整体不执行，并一次性列出所有错误。校验内容：

- `generate` 内的必填字段、枚举值（`driver`、`style`）、互斥约束。
- `generate` 内出现未知字段时报错，避免拼写错误被静默忽略。
- `idl`、`ddl` 文件存在；`ddl` 用通配符时至少匹配到一个文件。
- 含 `rpc` 条目时，检查 `protoc`、`protoc-gen-go`、`protoc-gen-go-grpc` 是否在 PATH 中。

`--dry-run` 只执行到这里。

### 5.4 执行顺序与失败处理

- 类别顺序固定为 `model` → `rpc` → `api`，同一类别内按配置顺序。
- 一个 `api` 条目内部依次执行 `api go` → `swagger` → `dart` → `ts`，只执行配置了的步骤。
- 任一步失败立即停止，输出失败的类别、条目和原因，退出码为 `1`。已完成的步骤不回滚。
- 输出每一步一行的执行结果，末尾给出汇总。

### 5.5 重复执行

与底层命令的行为一致：

- 不覆盖已存在的文件：handler、logic、config、svc、main、`<table>_model.go` 等。这些是需要手工维护的文件。
- 每次都重新生成：`routes.go`、`types.go`、`<table>_model_gen.go`、`.pb.go`，以及 swagger、dart、ts 的全部产物。这些不要手工修改。
- 与 `goctl api go` 一样，`.api` 文件会被就地格式化。

## 6. 兼容性

### 6.1 现有的 goctl.yaml

`goctl.yaml` 已经被 goctl 使用：`model.types_map` 用于自定义数据库类型到 Go 类型的映射，由 `goctl config init` 生成。

- 新配置放在独立的 `generate` 节点下，`model.types_map` 原样保留，两者互不影响。这也是不把 `api`、`rpc` 等直接放在顶层的原因：顶层的 `model` 已经被占用。
- 只含 `model.types_map` 的旧 `goctl.yaml` 仍然有效。
- `goctl config init`、`goctl config clean` 和现有的各条命令行为不变。

### 6.2 前置条件

- `rpc` 条目需要 PATH 中有 `protoc`、`protoc-gen-go`、`protoc-gen-go-grpc`，与 `goctl rpc protoc` 相同。
- `datasource` 方式需要能连上数据库。
- `dart` 步骤：PATH 中有 Dart SDK（`dart` 命令）时，生成后会自动执行 `dart format`；没有时只输出一条日志，不影响生成结果。

## 7. 首版不包含

- `goctl api new`、`goctl rpc new`：它们是用内置模板新建服务，不是从已有 IDL 生成。
- `kt`、`java`、`doc` 三种客户端和部署文件（`docker`、`kube`、`gateway`）。写法上可以按 `kt_dir`、`kube_*` 的方式扩展，首版不实现。
- 纯 JavaScript（`.js`）客户端：goctl 目前没有这个生成器，`ts` 产出的是 TypeScript，见第 10 节。

## 8. 验收标准

1. 用 [goctl.yaml](goctl.yaml) 的配置执行 `goctl gen`，生成的文件与逐条手动执行等价命令的结果一致。
2. 连续执行两次，第二次不改动任何需要手工维护的文件。
3. 配置有误时不生成任何文件，并一次性列出全部错误。
4. 在任意目录执行 `goctl gen /path/to/goctl.yaml`，结果与在配置文件所在目录执行相同。
5. 只含 `model.types_map` 的旧 `goctl.yaml`，`goctl model` 命令行为不变。
6. `goctl gen --help` 的帮助文本完整。
7. 去掉 `swagger_dir`、`dart_dir`、`ts_dir` 后，只生成 Go 服务，不执行对应的命令。

## 9. 实现要点

- 新增包 `tools/goctl/gen/`：命令定义、配置结构与校验、执行编排；在 `cmd/root.go` 注册。
- 在 `internal/flags/default_en.json` 中补充帮助文本。
- 复用现有入口：`gogen.DoGenProjectWithModule`、`generator.Generator.Generate`（`ZRpcContext` 已包含全部参数）、`model/sql/command` 中的 `fromDDL` / `fromMysqlDataSource` / `fromPostgreSqlDataSource`、`generate.Do`（mongo）。
- 需要小范围重构，把只读包级变量的入口改成带参数的函数：`swagger.Command`、`dartgen.DartCommand`、`tsgen.TsCommand`；`gogen` 的 `type_group`；`rpc/cli.ZRPC` 中拼装 `ZRpcContext` 的部分。
- 测试：配置解析与校验、路径解析、包名处理的单元测试；在临时目录中真实生成的集成测试，依赖 `protoc` 的用例在缺少工具时跳过，沿用 `rpc/cmd_test.go` 的做法。

## 10. 待确认

**本轮已确定**

- swagger 挂在 `api` 条目下（`swagger_*` 字段），不再有顶层的 `swagger` 列表。
- `api` 条目同时产出 dart 和前端代码。

**仍需确认**

1. **"JavaScript" 对应哪个生成器**：goctl 没有纯 `.js` 的生成器，现有的前端生成器是 `goctl api ts`，产出 TypeScript（`.ts`）。本文档按它处理，字段用 `ts_*`。如果你要的是纯 `.js`，那是一个新的生成器，需要单独评估范围。
2. **命令名**：`docs/goctl.yaml` 里保留了 `goctl gen` 的用法，本文档沿用。如需改名请说明。
3. **"包名"的含义**：仍按 Go module 名理解，对应命令行的 `--module`。
