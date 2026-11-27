# CLAUDE.md

本文件为 Claude Code (claude.ai/code) 在本仓库中处理代码时提供指引。

## 仓库结构

go-zero 是一个 Go 的 Web + RPC 微服务框架。仓库包含**两个相互独立的 Go module**：

- **框架**——仓库根目录，module 为 `github.com/zeromicro/go-zero`：`core/`、`rest/`、`zrpc/`、`gateway/`、`mcp/`、`internal/`。
- **goctl**——`tools/goctl/`，独立 module：代码生成 CLI（`goctl api`、`goctl rpc`、`goctl model` 等）。

goctl 的 `go.mod` 依赖的是*已发布*的框架版本，而不是当前工作区的代码。因此根目录下的 `./...` 不包含 goctl（其命令需在 `tools/goctl` 下执行），并且在 goctl 的 `go.mod` 升级、或根目录存在（已被 git 忽略的）`go.work` 同时覆盖两个 module 之前，框架侧的改动都不会影响到 goctl。

## 常用命令

### 框架（仓库根目录）

```bash
go build ./...
go vet -stdmethods=false $(go list ./...)  # CI 的 lint 步骤；有意关闭了 stdmethods 检查
go mod tidy -diff                          # 若 tidy 会改动 go.mod/go.sum，CI 会失败
go test -race ./...                        # 全量测试；需要几分钟
```

### goctl（`cd tools/goctl`）

```bash
go build ./...
go build -o goctl goctl.go                 # 或 `make build`（还会 strip，并在装有 upx 时压缩）
go test ./...                              # 整个 module
go test -race ./rpc/...                    # CI 中 goctl 唯一执行的测试；需要 PATH 中有 protoc、protoc-gen-go、protoc-gen-go-grpc
```

### 运行单个测试

```bash
go test -race -run '^TestPeriodLimit_Take$' ./core/limit/           # 单个测试
go test -run '^TestGetHosts$/^single_host$' ./zrpc/resolver/internal/targets/  # 表驱动测试中的单个用例（`-run` 各段都是正则）
go test -race -count=1 ./core/stores/redis/                          # 单个包，绕过测试缓存
```

### 测试套件的已知行为

- **goctl 的测试有副作用。** 它们会删除已跟踪的文件 `tools/goctl/api/gogen/jwt.api`（`TestApiHasJwt*` 会写入该路径，并在 `defer os.Remove` 中删除）：运行后执行 `git restore tools/goctl/api/gogen/jwt.api`，且绝不要提交这个删除。它们还会把默认模板写入真实的 `~/.goctl/<goctl 版本>/api` 和 `.../model`，因为 `api/gogen` 和 `model/sql/gen` 中的模板测试没有像 mongo 的模板测试那样重定向 goctl home（`pathx.RegisterGoctlHome`）。
- `TestRedisMetric`（`core/stores/redis`）请求的是写死的 `127.0.0.1:6060`，即 devserver 的默认端口。如果它在全量运行中失败，说明当时是该端口上的其他进程做了应答；单独重跑该包即可。
- 不需要任何外部服务（CI 机器上也没有）：Redis 用 miniredis（`core/stores/redis/redistest`），SQL 用 sqlmock（`core/stores/dbtest`），etcd 和 mongo 使用生成的 mock。
- 唯一的例外是 GORM 生成的集成测试（`model/gormgen` 的 `TestGeneratePostgres`、`workspace` 的 `TestRunModel`）：只有设置了 `GOCTL_TEST_PG_DSN` 才运行，测试自己建表并在结束时删表。`goctl api js` 的语法校验需要 `node`，没有安装时跳过该断言。
- CI 不对 goctl 执行 vet；在那里执行 `go vet` 会报告 `test/test.go` 和 `migrate/cancel.go` 中既有的问题。
- PR 还会通过 reviewdog 运行 staticcheck，并禁用 `SA1019`、`SA1029` 和 `SA5008`。
- `tools/goctl/test/main.sh`（基于 Docker 的 mongo model 生成）是 `go test` 之外的集成测试脚本。

## Git 约定

