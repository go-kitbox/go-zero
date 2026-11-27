# 需求文档：通过 goctl.yaml 一键生成项目代码

> 状态：**已实现**，代码在工作区，尚未提交
> 日期：2026-11-27
> 配置格式以 [goctl.yaml](goctl.yaml) 为准，本文档只做说明。实现步骤见 [goctl-workspace-plan.md](goctl-workspace-plan.md)。

## 1. 背景与目标

**现状**：goctl 的 api、rpc、model、swagger 以及前端客户端（dart、ts）各自是一条独立的命令行。同一个 `.api` 文件要分别交给 `api go`、`api swagger`、`api dart`、`api ts`，一个项目有几项就要敲几条，参数全靠手写。

包名尤其难办：生成器从 go.mod 读包名，pb 和服务端不在同一个 module 时导入路径会算错，只能在生成之后手工修改。

**目标**：把一个项目要生成的全部内容写进一份 `goctl.yaml`，执行时只需把这份文件传给 goctl：

```bash
goctl workspace             # 读取当前目录的 goctl.yaml
goctl workspace goctl.yaml  # 显式指定配置文件
```

**设计原则**

1. **除了包名的来源，不改动生成逻辑。** 配置里的每一项都对应一条现有命令，生成结果与手动执行那条命令一致。唯一的例外是包名：从配置读取，不再读 go.mod（见 5.2）。
2. **字段名和默认值沿用现有命令行。** 键名统一用下划线。
3. **按组组织，一组可以有多个 IDL 文件。** 同一个包名下的多个服务写在一个组里，每个 IDL 文件对应一条命令，输出目录各自独立。
4. **可重复执行。** 多次执行不会改动用户需要手工维护的文件。

## 2. 命令定义

```bash
goctl workspace [配置文件] [选项]
```

| 参数 | 说明 |
| --- | --- |
| `配置文件`（位置参数，可选） | `goctl.yaml` 的路径。不传时读取**当前目录**的 `goctl.yaml` |
| `--dry-run` | 只校验配置和输入文件，不生成任何东西，也不连接数据库 |
| `--only api,rpc` | 只执行指定的类别，可选值 `api`、`rpc`、`model` |
| `--verbose`（`-v`） | 输出每一步对应的等价命令行 |

- `--only` 只影响执行，校验始终针对整份配置：其它类别有错时同样不会执行。
- 退出码：全部成功为 `0`，任一步失败为 `1`。

## 3. goctl.yaml 格式

[goctl.yaml](goctl.yaml)

## 4. 字段说明

### 4.1 全局字段（`generate`）

| 字段 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `output` | 否 | `.` | 输出根目录，相对于配置文件所在目录 |
| `style` | 否 | `gozero` | 文件命名风格，条目可覆盖 |
| `dir_tpl` | 否 | 无 | 自定义模板目录，相当于现有命令的 `-home`，见下文 |

`api`、`rpc`、`model` 三个列表都可为空或不写。

**`dir_tpl` 的生效范围**：模板放在 `<dir_tpl>/<类别>/` 下（也接受 `<dir_tpl>/<goctl 版本>/<类别>/`）。只有走模板的生成器能用它覆盖：`api go`、`rpc`，以及 `js`（见第 6 节）。`swagger` 没有模板，`dart` 完全由代码生成，`ts` 的模板是内嵌的，GORM 生成走 gorm gen，这四者不受 `dir_tpl` 影响。

### 4.2 `api[]`（组）

一个组对应一个包名，可以包含多个 `.api` 文件。

| 字段 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `name` | 否 | 无 | 只用于日志和报错定位 |
| `module` | 是 | — | `dir_api` 的包名，即 Go module 名，规则见 5.2 |
| `dir_api` | 是 | — | 该组 Go 服务的输出目录，相对于 `output` |
| `apis` | 是，至少一项 | — | IDL 条目列表，每项对应一条 `goctl api go` |

#### `apis[]` 条目

**Go 服务**，对应一条 `goctl api go`：

