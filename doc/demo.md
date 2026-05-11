# AI Voice Song Demo（Mureka）- 产品&技术一体文档

本文件合并了原 `doc/prd.md` 与 `doc/tech-impl.md`，作为**唯一**的 Demo 主文档。

## 1. Demo 概述

基于 Mureka API 实现一个内部演示工具：

- 用户**可选**选择一段 **reference** 参考音频（`mp3/m4a`，官方建议约 30 秒，超长会裁切）；不传则不上传、不在 `song/generate` 中带 `reference_id`
- 用户**可选**提供 **`vocal_id`**：通过本地人声文件走 `files/upload(purpose=vocal)`，或在 **Vocal ID** 输入框粘贴声音克隆得到的 id；**两者同时存在时只使用克隆 id**（见 §5.2 Step 3）
- **主 Demo 边界**：当前**不内置**调用 `POST /v1/vocal/clone`；用户需在其它流程或后续「独立声音克隆 Demo」中取得 `vocal_id` 后粘贴到主界面。独立克隆端开发计划另行排期。
- 输入 **Song Title**、风格（Style）、可选 User prompt；歌词可 **手动填写** 或通过 **`Generate lyrics…`** 弹层调用 `lyrics/generate` 生成后填入
- 系统调用 Mureka 生成歌曲（`prompt` + `lyrics` + `model` 等；**可选** `reference_id`、`vocal_id`）
- 返回可试听/下载的音频结果，并输出完整 debug 信息（prompt、上游响应、轮询过程）

## 2. MVP 目标（内部验证）

第一版不是专业音乐制作工具，重点是跑通一条链路：

**（可选）参考音频 → Song Title / 风格 / prompt → 歌词（手填或 API 生成）→ 歌曲生成 → 试听/下载**

需要验证的能力：

- **参考音频（可选）**：用户可上传/选择 reference 音频；也可跳过
- **风格输入**：用户可从产品给定的风格列表选择（不直接透传）
- **歌词输入**：**主流程仍要求最终歌词非空**（`song/generate` 的 `lyrics` 必填）。用户可手填，或点击 **Generate lyrics…** 打开弹层，输入面向 `POST /v1/lyrics/generate` 的 `prompt`，生成成功后自动写入歌词框。

- **生成任务**：异步生成 + 轮询查询 + 成功后拿到可访问 URL
- **可观测**：prompt 必须可见；轮询数据必须可见；一键复制 debug 信息

## 3. 适用场景（优先）

- 生日歌
- 表白歌
- 毕业歌
- 纪念日歌曲
- 亲子祝福歌
- 企业祝福歌
- 个人故事歌曲

## 4. 产品输入与风格映射（必须有 map 层）

产品侧风格是“展示枚举”，不要直接透传到上游模型提示词。客户端需要本地映射：

- **`styleId`**：稳定内部 id（代码使用）
- **`styleLabel`**：产品展示中文
- **`murekaPrompt`**：实际用于上游 `song/generate` 的提示词片段

当前阶段暂不确定最佳提示词，因此默认：

- `murekaPrompt == styleLabel`（原样映射）
- 后续只改映射表，不改 UI/流程

### 4.1 prompt 组装（当前实现）

- 使用 `internal/prompt/song_prompt.tmpl`（`go:embed`）渲染 **`promptFinal`**，再按 Mureka 上限 **1024 runes** 截断。
- 模版参数：`Title`（歌名）、`Style`（当前选中风格的 `murekaPrompt`）、`UserPrompt`；各段 **非空才输出**（见模版内 `{{if …}}`）。

### 4.2 风格列表（默认原样映射）

- `cn_pop`：华语流行
- `lyrical_rnb`：抒情R&B
- `emo_pop`：emo pop
- `city_love_song`：城市情歌
- `ost_style`：OST风格歌曲
- `melodic_rap`：Melodic Rap（旋律说唱）
- `trap`：Trap
- `drill`：Drill
- `emo_rap`：Emo Rap
- `campus_rap`：校园说唱
- `guochao_rap`：国潮说唱
- `ancient_style`：古风歌
- `guofeng_pop`：国风流行
- `opera_mix`：戏腔融合
- `dunhuang_style`：敦煌风
- `shanhaijing_style`：山海经风
- `cyber_guofeng`：赛博国风
- `guofeng_edm`：国风电子舞曲
- `edm`：EDM
- `future_bass`：Future Bass
- `house`：House
- `phonk`：Phonk
- `hyperpop`：Hyperpop
- `neo_soul`：Neo-Soul
- `lofi_rnb`：Lo-fi R&B
- `chill_rnb`：Chill R&B
- `emo_rock`：Emo Rock
- `campus_band`：校园乐队风
- `pop_rock`：流行摇滚

