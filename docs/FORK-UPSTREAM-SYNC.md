# Fork 上游同步记录

## v0.2.30

- 合入上游 `v0.2.30`（`bbdd6de93857a7c3c1a678488f9a963ba4406896`，标签提交），保留 fork 在 `7b0e2d0cb` 之前的原生 Codex 请求身份、账号隔离、UUIDv7 会话关系、请求采集和兼容处理。
- 纳入上游 video_read 服务端桥接、逐轮用量/并发修复、Responses 输入 effort 识别、WebSocket `additional_tools` 声明 ID 保护、非流式断开排空及相关前后端修复。该标签相对 `v0.2.29` 没有新增数据库迁移。
- 冲突适配保留本地 `gateway-request-audit` 及 Codex 原生请求设计。默认指令逻辑采用上游对 GPT-6.2/6.3 的可缓存 developer 前缀，同时官方 Codex 请求继续跳过合成默认指令并保留合法工具/项目 ID。上游 CLI 兼容版本升级为 `0.177.3`，客户端 persona、代理时区和 session/thread 收敛策略继续由 fork 实现。
- `deploy/docker-compose*.yml` 固定设置 `GATEWAY_OPENAI_WS_MODE_ROUTER_V2_ENABLED=true`。生产服务器的基础 Compose 也在切换前只增加这一环境项，确保应用重启或界面更新镜像后仍自动开启 `gateway.openai_ws.mode_router_v2_enabled`。
- 验证范围包括 Go service、config、handler、server/routes 测试，前端 i18n、`vue-tsc` 和 Vite 构建。上游新增缓存默认测试按 fork 的 OAuth prompt-cache 隔离语义校正断言。

## v0.2.29

- 完整合入上游 `v0.2.29`（`b0d97176144fddc6e860a011bb43e10397650165`），覆盖从 fork 基线 `v0.2.26` 之后新增的 348 个提交；相对 `v0.2.26` 共 627 个文件变化。fork 版本更新为 `0.2.29-dev`，Go 工具链跟随上游升级到 1.27.5。
- 接入 v0.2.27-v0.2.29 的正式功能与修复，包括 GPT-6.3 Astra、API Key 中转 `default` 档位计费策略、按窗口自动重置额度、Codex 模型目录 fallback/ETag、上游出字前连接重置重试、WS 历史与续链恢复、安全审查详情客户端脱敏、Codex zstd、上游 gzip、Ollama Cloud 正式平台及跨平台账号池等。
- 迁移目录与上游 `v0.2.29` 完全一致；相对 `v0.2.26` 新增 `243_ollama_cloud_channel_monitor_provider.sql`。
- 合入时保留 fork 的原生 Codex HTTP/WS 身份与完整 TUI/exec/Desktop UA、账号作用域和 UUIDv7 会话/线程关系、按客户端 session 的指纹收敛、代理地区时间上下文、原生 item/call ID 回放、`ctco_` 输出 ID、原生请求不注入默认 instructions、Codex 流式协商头与 zstd、手动 Redis 请求采集及上游容量错误兼容门控。
- 冲突合成重点：
  - 保留 fork 的“官方原生 Codex 不执行通用 item-ID sanitizer”规则，同时采用上游基于已解析 `input` 零拷贝视图的新 sanitizer，兼容路径和生产路径继续清理非法 ID。
  - 保留 fork 的 `nativeCapacityErrors` 版本门控，客户端错误同时应用上游新增的安全审查 `misalignment` 脱敏。
  - 保留 fork 的 WebSocket 原始客户端载荷、执行作用域与身份收敛，同时接入上游的后续 turn 窗口继承、previous-response 恢复、HTTP bridge 历史边界与同账号连接重置重试。
  - ExternalMessage、heartbeat、namespace 和 turn metadata 采用上游最新实现；移除 `sub2api-codex-*` 明文请求标记，并继续使用按客户端 session 隔离的 UUIDv7。