| 字段 | 必填 | 默认值 | 对应的命令行参数 |
| --- | --- | --- | --- |
| `idl` | 是 | — | `-api`，入口 `.api` 文件，import 的文件会自动带上 |
| `dir` | 是 | — | `-dir`，相对于组的 `dir_api` |
| `module` | 否 | 继承组 | 覆盖包名 |
| `style` | 否 | 继承全局 | `-style` |
| `test` | 否 | `false` | `-test` |
| `type_group` | 否 | `false` | `-type-group` |

下面四组都是可选的，输入都是本条目的 `idl`，**没有设置 `*_dir` 就不执行**。目录都相对于 `output`，每个条目可以各不相同。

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

**js**，对应一条 `goctl api js`，产出 JavaScript（`.js`）文件，见第 6 节：

| 字段 | 必填 | 默认值 | 对应的命令行参数 |
| --- | --- | --- | --- |
| `js_dir` | 否 | 不生成 | `-dir` |
| `js_caller` | 否 | 与命令行一致（`webapi`） | `-caller` |
| `js_unwrap` | 否 | `false` | `-unwrap` |

### 4.3 `rpc[]`（组）

一个组可以包含多个 `.proto` 文件。

| 字段 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `name` | 否 | 无 | 只用于日志和报错定位 |
| `module` | 是 | — | `dir_rpc` 的包名，规则见 5.2 |
| `dir_rpc` | 是 | — | 服务端骨架的输出目录，相对于 `output` |
| `dir_lib` | 否 | 无 | pb 和 client 的输出目录，相对于 `output`，见 5.3 |
| `module_lib` | 条件必填 | 无 | `dir_lib` 的包名。设置了 `dir_lib` 就必填 |
| `protos` | 是，至少一项 | — | IDL 条目列表，每项对应一条 `goctl rpc protoc` |

#### `protos[]` 条目

对应一条 `goctl rpc protoc`：

| 字段 | 必填 | 默认值 | 对应的命令行参数 |
| --- | --- | --- | --- |
| `idl` | 是 | — | 位置参数（`.proto` 文件） |
| `dir` | 是 | — | `--go_out`、`--go-grpc_out`、`--zrpc_out`，三者都取 `dir`。相对于 `dir_rpc`；设置了 `dir_lib` 时同时也是 `dir_lib` 下的目录 |
| `module` | 否 | 继承组 | 覆盖 `dir_rpc` 的包名 |
| `module_lib` | 否 | 继承组 | 覆盖 `dir_lib` 的包名 |
| `proto_path` | 否 | 无 | `-I` |
| `multiple` | 否 | `false` | `-multiple` |
| `client` | 否 | `true` | `--client`，只在没有设置 `dir_lib` 的组里使用 |
| `client_only` | 否 | `false` | `--client-only` |
| `style` | 否 | 继承全局 | `-style` |

约束：在没有设置 `dir_lib` 的组里，`client_only: true` 与 `client: false` 不能同时出现（与现有命令一致）。

### 4.4 `model[]`（GORM）

读取 PostgreSQL 的表结构，用 gorm gen 生成 GORM 的 model 和 query。只读表结构，不写数据库。

| 字段 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `name` | 否 | 无 | 只用于日志和报错定位 |
| `module` | 是 | — | `dir` 的包名。query 代码用它引用 model 包（`<module>/<model_pkg>`） |
| `dir` | 是 | — | 输出目录，相对于 `output` |
| `model_pkg` | 否 | `model` | GORM model 的包目录名 |
| `query_pkg` | 否 | `query` | query 的包目录名 |
| `datasource` | 是 | — | 数据库连接，见下表 |
| `tables` | 否 | 全部表 | 只生成匹配的表。正则，按**整表名**匹配；可写列表，也可写逗号分隔的字符串 |
| `exclude` | 否 | 无 | 排除匹配的表，写法同 `tables` |
| `prune` | 否 | `false` | 删除本次没有生成到的表的 `*.gen.go`（表改名或删除时用） |

`datasource` 的子字段。填了 `url` 就忽略其余字段：

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `url` | 否 | 完整连接串 |
| `host` | 否 | 默认 `127.0.0.1` |
| `port` | 否 | 默认 `5432` |
| `user` | 用 `url` 时不需要 | 用户名 |
| `password` | 否 | 密码 |
| `dbname` | 用 `url` 时不需要 | 库名 |
| `sslmode` | 否 | 默认 `disable` |
| `schema` | 否 | 默认 `public` |

