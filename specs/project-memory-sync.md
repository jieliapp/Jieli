# 项目记忆同步与统一检索

状态：设计草案，待确认；适用范围：Jieli 开源服务端、Web、三个 agent 插件。本文不授权上传现有记忆。

## 用户体验

用户在项目中使用 agent，不必手动复制记忆。在导航「对话」右侧打开「记忆」，可按仓库、agent 筛选，看到标题、摘要、来源和最后内容变更时间。打开的是一个文件，而非模拟成消息的对话。同一来源文件改写后，收藏的链接仍指向最新正文。

两个 skill 从 `jieli-find-thread`、`jieli-read-thread` 改为 `jieli-find`、`jieli-read`。用户侧语义是 `jieli find`、`jieli read`；skill 仍直接调用插件随附的 helper，不以系统安装全局 CLI 为前提。

```text
jieli find "测试端口" --repo example/widget
jieli find "测试端口" --repo example/widget --type memory
jieli read /memories/T-<uuid> --repo example/widget
jieli read T-<uuid> --start-line 1 --end-line 40
```

`find` 默认搜 thread 和 memory；可用 `--type thread|memory` 单选。结果带资源类型、标题、repo、provider、匹配片段、可读 URL。统一按更新时间及稳定键排序，再分页，而非分别分页再拼接。`read` 支持 URL 或裸 ID；URL 路由决定类型，裸 ID 不唯一时要求完整链接。`--repo` 在读取时是约束，不匹配与不可见均不返回内容；原有 thread 分段读取、输出截断不退化。

## 来源边界与样本证据

| 来源 | 已观察到什么 | V1 处理 |
| --- | --- | --- |
| Claude Code 自动记忆 | 一次真实写入先生成主题 Markdown，4 秒后更新 `MEMORY.md` 相对链接。主题有 `name`、`description`、`metadata.type`、`metadata.originSessionId`。这些是样本字段，不是必填格式。 | 只读已绑定的项目 auto-memory 根目录；主题和非空索引各有稳定地址。索引可从项目页打开，但不作为默认列表和搜索中的第二条主题。没有 frontmatter 仍可读；没有可访问的来源对话不阻止同步。 |
| Codex 会话记忆摘要 | 同一安装的 13 份 `rollout_summaries/*.md` 全部带 `thread_id`、`updated_at`、`rollout_path`、`cwd`、`git_branch`，覆盖 5 个不同 `cwd`。这是本机样本，不是稳定格式保证。`cwd` 是会话启动目录，不保证正文只讨论该仓库。 | 独立标记为「会话记忆摘要」，不称作项目长期规则。解析头部仅用于本地归属与关联；不跟随 `rollout_path` 读取原始会话，不上传绝对路径头部。无法判定的文件显示为跳过，不凭关键词或目录名归属。 |
| Codex 全局记忆 | `MEMORY.md`、`memory_summary.md` 聚合多个项目；还存在 `raw_memories.md`、skills 和临时文件。 | 不整库上传，不按标题拆全局 Markdown，也不据其引用递归遍历。因而 V1 不涵盖只写进全局汇总的经验。 |
| Google Antigravity CLI | 已有会话同步 hook；本机 `brain/<id>/` 包含系统步骤、临时产物和附件，未验证可独立归属的项目长期记忆文件。 | 不扫描上传 `brain`。进入支持列表前，用项目 A 写入、A 新会话召回、B 隔离三个步骤验证，同时辨认实际文件、项目键与写入时机。 |