- 验证：Go 1.27.5 的 `cmd/server`、`internal/service`、`internal/handler` 全量测试通过；后端所有包测试中仅保留已有 Windows 环境限制（symlink 与缺少 `sh`），并行长租约计时用例外另行连续 3 次通过。前端 397 个测试文件、3,359 项测试通过，i18n、`vue-tsc`、ESLint 和 Vite 生产构建通过。本次未部署生产。

## 2026-12-12：Codex 0.177.1 协议收敛与反识别加固

- 对照官方 `openai/codex` 稳定版 `rust-v0.177.1`（`68bee04c62461278e97c4b88a9b04770aaa8539b`）复核原生 Responses 请求结构。字段顺序补齐 `prompt_cache_options` 与 `request_country`，原生 HTTP/WS 仍不发送 legacy `Version` 头。
- 移植官方 sub2api `v0.2.28` 中的 ExternalMessage 修复（`6a8fca6b4`）：无 `call_id` 且带 `name`/`namespace` 的 standalone `function_call_output` 不再把 `id` 提升为 `call_id`，非 compact、非 namespace 摊平路径保留其 namespace；上游明确拒绝该字段时仍可通过反应式重试移除。
- 移植长对话 heartbeat 修复（`d29660bfd`）：`automation_update` 可与明确的 historical call、`previous_response_id`、合法兄弟 delegation 及 agent standalone context 共存；`<instructions>` 按外层信封边界提取，支持正文中的字面量 `</instructions>`，同时拒绝重复字段和分裂信封。
- 移除 Codex 图片桥接与 Spark 图片能力提示中的 `sub2api-codex-*` 明文标签。功能提示仍保留，但请求正文不再直接携带产品标识；幂等判断改为完整提示文本匹配。
- 完整合法 Desktop UA 继续逐字保留；不完整 Desktop UA 不再回填固定的 `0.169.0-alpha.11.1` 旧版本和 app build。缺失身份统一使用当前 CLI 兼容回退，编译期基线更新为 `0.177.1`。
- 指纹 `session`/`full` 模式的 session/thread 改为按账号种子叠加客户端原始 session 确定性派生 UUIDv7。不同真实 Codex 会话不再共享同一个账号级 session/thread，重试仍保持稳定；`device` 模式仍只收敛 installation ID。
- `environment_context` 与 `codex_apps_client_time_context` 只改写 `input[].type=message` 的文本内容。`function_call_output`、工具参数、源码/文档回显及其他顶层字符串不再被递归改写。
- 本次未整体合并 `v0.2.28`，也未部署；后续合并上游时需保留上述 fork 原生身份、UUIDv7 与协议收敛补丁。

## v0.2.26

- 合入上游 `v0.2.26`（`9494105c7e350937a61bd78b3f913a5a10867f58`），fork 版本更新为 `0.2.26-dev`。
- 代理列表同时提供 fork 的时区和上游新增的探测时间。Codex 原生账号和会话处理沿用此前的 fork 实现。
- 原生 Responses 透传 Codex 流式协商头，WebSocket 按实际握手值复用连接。工具历史保留合法的 `ctco_` item ID。Codex `0.172.0` 起接收原生过载码和上游 `Retry-After`。

## v0.2.25

- 合入上游 `v0.2.25`（`348997267d756eab5729bb6b78a275a15d18796a`），fork 版本更新为 `0.2.25-dev`。
- 采集列表按页返回请求摘要，默认每页 20 条。详情按 ID 读取完整记录，旧会话继续可读。
- WebSocket 透传合入上游的重复字段检查，沿用 fork 的 Codex 请求身份和采集逻辑。管理服务接入上游新增的平台配额依赖。

## v0.2.23