`url` 和 `password` 里可以写 `${VAR}` 或 `$VAR` 引用环境变量，避免把密码提交进仓库。引用的变量没有设置时会报错，不会被悄悄替换成空值。

## 5. 执行规则

### 5.1 路径解析

- 所有相对路径都相对于**配置文件所在的目录**解析，与在哪个目录执行命令无关。也可以直接写绝对路径。
- `output` 相对于配置文件所在目录。
- `dir_api`、`dir_rpc`、`dir_lib`、model 条目的 `dir`、`swagger_dir`、`dart_dir`、`ts_dir`、`js_dir` 相对于 `output`。
- `apis[]` 条目的 `dir` 相对于 `dir_api`。
- `protos[]` 条目的 `dir` 相对于 `dir_rpc`；设置了 `dir_lib` 时，同时也是 `dir_lib` 下的目录。
- `dir_tpl`、`idl`、`proto_path` 是输入，始终相对于配置文件所在目录。
- 用 `..` 写到组目录之外的条目会被拒绝，因为它无法得到包名。

### 5.2 包名（`module`）的处理

**包名一律从配置读取，不读 go.mod。**

- api 组的 `module` 是 `dir_api` 的包名。rpc 组的 `module` 是 `dir_rpc` 的包名，`module_lib` 是 `dir_lib` 的包名。model 条目的 `module` 是 `dir` 的包名。
- 条目可以用自己的 `module`（rpc 条目还有 `module_lib`）覆盖，用于条目目录本身就是一个独立 module 的情况。
- 导入路径 = `<包名>/<包名所在目录到目标包目录的相对路径>`。

go.mod 的处理：

| 情况 | 行为 |
| --- | --- |
| 包名所在的目录下没有 go.mod | 不创建，不执行 `go mod init`。生成不依赖 go.mod |
| 有 go.mod，`module` 行与配置一致 | 不改动 |
| 有 go.mod，`module` 行与配置不一致 | 以配置为准，改写 `module` 这一行，其它内容（引号、注释、依赖）不动，并输出提示 |

所有 go.mod 在生成任何文件之前读取；有一个无法读取（例如没有 `module` 行）就整体不执行。

这是对 goctl 现有行为的一处改动。现状是：生成器通过 `util/ctx.Prepare` 读取 go.mod 来确定包名，向上找不到 go.mod 时自动执行 `go mod init <目录名>`；rpc 的 pb 导入路径按 `--zrpc_out` 所在目录的 go.mod 计算，所以 pb 和服务端不在同一个 module 时会算错。

### 5.3 rpc 组的产出

**设置了 `dir_lib` 的组**，每个 proto 条目分两部分：

| 目录 | 内容 |
| --- | --- |
| `dir_rpc/<条目 dir>` | 服务端骨架：`etc/`、`internal/`、入口文件。不含 client 封装 |
| `dir_lib/<条目 dir>` | pb（`*.pb.go`）和 client 封装，供 api 服务引用 |

- 服务端代码里引用 pb 的导入路径按 `module_lib` 计算。
- `client_only: true`：只生成 `dir_lib` 部分，不生成服务端。

**没有设置 `dir_lib` 的组**：与 `goctl rpc protoc` 的默认行为一致，pb、client、服务端都在 `dir_rpc/<条目 dir>`。

### 5.4 model 的产出

| 目录 | 内容 |
| --- | --- |
| `<dir>/<model_pkg>/` | GORM model，每张表一个 `<表名>.gen.go` |
| `<dir>/<query_pkg>/` | query：入口文件 `gen.go`，每张表一个 `<表名>.gen.go` |

生成规则：

- 可空的列、默认值与 Go 零值不同的列用指针类型。
- gorm 标签里带索引和列类型；json tag 用小驼峰。
- 类型映射：`bigint` → `int64`；`integer`、`smallint` → `int32`；`decimal`、`numeric` → `decimal.Decimal`（金额不走浮点）；其余用 gorm gen 的默认规则。
- query 文件里对 model 包的引用按配置里的包名写入（`<module>/<model_pkg>`）。gorm gen 是靠 `go list` 推断这个路径的，目录不在 go.work 里时会漏掉，这里直接补上或改正。
- 结尾检查 `<dir>/go.mod` 是否声明了生成代码需要的依赖，缺了输出提示（没有 go.mod 时不提示）。这一步只读 go.mod，不会改它。
- 生成代码需要的依赖：`gorm.io/gorm`、`gorm.io/gen`、`gorm.io/plugin/dbresolver`、`github.com/shopspring/decimal`。另外 `gorm.io/gen` 传递依赖的 `golang.org/x/tools` 版本较旧，在较新的 Go 上编译不过，需要显式执行 `go get golang.org/x/tools@latest`。