## 5. 技术方案（当前实现）

### 5.1 形态与交付

- **架构**：C/S（桌面客户端直连 Mureka），不做 Web、不依赖自建后端
- **UI**：Fyne（Go）
- **交付物**：单文件可执行程序
  - macOS Apple Silicon：`output/yoyosound`
  - Windows x64：`output/yoyosound.exe`

### 5.2 Mureka API 调用链路（主路径）

所有请求：

- Base URL：`https://api.mureka.ai`
- Header：`Authorization: Bearer <MUREKA_API_KEY>`

#### Step 1（可选）：上传 reference 参考音频（拿到 `reference_id`）

- 若用户未选择文件：**跳过本步**，`song/generate` 不传 `reference_id`
- `POST /v1/files/upload`（`multipart/form-data`，**不要用 JSON**）
  - `purpose=reference`
  - `file=@xxx.m4a|mp3`（文件本体，单文件 ≤ 10MB）
  - 官方说明：`reference` 用途下音频时长约 **30 秒**，超长会裁切
- 返回 JSON 中的 `id` 作为 `song/generate` 请求体里的 **`reference_id`**

官方文档：
- `files/upload`：<https://platform.mureka.ai/docs/api/operations/post-v1-files-upload.html>

> 说明：可选 reference 与可选人声上传 / 克隆 id 的取舍见 **§5.2 Step 3**「vocal_id 来源与优先级」。若未实现 reference 文件选择，则 `song/generate` 可不传 `reference_id`。

#### Step 2（可选）：生成歌词（UI 弹层）

- UI：**Generate lyrics…** → 弹层输入 `prompt` → **Generate**
- `POST /v1/lyrics/generate`（`application/json`）
  - 请求体字段：`prompt`（`string`，向模型描述希望生成的歌词）
- 响应：`title` + `lyrics`（Demo 将 `lyrics` 写入主界面歌词框；`title` 在成功提示中展示）

官方文档：
- `lyrics/generate`：<https://platform.mureka.ai/docs/api/operations/post-v1-lyrics-generate.html>

#### Step 3：生成歌曲（异步）

- `POST /v1/song/generate`（JSON）
  - `lyrics: string`（必填，最大 3000 字符）
  - `model: string`（必填；`auto` 会自动选择最新 regular model（不含 mureka-o 系列））
    - valid values（示例）：`auto | mureka-7.6 | mureka-o2 | mureka-8 | mureka-9`
  - `n: int`（可选；默认 2，最大 3；生成几首歌，按首数计费；**本 Demo 固定传 `n=1`**）
  - `prompt: string`（可选，最大 1024 字符；Demo 为模版渲染后的 `promptFinal`）
  - `reference_id: string`（可选；通过 `files/upload purpose=reference` 获得；可与 `vocal_id` 组合）
  - `vocal_id: string`（可选；见下节「vocal_id 来源与优先级」；可与 `prompt/reference_id` 组合）
  - `melody_id: string`（可选；通过 `files/upload purpose=melody` 获得；**不支持**与其他控制项组合）
  - `stream: boolean`（可选；true 时任务状态会包含 streaming phase，可获得 `stream_url` 边生成边播；`model=mureka-o1` 时不支持）
- 返回：`id`（任务 id，用于轮询）

**vocal_id 来源与优先级（本 Demo 产品规则）**

Mureka 在 `song/generate` 请求体里对两种来源使用**同一字段名** `vocal_id`：

1. **上传人声样本**：`POST /v1/files/upload`，`purpose=vocal`，响应 JSON 中的 `id` 即为本轮可用的 `vocal_id`（官方说明人声段约 15–30 秒，超长裁切）。
2. **声音克隆**：`POST /v1/vocal/clone` 创建可复用的 Vocal ID；用户在 UI 的 **Vocal ID** 输入框中粘贴该 id，同样作为 `song/generate` 的 `vocal_id` 传入。

**当两者在 UI 上同时存在时（用户既粘贴了克隆 id，又选择了本地人声文件）**：**只采用声音克隆得到的 vocal_id**——请求里仅携带输入框中的值，**不执行** `files/upload(purpose=vocal)`；本地人声文件在本轮生成中不参与（日志中会说明文件被忽略）。官方 Changelog 说明 `reference_id` 与 `vocal_id` 可组合使用；本规则仅约束「两个 vocal 来源」的取舍，不改变其它参数。