- `.gitignore` 先忽略一切，再只重新包含带扩展名的文件。无扩展名的文件除非在白名单里（`Dockerfile`、`Makefile`、`OWNERS`），否则会被忽略。`**/adhoc/`（部分文档提到的临时示例目录）、`**/WARP.md` 和 `go.work` 也被忽略。
- 提交标题格式为 `type(scope): subject`，type 取 `fix`、`feat`、`chore`、`test`、`docs`、`perf`、`refactor` 或 `ci`。
- goctl 通过推送 `tools/goctl/vX.Y.Z` 标签发版；标签与 `tools/goctl/internal/version/version.go` 中的 `BuildVersion` 不一致时，`version-check.yml` 会失败。

## 架构

### 所有服务的启动方式相同

1. `conf.MustLoad(file, &c)`（`core/conf`）按扩展名选择加载器（`.yaml`、`.yml`、`.json`、`.json5`、`.toml`），统一转成 JSON（`internal/encoding`），再经 `core/mapping` 以键名大小写不敏感的方式反序列化。
2. 配置结构体的规则写在 `json` 标签里：没有标签表示必填；`optional`；`default=v`；`options=a|b`；`range=[0:1000)`；`inherit`（键也可以从上层层级读取）；`optional=!other`（两者必须且只能提供一个）；`env=VAR`（该环境变量有值时直接取用它）。普通整数的 `Timeout` 字段单位是毫秒，`time.Duration` 类型的字段使用 `30s` 这样的字符串。
3. `rest.RestConf`、`zrpc.RpcServerConf` 和 `mcp.McpConf` 都内嵌了 `service.ServiceConf`。`ServiceConf.SetUp()` 是唯一的启动引导点——`rest.NewServer` 和 `zrpc.NewServer` 会调用它，两者都不用的服务则通过 `MustSetUp()` 显式调用——负责初始化 `logx`、链路追踪和 Prometheus agent、信号处理与优雅退出（`core/proc`）、指标上报、devserver（metrics、`/healthz`、pprof，默认端口 6060）以及持续剖析。
4. 只有 `pro` 模式会开启自适应卸载（`core/load`）和指标上报；`dev`、`test`、`rt`、`pre` 都会把两者关掉。

`core/mapping` 同时也用于解析 HTTP 请求：`httpx.Parse` 从路径变量（`path` 标签）、表单（`form`）、请求头和 JSON body（`json`）填充结构体，并把同样的 `optional/options/default/range` 规则当作校验来执行。

### `rest`——HTTP

`rest.MustNewServer(c, opts...)` → `AddRoutes(routes, routeOpts...)` → `Start()`；路由在服务启动时才绑定。

- 路由：`router/patrouter.go` 为每个 HTTP method 维护一棵 `core/search` 树；`:name` 段会成为路径变量。
- 每个路由有自己的中间件链，由 `engine.bindRoute`（`rest/engine.go`）按固定顺序组装，每一环都受 `RestConf.Middlewares` 控制（默认全部为 `true`）：Trace → Log → Prometheus → MaxConns → Breaker → Shedding → Timeout → Recover → Metrics → MaxBytes → Gunzip → JWT/签名（`WithJwt*`、`WithSignature`）→ 通过 `server.Use` 添加的中间件 → handler。Breaker、MaxConns、Shedding 和 Timeout 拒绝请求时都返回 503。
- `rest.Middleware` 的类型是 `func(next http.HandlerFunc) http.HandlerFunc`；`rest.ToMiddleware` 用于适配 `func(http.Handler) http.Handler` 这种形式。`WithChain` 会替换内置的中间件链，但 JWT 和 `Use` 添加的中间件仍会被追加。
- CORS（`WithCors*`）包裹的是路由器，而不是中间件链。
- `rest.NewServerless(server)` 把同一个 server 以 `http.Handler` 的形式暴露出来，不监听端口。

### `zrpc`——gRPC

是对 grpc-go 的一层薄封装：`zrpc.NewServer(c, register)` 和 `zrpc.NewClient(c)`。

- 服务端：`internal.NewRpcServer`；配置了 `Etcd` 时则是 `NewRpcPubServer`（通过 `core/discov` 注册自身）。`zrpc/server.go` 安装拦截器——一元调用：Trace → Recover → Stat → Prometheus → Breaker → Shedding → Timeout → Auth；流式调用：Trace → Recover → Breaker → Auth。gRPC 健康检查服务默认开启。
- 客户端的目标地址来自 `RpcClientConf.BuildTarget()`：`Endpoints` → `direct:///`，`Target` 原样使用，否则 `Etcd` → `etcd:///`。resolver 的 scheme 定义在 `zrpc/resolver`（`direct`、`discov`、`etcd`、`k8s`）；构建标签 `no_k8s` 会去掉 Kubernetes resolver。负载均衡器有 `p2c_ewma`（默认）和 `consistent_hash`（配合 `zrpc.SetHashKey`）。
- 客户端拦截器：Trace → Duration → Prometheus → Breaker → Timeout。
- `zrpc.NewProxy(backend)` 返回一个连到 `backend` 的 `*grpc.ClientConn`，并使用从调用方 context 中解析出的 app/token 做认证。