### 5.5 预检查

在生成任何文件之前，先校验**全部**条目，任何一项不合法则整体不执行，并一次性列出所有错误，每条错误带上它在配置里的位置。校验内容：

- `generate` 内的必填字段、枚举约束、互斥约束。
- `generate` 内出现未知字段时报错，避免拼写错误被静默忽略。顶层其它节点（例如已有的 `model.types_map`）不受影响。
- 同一组内条目的 `dir` 不重复；同一个目录不能同时是两个包名的根目录。
- `idl` 文件存在；`dir_tpl`、`proto_path` 是已存在的目录。
- 含 `rpc` 条目时，检查 `protoc`、`protoc-gen-go`、`protoc-gen-go-grpc` 是否在 PATH 中。
- `tables`、`exclude` 是合法的正则；引用的环境变量已设置；连接参数完整。

`--dry-run` 只执行到这里，并列出将要执行的步骤和将要改写的 go.mod。

### 5.6 执行顺序与失败处理

- 类别顺序固定为 `model` → `rpc` → `api`。
- 同一类别内按组的配置顺序，组内按条目的配置顺序。
- 一个 `apis[]` 条目内部依次执行 `api go` → `swagger` → `dart` → `ts` → `js`，只执行配置了的步骤。
- 任一步失败立即停止，输出类别、组、条目和原因，退出码为 `1`。已完成的步骤不回滚。
- 每一步输出一行执行结果，`--verbose` 时附上等价命令行；末尾给出汇总。

### 5.7 重复执行

- **不覆盖**（需要手工维护的文件）：api 的 handler、logic、config、svc、入口文件；rpc 的 logic、svc、config、etc、入口文件。
- **每次都重新生成**：api 的 `routes.go`、`types.go`；rpc 的 pb 和 `internal/server/*_server.go`（goctl 原有行为，新增 rpc 方法时自动补上）；swagger、dart 的全部产物；ts 和 js 的接口文件与类型文件；GORM 的全部产物。
- **只在不存在时创建**：`gocliRequest.ts` 和 `gocliRequest.js`，可以直接改成项目自己的请求封装。
- 与 `goctl api go` 一样，`.api` 文件会被就地格式化。

## 6. JavaScript 生成器（`goctl api js`）

goctl 原本没有 JavaScript 生成器。`goctl api ts` 的模板只有三个很小的文件，而且是内嵌的；接口函数、类型定义这些主体内容是 Go 代码直接拼出来的 TypeScript。只换模板改不成 JavaScript，所以新增一个生成器。

- **命令**：`goctl api js -api <idl> -dir <dir> [-caller webapi] [-unwrap]`，参数与 `goctl api ts` 相同。可以单独使用，不依赖 `goctl workspace`。
- **产出**：一个目录三类文件，与 ts 一一对应，扩展名为 `.js`：

  | 文件 | 内容 |
  | --- | --- |
  | `<service>.js` | 每个路由一个导出函数 |
  | `gocliRequest.js` | 请求封装，基于 `fetch`，是 ts 版 `gocliRequest.ts` 的 JavaScript 版 |
  | `<service>Components.js` | 类型定义，有类型时才生成 |

- **函数签名与 ts 客户端一致**（去掉类型）：查询参数、body、请求头、路径变量。类型用 JSDoc 标注（`@param`、`@returns`、`@typedef`、`@property`），编辑器照常提示。例如：

  ```js
  /**
   * @param {components.ReqParams} params
   * @param {components.Req} req
   * @param {string} name
   * @returns {Promise<components.Resp>}
   */
  export function greet(params, req, name) {
  	return webapi.get(`/api/greet/from/${name}`, params, req)
  }
  ```