Claude 项目目录可能跨 worktree 共享或被显式重定向；repo 根目录并不等于记忆目录。参见 [Claude memory](https://code.claude.com/docs/en/memory)、[Claude hooks](https://code.claude.com/docs/en/hooks#filechanged)、[Codex hooks](https://developers.openai.com/codex/hooks/)。不把仓库指令、用户全局偏好文件或任意 Markdown 作为自动记忆。

## 同步与身份（推荐设计）

1. **自动归属。** 复用已有会话同步的账号、目标实例和规范 repo 身份，不设置记忆开关，不预览、不逐文件询问。第一次发现归属明确的文件就创建私有记忆，后续内容变化自动更新。只处理本次项目，不把全局扫描发现的其他 repo 摘要挂到当前 hook 的 repo。
   - Claude：以项目 auto-memory 目录对应的 Git 仓库为依据，同仓库 worktree 归一。`originSessionId` 可补充对话链接，不是必需；若其已知 repo 与目录归属冲突，或自定义目录由多个 repo 共用且无法区分，则不上传。
   - Codex：优先按 `thread_id` 找来源对话的 repo；若摘要 `cwd` 也能解析出 Git 仓库，两者须一致。没有来源对话时，允许用 `cwd` 对应的 Git 仓库唯一匹配当前同步项目。repo 表示来源项目，不保证正文只讨论该 repo；正文提及其他仓库不构成改挂依据。
   - 缺少可靠证据、多个候选或证据冲突时，保留本地文件，记录跳过原因；后续 hook 有新证据时自动重判，即使正文未变也可入库。不弹窗，不凭同名目录、分支或正文关键词猜测。
2. **触发。** 在现有会话同步入口独立调度 memory 检查，不放在「会话无变化」的提前返回之后。Claude/Codex 的 `SessionStart`、`Stop`、`PreCompact` 均可触发；不依赖专用 memory hook，不在每次工具调用扫描。写入可能晚于 Stop：由下一次 hook 收敛，永远没有下一次 hook 则不承诺送达。
3. **发现与上传。** 来源允许列表内只处理常规 Markdown 文件，拒绝符号链接越界、超限文件；索引链接不是额外读取授权。维护轻量本地清单，按变化候选计算内容哈希，按文件传最新完整正文而不是行级补丁。首次空文件不创建条目；相同内容不重复写入，也不刷新排序。索引早到时保留其文本，目标到达后再解析为用户可访问的链接。
4. **幂等与隔离。** 服务端逻辑唯一键为 owner、repo、provider、本地来源 ID、规范相对路径；展示名不参与身份。首次创建分配 `T-<uuid>`，Web 路由 `/memories/T-<uuid>`。客户端确认清单还须按服务实例、账号隔离。按来源串行处理或等效防止旧请求覆盖新正文；服务器确认成功才推进清单，重放不生成副本。同步错误不使会话同步失败，不在日志中打印正文。
5. **生命周期。** V1 是到 Jieli 的单向快照，不回写 agent；不自动传播删除，也不推断文件改名。关闭同步停止新增与更新，不等于删除服务端副本。不同设备的同名文件不互相覆盖。默认仅 owner 可见；稳定链接不是公开分享，Markdown 正文按不可信内容渲染。

## 切片与验收

会话仓库归属：新会话使用来源分支的跟踪 remote，无跟踪时只采用唯一可识别的仓库；不优先猜 `origin`。重传不改写已有仓库，插件记录服务端确认的归属。Codex 摘要优先使用来源会话证据，不拿 hook 执行时的当前分支冒充来源；Claude 的共享记忆目录只对有明确来源的文件派发，未知归属不上传。原记录不批量搬迁。

回归验收：自定义 Claude 目录不能凭首次观察证明独占；显式仓库 URL 的主机参与 find/read 约束，缺少主机证据不匹配。统一 read 拒绝 HTML 页面。切换筛选后旧分页请求不得改变新查询状态；索引保留独立入口。Codex 热路径应避免重读未变摘要正文，且同一次 hook 对相同 cwd 至多解析一次 Git；新会话映射仍能触发补传。

| 编号 | 通过标准（实现时验证，本次未运行） |
| --- | --- |
| A1 Claude 端到端 | 新项目未配置任何记忆开关，写入主题及索引后首次 hook 自动创建；列表只见一条主题，索引可跳转到同一稳定详情页。改写主题自动更新且不换 URL；缺少来源会话也能读。 |
| A2 Codex 来源 | 用脱敏多 repo 样本验证：来源会话与 repo 一致、或没有会话但 `cwd` 唯一匹配时自动入库；其他 repo 的摘要、全局汇总、归属冲突和越界链接不入库。完全缺少证据时跳过，后来取得唯一来源证据后即使内容未变也自动补传，全程不要求用户操作。 |
| A3 增量与恢复 | 会话未变而记忆变化仍能上传；重复 hook、服务端已写但客户端丢失响应、两个 hook 重叠后，只有一条最新记录。模拟 Stop 后写入，下一次 hook 补齐。 |
| A4 隔离 | 用双 remote、共享 worktree、两个账号和两台设备的同名文件验收。不因 basename、当前分支或另一个账号的确认记录串库；错误 repo 与未授权 URL 不泄露内容。 |
| A5 统一检索 | 同一关键词跨两类资源命中；按 repo/type 过滤正确，翻页无重漏，超过 300 条对话时早期唯一命中可找到。现有 `FindThreads` 先取最多 300 条再过滤，不能直接拼接两份结果。 |
| A6 公开接口 | 三种插件均可 find/read 两类服务端资源，包括尚不能生产记忆的 agy；URL、裸 ID 和分段读取返回同一资源内容，歧义不猜。 |
| A7 非破坏性 | 移走本地目录、停用会话同步、agy 触发会话 hook 均不误删或误传；索引里的外部路径不会扩大采集范围。 |

交付顺序：先做 Claude → 服务端 → Web → find/read 的一个纵向切片，再接 Codex 摘要并检查隐私边界；agy 先完成来源验证。首版不做双向合并、历史版本浏览、公开分享或后台常驻监听。