**主 Demo 与独立克隆端**：本仓库主程序（Fyne）当前**不负责**发起 `POST /v1/vocal/clone`；仅提供 **Vocal ID** 输入框以消费已获得的 id。通过声音克隆接口获取 `vocal_id` 的专用 Demo 将单独开发后再接入工作流。

官方文档：
- `song/generate`：<https://platform.mureka.ai/docs/api/operations/post-v1-song-generate.html>
- Quickstart 示例：<https://platform.mureka.ai/docs/en/quickstart.html>
- Vocal cloning：<https://platform.mureka.ai/docs/api/operations/post-v1-vocal-clone.html>

#### Step 4：查询任务（轮询）

- `GET /v1/song/query/{task_id}`
- 返回：`status` +（成功时）`choices[].url`

官方文档：
- `song/query`：<https://platform.mureka.ai/docs/api/operations/get-v1-song-query-%7Btask_id%7D.html>

### 5.3 状态机与轮询策略

客户端状态机（阶段展示用）：

1. `idle`
2. `upload_reference`
3. `generating_lyrics`（用户点击 **Generate lyrics…** 时，弹层内请求）
4. `generating_song`
5. `polling`
6. `succeeded` / `failed`

轮询建议：

- 间隔：2 秒
- 总超时：5 分钟
- 终态：`succeeded/failed/cancelled/timeouted`
- 429/网络错误：退避重试（指数退避，上限 20s）

## 6. Demo 输出与可观测性（必须）

### 6.1 Request Summary（调用 `song/generate` 前展示）

- **UI / 映射上下文**：`murekaBaseURL`、reference 文件路径与大小（若有）、`songTitle`、`styleLabel` / `styleId` / `styleMurekaPrompt`、完整 `userPrompt`、`promptFinal`（及是否被截断）、`lyricsRuneCount`
- **reference 上传**：若选了文件，列出 `POST /v1/files/upload` 的 multipart 字段说明（`purpose`、`file` 路径；二进制内容不在文本区展开）
- **vocal**：须体现最终采用的 `vocal_id` 来源（粘贴克隆 id / 上传文件 id / 未使用），并注明若粘贴 id 与本地人声文件并存时**仅克隆 id 生效**（与 §5.2 Step 3 一致）
- **`POST /v1/song/generate` 的完整 JSON 请求体**：与 `internal/mureka` 内 `SongGenerateBody` 一致（含完整 `lyrics` 字符串、`model`、`prompt`、`n`、可选 `reference_id`、可选 `vocal_id`）

### 6.2 Step Logs（逐步日志）

建议每行包含：时间戳 + step + 摘要（HTTP code / id / status / trace_id）。

至少输出：

- `files/upload (purpose=reference)` 的 raw JSON + `reference_id`
- `lyrics/generate` 的 raw JSON + `title`（若用户触发）
- `song/generate` 的 raw JSON + task id/model/trace_id
- 每次 `song/query` 的 status 变化与 choices_count

### 6.3 Copy debug info（一键复制）

复制内容建议包含：

- Request Summary
- `reference_id` / `taskId` / `audioUrl`
- 最近 N 次轮询 raw（建议 N=10）
- 最后一次错误（HTTP code、message、trace_id）

## 7. 构建与打包

一键输出到 `output/`：

```bash
./scripts/build-output.sh
```

如果只生成 mac：

```bash
SKIP_WINDOWS=1 ./scripts/build-output.sh
```

## 8. 关键配置（可选）

- `MUREKA_API_URL`：默认 `https://api.mureka.ai`
- `MUREKA_API_KEY`：运行时覆盖用；未设置时使用程序内编译的测试 key（`cmd/yoyosound` 中的 `murekaTestAPIKey` 常量）
- `MUREKA_SONG_VOCAL_FIELD`：若将来在 `song/generate` 中附带 `vocal_id` 时的 JSON 字段名（默认 `vocal_id`）；**当前 Demo 主路径使用 `reference_id`，一般不依赖此项**

## 9. 参考（官方）

- Docs 首页：<https://platform.mureka.ai/docs/>
- Upload file：<https://platform.mureka.ai/docs/api/operations/post-v1-files-upload.html>
- Vocal cloning（文档页可能存在旧路径）：<https://platform.mureka.ai/docs/api/operations/post-v1-vocal-clone.html>
- Generate lyrics：<https://platform.mureka.ai/docs/api/operations/post-v1-lyrics-generate.html>
- Generate song：<https://platform.mureka.ai/docs/api/operations/post-v1-song-generate.html>
- Query song：<https://platform.mureka.ai/docs/api/operations/get-v1-song-query-%7Btask_id%7D.html>
- Quickstart：<https://platform.mureka.ai/docs/en/quickstart.html>