- **语法**：ES module（`import` / `export`），没有类型标注，可以直接在 Vue 3 + Vite 的 JavaScript 项目里使用。
- **模板可以覆盖**：三个文件都由模板渲染，模板放在 `<dir_tpl>/js/` 下（`handler.tpl`、`components.tpl`、`request.tpl`），`goctl template init` 会生成它们的默认版本。所以请求封装可以换成项目自己的实现（比如对接 axios 实例），函数的写法也可以调整。路由和类型由生成器解析成结构化数据交给模板。
- **实现位置**：`tools/goctl/api/jsgen/`。解析和路由遍历的逻辑与 `tsgen` 共用（在 `api/util` 中），不复制两份。

## 7. 兼容性与前置条件

### 7.1 现有的命令

`goctl api go`、`goctl rpc protoc`、`goctl api ts`、`goctl api swagger`、`goctl api dart` 的行为不变，输出与改动前逐字节一致。包名读配置只通过新增的可选入口生效，只在 `goctl workspace` 里使用。

### 7.2 现有的 goctl.yaml

`goctl.yaml` 已经被 goctl 使用：`model.types_map` 用于 `goctl model` 的类型映射，由 `goctl config init` 生成。

- 新配置放在独立的 `generate` 节点下，`model.types_map` 原样保留，两者互不影响。这也是不把 `api`、`rpc` 等直接放在顶层的原因：顶层的 `model` 已经被占用。
- 只含 `model.types_map` 的旧 `goctl.yaml` 仍然有效。
- `goctl config init`、`goctl config clean` 和 `goctl model` 的行为不变。

### 7.3 依赖

goctl 新增了 GORM 相关的依赖，版本与 `cli-gorm-gen` 使用的一致：`gorm.io/gorm v1.31.2`、`gorm.io/gen v0.3.29`、`gorm.io/driver/postgres v1.6.2`，以及它们的传递依赖。已有依赖的版本没有变化。

### 7.4 前置条件

- `rpc` 条目需要 PATH 中有 `protoc`、`protoc-gen-go`、`protoc-gen-go-grpc`，与 `goctl rpc protoc` 相同。
- `model` 条目需要能连上 PostgreSQL，目前只支持 PostgreSQL。
- `dart` 步骤：PATH 中有 Dart SDK（`dart` 命令）时，生成后会自动执行 `dart format`；没有时只输出一条日志，不影响生成结果。

## 8. 与 `cli-gorm-gen` 的差异

`model` 一节取代了项目里的 `cli-gorm-gen`，行为以它为基准，有以下几处不同：

| | `cli-gorm-gen` | `goctl workspace` 的 `model` |
| --- | --- | --- |
| 包名 | 读 `<目录>/go.mod`，没有 go.mod 就拒绝生成 | 读配置里的 `module`，不需要 go.mod |
| model 包目录 | 固定 `wallet_model` | `model_pkg`，默认 `model` |
| `prune` | 只匹配 `*.utils_gen.go`，而 gorm gen v0.3.29 不产生这种文件，所以实际什么都不删 | 删除没有生成到的表的 `*.gen.go`（model 和 query 两个目录），保留入口文件 `gen.go` |
| 表名匹配 | 逗号分隔的字符串 | 列表或逗号分隔的字符串 |
| 密码 | 读环境变量 `CLI_GEN_PG_PASSWORD` | 在配置里写 `${VAR}`，变量名自定 |
| `--dry-run` | 连库列出匹配的表 | `goctl workspace --dry-run` 不连库 |
| 输出目录 | `<lib-root>/lib-<mod>` | `dir`，任意目录 |

## 9. 首版不包含

- `goctl api new`、`goctl rpc new`：它们是用内置模板新建服务，不是从已有 IDL 生成。
- `kt`、`java`、`doc` 三种客户端和部署文件（`docker`、`kube`、`gateway`）。写法上可以按 `kt_dir`、`kube_*` 的方式扩展，首版不实现。
- `goctl model` 原有的 sqlx、mongo 生成（它们仍可单独通过 `goctl model` 命令使用）。

## 10. 验收标准

每一条都有自动化测试覆盖（`tools/goctl/workspace`、`tools/goctl/model/gormgen`、`tools/goctl/api/jsgen`）。