### `gateway` 和 `mcp`

- `gateway`：`Server` 内嵌了 `*rest.Server`；`build()` 把每个 `Upstream`（`Grpc` 或 `Http`，二者互斥）转换成路由。gRPC 路由来自 `google.api.http` 注解或 `Mappings`，通过 `grpcurl` 调用，描述信息取自 `ProtoSets`（`.pb` 描述文件）或服务端反射。
- `mcp`：把官方的 MCP Go SDK 承载在 `rest.Server` 上，传输层为 SSE（默认）或 Streamable HTTP；`mcp.AddTool` 以及 `mcp/types.go` 中的 SDK 类型别名，让用户代码无需直接导入该 SDK。

### `core` 的约定

- 弹性组件按名称区分、并在服务内共享：`breaker.GetBreaker(name)`、`load.NewAdaptiveShedder`、`stat.NewMetrics`。`core/limit` 提供基于 Redis 的周期限流器和令牌桶限流器。
- 并发工具：`mr`（MapReduce）、`executors`（批量/定时聚合）、`threading`（`GoSafe`、`RoutineGroup`）、`syncx`（`SingleFlight`）、`rescue`。
- 存储层：`sqlx`（`SqlConn`；每个方法都有对应的 `Ctx` 版本；`WithReadPrimary/WithReadReplica/WithWrite` 用于指定读写路由）、`sqlc`（`CachedConn`，基于 `stores/cache` 的 cache-aside）、`redis`、`mon` + `monc`（mongo，不带缓存和带缓存）、`kv`、`postgres`。MongoDB 的包名是 `mon`，不是 `mongo`。
- 贯穿全局的写法：不带 `Ctx` 的方法内部以 `context.Background()` 委托给 `Ctx` 版本；`Must*` 构造函数通过 `logx.Must` 在出错时退出；函数式 `Option`；配置类型命名为 `XxxConf`，以便并排内嵌；请求处理路径中的日志使用 `logc`（它就是 `logx`，只是会从 context 中取出 trace 字段）。
- `mon` 和 `discov` 的 mock 通过 `go generate` 重新生成（`mockgen` 指令位于源文件开头）。

### goctl 内部