- 合入上游 `v0.2.23`（`5af9afb588c4b014b3df9db7d4073af1f8ae01b6`），相对 v0.2.21 新增 219 个提交；合并前 fork 为 `70b6f6216`。保留已有提交历史，版本更新为 `0.2.23-dev`，Go 工具链升级到 1.27.4。
- 上游标签内 VERSION 为上一版 0.2.22；fork 合并提交通过显式 VERSION 值声明 0.2.23-dev。
- 原生 TUI / exec / Desktop UA 保留、Desktop 独立 build、账号与会话关系、代理时区、zstd 及手动请求采集沿用现有设计。
- 会话缓存键采用上游新规则：对比 body session_id 和客户端原始 session-id。临时分叉保留父会话缓存键，同时保留自己的 body 会话身份；回归同时验证连字符 session-id，避免只比较两个缺失的旧 session_id 头。
- 合并上游 additional_tools 声明 UUID 与引用映射，同时保留原生调用 ID 的保护条件。相应用例按真实 TUI 请求验证声明归一化及原生 message/reasoning ID 保留，兼容路径的默认清理规则继续由既有用例覆盖。
- 纳入流式空闲超时与首输出切换预算、Ultrafast 分组和渠道计价等上游更新。新增 3 项迁移：分组 Ultrafast 开关、分组用量汇总重建状态/失效函数、渠道 Ultrafast 价格倍率。
- 部署仍校验镜像/二进制版本、ELF 与执行权限、健康、前端资源、数据挂载及迁移器 TrimSpace 后的 SQL 校验和；部署前备份数据库、Redis、应用数据与配置，并保留旧镜像。

## 2026-11-16：原生 Codex UA 修复

- 对照官方 `rust-v0.169.0` 的 TUI / exec 初始化和 UA 构造逻辑，原生 HTTP、透传 HTTP、WebSocket 保留完整合法官方 UA 的客户端名、引擎版本、系统、终端和尾标，并从 UA 配对 originator。
- Linux 采集值 `codex-tui/0.169.0 (Ubuntu 24.4.0; x86_64) xterm-256color (codex-tui; 0.169.0)` 不再被改成 codex_cli_rs，也不再丢失 TUI 尾标。
- Desktop 采集值 `Codex Desktop/0.169.0-alpha.11.1 (Windows 10.0.26200; x86_64) unknown (Codex Desktop; 26.1111.21308)` 完整保留。未来客户端携带的新版本和 build 同样沿用；该采集值仅作为缺失 UA 时的 Desktop 回退模板。
- 真实官方 UA 优先确定客户端身份；工作区路径描述执行环境，不能把 Linux TUI 或 macOS Desktop 改装成 Windows 客户端。缺失完整 UA 时再参考 body 元数据、header 元数据及 originator 选择回退。
- 只有 originator 或不完整 UA 时，codex-tui / codex_exec 分别生成自己的回退 UA 和尾标；无法识别的客户端使用库级 codex_cli_rs 回退。回退 CLI 基线更新到 0.169.0 / Ubuntu 24.4.0，仍支持版本设置及自动同步。
- 显式 ForceCodexCLI 保持最高优先级；账号级完整 UA 覆盖次之。账号 CLI 指纹继续跟随后台版本设置，保留 TUI/exec 身份；账号 Desktop 覆盖保留其独立引擎版本和 app build。
- 原生推理的全部身份分支均不添加 legacy Version 头；后台鉴权、模型探测等无具体客户端的兼容路径继续使用原有规范身份机制。
- 增加两条真实采集值、后续 Desktop build、TUI/exec、跨系统工作区、缺失/非法 UA、显式覆盖及 HTTP/WS 一致性回归。此次修复范围为 UA 与 originator 配对，账号隔离、请求压缩及其他请求处理保持原有策略。
- 验证：Go 1.27.3 服务层 unit 测试通过（全进程堆快照用例独立通过）；UA 定向、OpenAI 身份与请求压缩回归通过；首 token 耗时用例首轮出现 1ms 边界波动，连续复测 3 次及最终整包执行均通过；Linux amd64 含前端 embed 构建通过并核验 ELF 文件头。本次未部署或进行真实上游调用。

## v0.2.21