1. 用 [goctl.yaml](goctl.yaml) 的配置执行 `goctl workspace`，生成的文件与逐条手动执行等价命令的结果一致，导入路径按配置里的包名生成。
2. 一个组里有多个 IDL 文件时，每个文件都生成对应的服务，输出目录各自独立。
3. 设置了 `dir_lib` 的 rpc 组：pb 和 client 在 `dir_lib`，服务端骨架在 `dir_rpc`，服务端代码里 pb 的导入路径按 `module_lib` 生成，不需要事后修改。
4. 包名所在的目录没有 go.mod 时不创建 go.mod；go.mod 的 `module` 行与配置不一致时被改写，其它内容不动。
5. 连续执行两次，第二次不改动任何需要手工维护的文件。
6. 配置有误时不生成任何文件，并一次性列出全部错误。
7. 在任意目录执行 `goctl workspace /path/to/goctl.yaml`，结果与在配置文件所在目录执行相同。
8. 只含 `model.types_map` 的旧 `goctl.yaml`，`goctl model` 命令行为不变。
9. `goctl workspace --help` 和 `goctl api js --help` 的帮助文本完整。
10. 去掉 `swagger_dir`、`dart_dir`、`ts_dir`、`js_dir` 后，只生成 Go 服务，不执行对应的命令。
11. `goctl api js` 生成的文件语法合法（`node --check` 通过）；与 `goctl api ts` 的导出函数、参数一致；用 `<dir_tpl>/js/` 下的模板能改变产出。
12. `model`：对真实的 PostgreSQL 生成，类型映射、指针规则、json tag、model 导入路径正确，生成的代码可以编译；`prune` 删除过期文件并保留 `gen.go`。

## 11. 测试

```bash
cd tools/goctl

# 不依赖外部环境的测试
go test ./workspace/ ./model/gormgen/ ./api/jsgen/ ./api/util/

# 连库的集成测试：需要 PostgreSQL，测试自己建表并在结束时删表
GOCTL_TEST_PG_DSN="host=127.0.0.1 port=5432 user=<用户> password=<密码> dbname=<库> sslmode=disable" \
  go test ./workspace/ ./model/gormgen/
```

- 不设置 `GOCTL_TEST_PG_DSN` 时，连库的测试会被跳过。
- `goctl api js` 的语法校验需要 `node`，没有安装时该断言被跳过，其余断言照常执行。
- goctl 的测试套件有两个已知的副作用（见根目录 `CLAUDE.md`）：会删除 `tools/goctl/api/gogen/jwt.api`，会往 `~/.goctl/<版本>/` 写模板。新增的 `js` 模板测试使用独立的临时目录，没有第二个副作用。

## 12. 附带修复：`pathx.ReadLink`

实现过程中发现 goctl 的一个既有问题：macOS 上 `/tmp`、`/var` 是相对的符号链接（指向 `private/tmp`），`util/pathx.ReadLink` 把相对目标当成了相对当前工作目录，于是 `/tmp/xxx` 被解析成 `<工作目录>/private/tmp/xxx`。结果是放在 `/tmp` 下的项目执行 `goctl rpc protoc`、`goctl api go` 时，读取 go.mod 失败并回退去执行 `go mod init`，报 `go.mod already exists`。已修复并加了测试。

## 13. 历史上的待确认事项

设计阶段确认过的结论，均已按此实现：

- 命令名为 `goctl workspace`。
- 包名从配置读取；go.mod 的 `module` 行以配置为准；没有 go.mod 时不执行 `go mod init`。
- rpc 组里 `dir_rpc` 放服务端骨架，`dir_lib` 放 pb 和 client；包名拆成 `module` 和 `module_lib`。
- 前端代码：TypeScript 用现有的 `goctl api ts`，JavaScript 新增 `goctl api js`。
- `model` 一节改为生成 GORM（原 `cli-gorm-gen` 的功能），原工具可以删除。
- `name` 只用于日志和报错定位。
- `apis[]`、`protos[]` 条目的 `dir` 相对于组的 `dir_api`、`dir_rpc`；`swagger_dir`、`dart_dir`、`ts_dir`、`js_dir` 相对于 `output`；每个 IDL 条目的输出各自独立。
- 键名统一用下划线。
- 现有命令保持不变。