- **CLI**：每个子命令包（`api`、`rpc`、`model`、`gateway`、`kube`、`docker`、`quickstart` 等）导出一个用 `internal/cobrax` 构建的 `Cmd`，并在 `cmd/root.go` 中注册。flag 通常声明在 `<pkg>/cmd.go`，但帮助文本不在那里：`MustInit` 会按点分键（`goctl.api.go.style`）到 `internal/flags/default_en.json` 中查找，所以新增命令或 flag 时需要在那个文件里加条目。
- **生成流水线**：解析 → `spec` → 模板。模板是 `//go:embed` 内嵌在各生成器旁边的 `.tpl` 文件，通过 `pathx.LoadTemplate(category, file, builtin)` 渲染；只要 `~/.goctl/<goctl 版本>/<category>/<file>` 存在，就会优先使用它。那里的副本会遮蔽内置模板，所以修改内置模板后要执行 `goctl template update -c <category>`。`--style`（默认 `gozero`，也可用 `go_zero`、`goZero`）控制生成文件的命名。`util/ctx.Prepare` 会向上查找最近的 `go.mod` 来计算导入路径，找不到时执行 `go mod init`。
- **`.api` 的解析有两套实现**，都产出 `api/spec.ApiSpec`：手写的 `pkg/parser/api`（默认；`api/format` 也基于它）和 `api/parser/g4` 中旧版的 ANTLR 解析器（语法定义在 `ApiLexer.g4`/`ApiParser.g4`）。`api/parser.Parse`、`api/format` 以及 `model/sql/converter` 中的 SQL 类型转换都以 `env.UseExperimental()` 为开关——即 `~/.goctl/env` 中的 `GOCTL_EXPERIMENTAL`，默认开启；`goctl env -w GOCTL_EXPERIMENTAL=off` 会切回旧路径。语法变更必须同时落到两套解析器中。所有语言的生成器（`gogen`、`tsgen`、`dartgen`、`javagen`、`ktgen`、`docgen`、`swagger`）消费的是同一个 `ApiSpec`。
- **`goctl api go`**（`api/gogen.DoGenProject`）：`genEtc`、`genConfig`、`genMain`、`genServiceContext`、`genTypes`、`genRoutes`、`genHandlers`、`genLogic`、`genMiddleware`。它们都经过 `genFile`，已存在的文件不会被改动——只有 `routes.go` 和 `types.go` 例外，它们每次都会被删除并重新生成。
- **`goctl rpc protoc`（`rpc/cli` → `rpc/generator`）**：先调用 `protoc` 生成 `.pb.go`，再基于自己的 proto 解析器（`rpc/parser`）渲染 `etc`、`config`、`svc`、`logic`、`server`、`main` 以及客户端封装。已存在的文件不会被覆盖（`SaveTo(…, false)`），只有 `internal/server/*_server.go` 例外，它每次都会重新生成。pb 的导入路径在 `mkdir.go` 的 `dirPackage` 里计算：pb 目录属于哪个 module，就按哪个 module 算。
- **`goctl model`**（`model/sql`、`model/mongo`）：`ddl` 解析 DDL，`datasource` 读取 `information_schema`。`<table>_model_gen.go` 总是会被重写；`<table>_model.go` 是用户自己的文件，从不被改动。数据库类型到 Go 类型的映射表是内嵌的 `config/default.yaml`，可以通过项目根目录下的 `goctl.yaml` 覆盖（`goctl config init`）。
- **`goctl workspace`（`tools/goctl/workspace`）**：按 `goctl.yaml` 的 `generate` 节点一次生成 model、rpc、api 及其衍生的 swagger、dart、ts、js，顺序是 model → rpc → api。只做编排：每一步都调用现有生成器的入口。与其它命令不同的是**包名只取自配置**（`module`、`module_lib`），不读 go.mod，也从不执行 `go mod init`；`go.mod` 已存在且 `module` 行与配置不一致时改写那一行。现有命令走原来的 `util/ctx.Prepare`，行为不变；读配置包名的入口是 `ctx.NewProjectContext`、`gogen.DoGenProjectWithContext` 和 `ZRpcContext.ProjectContext` / `PbModulePath` / `PbModuleDir`。构建计划时先校验整份配置（`generate` 内的未知字段报错，顶层其它节点忽略），全部通过才开始生成。说明文档在 `docs/goctl-workspace.md`，示例配置在 `docs/goctl.yaml`。
- **`goctl api js`（`api/jsgen`）**：`goctl api ts` 的 JavaScript 版，函数签名与 ts 客户端一致，类型用 JSDoc 标注。三个文件都由模板渲染（`handler.tpl`、`components.tpl`、`request.tpl`，可用 `dir_tpl/js/` 覆盖）。与语法无关的路由逻辑在 `api/util/route.go`，由 `tsgen` 和 `jsgen` 共用。`gocliRequest.ts` 和 `gocliRequest.js` 只在不存在时创建，所以可以直接改成项目自己的请求封装。
- **GORM 生成（`model/gormgen`）**：读取 PostgreSQL 表结构，用 `gorm.io/gen` 生成 model 和 query，取代了旧项目里的 `cli-gorm-gen`。gorm gen 靠 `go list` 推断 model 包的导入路径，目录不在 go.work 里时会漏掉，所以生成后由 `FixModelImport` 按配置的包名补上或改正。goctl 因此依赖 `gorm.io/gorm`、`gorm.io/gen`、`gorm.io/driver/postgres`，版本与生成代码要用的保持一致。
- **`.api` 里路由的描述**：只有 `@doc` 注解（写在 `@handler` 之前）会进入生成结果；写在 `@handler` 上方的普通注释不会成为路由的描述。

## 参考

- `.github/copilot-instructions.md` 中有 issue 处理约定（分类、就地把中文 issue 和评论翻译成英文）。其中指向代码的部分已经过时：它提到的 `stores/mongo/`、`mongtest` 和 `adhoc/` 在代码树中都不存在。
- README 指向了 `zeromicro/ai-context`（工作流指引）和 `zeromicro/zero-skills`（goctl 模式），适用于*使用*框架而非修改框架的任务。
