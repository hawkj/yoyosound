# AI Voice Song Demo（Mureka）- 产品&技术一体文档

本文件合并了原 `doc/prd.md` 与 `doc/tech-impl.md`，作为**唯一**的 Demo 主文档。

## 1. Demo 概述

基于 Mureka API 实现一个内部演示工具：

- 用户选择一段自己的声音样本（`mp3/m4a`）
- 输入歌曲主题、风格、情绪、语言（歌词可自动生成或用户自填）
- 系统调用 Mureka 生成一首“带用户声音特征”的 AI 歌曲
- 返回可试听/下载的音频结果，并输出完整 debug 信息（prompt、上游响应、轮询过程）

## 2. MVP 目标（内部验证）

第一版不是专业音乐制作工具，重点是跑通一条链路：

**声音样本 → 主题/风格 → 歌曲生成 → 试听/下载**

需要验证的能力：

- **声音输入**：用户可上传/选择自己的声音样本
- **风格输入**：用户可从产品给定的风格列表选择（不直接透传）
- **歌词输入**：支持自动生成或用户自填
> 为了让产品同学更快体验，本 Demo 当前版本**写死为“必须手动输入歌词（User lyrics）”**，不走 `lyrics/generate` 自动生成链路。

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

### 4.1 prompt 组装（建议）

- `stylePrompt = styleMap[styleId].murekaPrompt`
- `promptFinal = stylePrompt`（最保守）

> 本 Demo **不把 Theme 拼进 prompt**（Theme 仅用于给产品同学填写/记录，不参与上游生成控制）。
> 需要更强控制时可再拼接 mood/language 等 meta 信息。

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

#### Step 1：上传 vocal 样本（拿到 `vocal_id`）

- `POST /v1/files/upload`（`multipart/form-data`）
  - `purpose=vocal`
  - `file=@xxx.m4a|mp3`
- 返回：`id` 作为 `vocal_id`

官方文档：
- `files/upload`：<https://platform.mureka.ai/docs/api/operations/post-v1-files-upload.html>

> 备注：官方文档也有 `POST /v1/vocal/clone`（可复用 Vocal ID），但在部分账号/区域可能暂未开放，当前 demo 以 `voice_id` 路径为主。文档：<https://platform.mureka.ai/docs/api/operations/post-v1-vocal-clone.html>

> 说明：本 Demo 主路径已改为 `files/upload(purpose=vocal) -> vocal_id`，用于与 `prompt` 组合控制音色（对应 `song/generate` 的参数说明）。

#### Step 2（可选）：生成歌词

- `POST /v1/lyrics/generate`（JSON）
  - `prompt: string`
- 返回：`title` + `lyrics`

官方文档：
- `lyrics/generate`：<https://platform.mureka.ai/docs/api/operations/post-v1-lyrics-generate.html>

#### Step 3：生成歌曲（异步）

- `POST /v1/song/generate`（JSON）
  - `lyrics: string`（必填，最大 3000 字符）
  - `model: string`（必填；`auto` 会自动选择最新 regular model（不含 mureka-o 系列））
    - valid values（示例）：`auto | mureka-7.6 | mureka-o2 | mureka-8 | mureka-9`
  - `n: int`（可选；默认 2，最大 3；生成几首歌，按首数计费；**本 Demo 固定传 `n=1`**）
  - `prompt: string`（可选，最大 1024 字符；用于控制风格/编曲；Demo 来自风格映射的 `promptFinal`）
  - `reference_id: string`（可选；通过 `files/upload purpose=reference` 获得；可与 `vocal_id` 组合）
  - `vocal_id: string`（可选；通过 `files/upload purpose=vocal` 获得；可与 `prompt/reference_id` 组合）
  - `melody_id: string`（可选；通过 `files/upload purpose=melody` 获得；**不支持**与其他控制项组合）
  - `stream: boolean`（可选；true 时任务状态会包含 streaming phase，可获得 `stream_url` 边生成边播；`model=mureka-o1` 时不支持）
- 返回：`id`（任务 id，用于轮询）

官方文档：
- `song/generate`：<https://platform.mureka.ai/docs/api/operations/post-v1-song-generate.html>
- Quickstart 示例：<https://platform.mureka.ai/docs/en/quickstart.html>

#### Step 4：查询任务（轮询）

- `GET /v1/song/query/{task_id}`
- 返回：`status` +（成功时）`choices[].url`

官方文档：
- `song/query`：<https://platform.mureka.ai/docs/api/operations/get-v1-song-query-%7Btask_id%7D.html>

### 5.3 状态机与轮询策略

客户端状态机（阶段展示用）：

1. `idle`
2. `upload_voice`
3. `generating_lyrics`（仅 Auto）
4. `generating_song`
5. `polling`
6. `succeeded` / `failed`

轮询建议：

- 间隔：2 秒
- 总超时：5 分钟
- 终态：`succeeded/failed/cancelled/timeouted`
- 429/网络错误：退避重试（指数退避，上限 20s）

## 6. Demo 输出与可观测性（必须）

### 6.1 Request Summary（生成前固定展示）

- 文件名/大小/格式
- style 映射结果：`styleLabel/styleId/stylePrompt`
- **`promptFinal`（必须显示）**
- `model`（可选 `auto/mureka-7.6/mureka-o2/mureka-8/mureka-9`）
- `n`（默认 1；生成数量会影响费用）
- 歌词模式与预览（user 模式预览；auto 模式生成后展示 title/lyrics）

### 6.2 Step Logs（逐步日志）

建议每行包含：时间戳 + step + 摘要（HTTP code / id / status / trace_id）。

至少输出：

- `files/upload (purpose=vocal)` 的 raw JSON + `vocal_id`
- `lyrics/generate` 的 raw JSON（可折叠）+ title
- `song/generate` 的 raw JSON + task id/model/trace_id
- 每次 `song/query` 的 status 变化与 choices_count

### 6.3 Copy debug info（一键复制）

复制内容建议包含：

- Request Summary
- `vocal_id/taskId/audioUrl`
- 最近 N 次轮询 raw（建议 N=10）
- 最后一次错误（HTTP code、message、trace_id）

## 7. 构建与打包

一键输出到 `output/`：

```bash
MUREKA_API_KEY=op_xxx ./scripts/build-output.sh
```

如果只生成 mac：

```bash
SKIP_WINDOWS=1 MUREKA_API_KEY=op_xxx ./scripts/build-output.sh
```

## 8. 关键配置（可选）

- `MUREKA_API_URL`：默认 `https://api.mureka.ai`
- `MUREKA_API_KEY`：API key（若未使用构建时注入）
- `MUREKA_SONG_VOCAL_FIELD`：把 `vocal_id` 注入到 `song/generate` 的字段名（默认 `vocal_id`）

## 9. 参考（官方）

- Docs 首页：<https://platform.mureka.ai/docs/>
- Upload file：<https://platform.mureka.ai/docs/api/operations/post-v1-files-upload.html>
- Vocal cloning：<https://platform.mureka.ai/docs/api/operations/post-v1-vocal-clone.html>
- Generate lyrics：<https://platform.mureka.ai/docs/api/operations/post-v1-lyrics-generate.html>
- Generate song：<https://platform.mureka.ai/docs/api/operations/post-v1-song-generate.html>
- Query song：<https://platform.mureka.ai/docs/api/operations/get-v1-song-query-%7Btask_id%7D.html>
- Quickstart：<https://platform.mureka.ai/docs/en/quickstart.html>