- 上游：`Wei-Shaw/sub2api` 的 `v0.2.21` 标签，提交 `10ba8f9b4`。
- 合并前 fork：`hellojingbo/sub2api` 的 `33fdfa6d1`，基于上游 `b0a02a330`（0.2.17）。
- 合并方式：merge，保留 fork 原有 7 个提交及其历史；纳入上游新增的 309 个提交。
- Fork 版本：`0.2.21-dev`。上游标签内的 VERSION 文件仍为 `0.2.20`，其构建脚本通过精确标签识别发布版本；fork 合并提交不处于该标签，因此显式更新版本文件。

### 保留的请求设计

- 根据客户端选择 Ubuntu CLI、Windows CLI 或 Windows Desktop 的 Codex UA、originator 和元数据；原生推理请求不发送 legacy Version 头。
- 使用连字符形式的 session-id、thread-id、x-client-request-id；账号间隔离，保留根会话三者相等、子线程独立及 turn/window 关联，维持 UUIDv7 形态。
- body client_metadata 为主要来源，WebSocket 头作为回退；保持 header/body 身份一致及原有 JSON 字段顺序策略。
- 原生 Codex 请求不补入默认 instructions；保留合法工具调用 ID 及配对关系，兼容路径继续执行必要的协议修正。
- 按有效代理地区改写请求中已有的 environment_context 和 Codex 客户端时间上下文；缺失时不主动注入。
- 原生 OAuth Responses HTTP 请求继续使用 zstd，已有编码先解码后重新编码，并更新可重放请求体和长度。
- 保留手动开始、结束、删除的 Redis 请求采集及管理页面，记录上下游可读请求体和实际 wire body。
- 保留服务容器默认 Asia/Seoul 时区及预构建二进制的可执行权限修正。

### 合并适配

- 采用上游新增的 TUI → CLI 成对身份归一化，继续使用 fork 的客户端 persona 选择。
- 保留上游 #7978：OAuth 上游仍以 SSE 请求，下游 stream=false 返回单个 JSON；compact 继续非流式。
- 上游透传入口放宽 instructions 校验后，显式排除官方 Codex 客户端的默认 instructions 注入，维持 fork 原生请求设计。
- 新增官方 Desktop 透传回归，联合验证流式/非流式响应、无默认 instructions、无 Version/conversation_id 及根会话三头关系。
- 默认 instructions 的上游用例改为验证兼容客户端，官方客户端由原生请求回归覆盖；合法工具历史另经 HTTP/WS 共用的兼容处理函数验证。
- Ollama 旧回调用例使用明确不同的短冷却时间戳，目录缓存用例为每次转发附加唯一序号，避免低精度时钟令代次或缓存地址恰好相同；生产逻辑未改动。

### 验证

- 使用 Go 1.27.3、pnpm 9.15.9。
- Codex 身份、会话、时区、合法工具历史、zstd 和 Redis 手动采集定向回归通过。
- 前端 384 个测试文件、3,110 项测试通过；i18n、vue-tsc、ESLint、Vite 生产构建通过。
- Linux amd64 静态构建（含 embed 前端）通过，并校验 ELF 文件头。
- integration 标签下的全包编译通过；本机 Docker 未启动，未执行真实 PostgreSQL/Redis 容器集成测试。
- 完整单元测试中，Windows 无符号链接权限的 `TestCgroupMemoryLimit/cgroup_path_cannot_escape_the_mount` 单独记录为环境限制；SQL 耗时断言首轮受负载影响，连续复测 3 次及 repository 全量复测通过。
- `TestInflightEstimate_AccountMappingNoDBAndBoundedMemory` 使用全进程堆快照，整包运行时出现一次超过 8 MiB 阈值的波动；保持该用例不变，独立执行并连续通过 3 次，服务层其他测试单独执行。

最终后端 61 个有测试的包通过验证：其余 60 个包整包通过，service 除内存快照用例外整包通过，内存用例独立通过；仅跳过上述 Windows 符号链接权限用例。CI 中的测试用例和执行范围未禁用。

真实上游请求和生产部署需分别验证。
