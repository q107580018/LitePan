<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import { assistantApi, type Identity, type IngestOption, type IngestPreview, type Turn } from "@/api/aiAssistant";
import { searchMediaOrganizeTmdb } from "@/api/mediaOrganize";
import { asyncAdminPanSouSearch } from "@/utils/pansouAsync";
import { parsePanSouPayload, type PanSouItem } from "@/utils/pansou";
import { accountAccept } from "@/utils/pansouSave";
import AppButton from "@/components/base/AppButton.vue";
import SvgIcon from "@/components/icons/SvgIcon.vue";
import AIToolCard from "./AIToolCard.vue";
import AssistantRunStatus from "./AssistantRunStatus.vue";

interface Choice { item: PanSouItem; route?: IngestOption }
const clip = (value: string, limit: number) => [...value].slice(0, limit).join('');
const describe = (r: IngestOption) => `${r.account_name} · ${r.path} → ${r.library} · STRM ${r.local_group} · ${r.name}`;
const turns = ref<Turn[]>([]);
const input = ref("");
const composer = ref<HTMLTextAreaElement>();
const conversation = ref<HTMLElement>();
const suggestions = [
  { icon: "magnifying-glass", label: "查找高清资源", text: "搜索《大闹天宫》的高清版本" },
  { icon: "cloud-arrow-down", label: "把电影加入媒体库", text: "把《流浪地球》（2019）的高清版入库到电影库" },
  { icon: "film", label: "识别并整理剧集", text: "把 2023 年剧版《三体》入库到剧集库" },
];
function draft(text: string) {
  input.value = text;
  composer.value?.focus();
}
function enter(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229 || event.shiftKey) return;
  event.preventDefault();
  void send();
}
const busy = ref("");
const error = ref("");
const sourceItems = ref<PanSouItem[]>([]);
const availableRoutes=ref<IngestOption[]>([]);
const selected = ref(-1);
const works = ref<Identity[]>([]);
const workIndex=ref(-1);
const work=computed(()=>works.value[workIndex.value]);
const hits=computed<Choice[]>(()=>{
  const result:Choice[]=[];
  if(work.value){for(const item of sourceItems.value){for(const route of availableRoutes.value){
    if(route.media_type===work.value.media_type && accountAccept(item,route.capabilities))result.push({item,route});
    if(result.length===30)return result;
  }}}
  return result.length?result:sourceItems.value.slice(0,30).map(item=>({item}));
});
const preview = ref<IngestPreview>();
const historyVersion = ref(0);
const choice = computed(() => hits.value[selected.value]);
const hit = computed(() => choice.value?.item);
const say = (text: string) => turns.value.push({ role: "assistant", text });
const fail = (e: unknown) => { error.value = e instanceof Error ? e.message : "请求失败，请检查配置"; };
watch(workIndex, () => { selected.value = -1; preview.value = undefined; }, {flush: "sync"});
watch(selected, () => { preview.value = undefined; }, {flush: "sync"});
watch([() => turns.value.length, busy, preview], async () => {
  await nextTick();
  const panel = conversation.value;
  if (panel) panel.scrollTop = panel.scrollHeight;
});
async function send() {
  const text = input.value.trim();
  if (!text || busy.value) return;
  input.value = ""; turns.value.push({ role: "user", text });
  const context = turns.value.slice(-12);
  busy.value = "AI 正在理解需求…";
  works.value=[]; workIndex.value=-1; sourceItems.value = []; availableRoutes.value=[]; selected.value = -1; preview.value = undefined; error.value = "";
  try {
    const decision = await assistantApi.chat(context);
    say(decision.reply);
    if (!decision.query) return;
    busy.value = `正在用 PanSou 搜索「${decision.query}」…`;
    const payload = await asyncAdminPanSouSearch({ q: decision.query });
    const items = parsePanSouPayload(payload);
    if (!items.length) { say(`「${decision.query}」没有找到资源，可以换个片名再试。`); return; }
    sourceItems.value=items;
    if (decision.ingest) {
      busy.value = "正在匹配网盘、整理目录和 STRM 媒体库…";
      const [routes,tmdb]=await Promise.all([assistantApi.routes(),searchMediaOrganizeTmdb({query:decision.query,year:decision.year||undefined,media_type:decision.media_type||"auto"})]);
      works.value=tmdb.filter(w=>w.id && (w.media_type==="tv"||w.media_type==="movie")).slice(0,30).map(w=>({tmdb_id:String(w.id),media_type:w.media_type!,title:w.title||w.name||"",year:Number((w.release_date||w.first_air_date||"").slice(0,4))||undefined}));
      if(works.value.length){
        const matched=await assistantApi.chat(context,works.value.map(w=>({title:clip(`${w.title} (${w.year||'年份未知'})`,240),platform:w.media_type==='tv'?'TMDB 剧集':'TMDB 电影'})));
        workIndex.value=(matched.pick??0)-1;
        say(matched.reply);
      }

      availableRoutes.value=routes;
      if (!works.value.length) say("TMDB 没有查到作品，请补充原名、类型或年份。本次不入库。");
      else if (work.value && !hits.value.some(c=>c.route)) say("没有与作品类型、网盘和 STRM 范围匹配的目录。本次不入库。");
    }
    busy.value = "AI 正在核对候选资源和目标…";
    const selectionContext = work.value ? [...context.slice(-11), {role:"assistant" as const,text:`本次作品为 ${work.value.title}（${work.value.year||"年份未知"}），类型 ${work.value.media_type}。只推荐匹配此版本的资源。`}] : context;
    const result = await assistantApi.chat(selectionContext, hits.value.map(({item,route}) => ({
      title: [...item.title].slice(0, 240).join(""), platform: item.platform.slice(0, 20),
      destination: route ? [...describe(route)].slice(0,320).join("") : undefined,
    })));
    say(result.reply); selected.value = (result.pick ?? 0) - 1;
    if (hit.value && work.value && choice.value?.route?.media_type===work.value.media_type) {
      busy.value = "正在核对入库计划…";
      preview.value = await assistantApi.preview(choice.value.route, hit.value.url, hit.value.password, work.value, hit.value.title);
    }
  } catch (e) { fail(e); } finally { busy.value = ""; }
}
async function prepare() {
  if (!hit.value || !work.value || choice.value?.route?.media_type!==work.value.media_type || busy.value) return;
  busy.value = "核对目录、分享内容和联动步骤…"; error.value = ""; preview.value = undefined;
  try { preview.value = await assistantApi.preview(choice.value.route, hit.value.url, hit.value.password, work.value, hit.value.title); }
  catch (e) { fail(e); } finally { busy.value = ""; }
}
async function confirm() {
  const p = preview.value;
  if (!p || busy.value) return;
  preview.value = undefined; busy.value = "正在提交转存…"; error.value = "";
  try {
    const task = await assistantApi.confirm(p.token);
    say(task.status === "failed" ? `转存失败：${task.message}` : `已提交到 ${p.plan.path}。转存成功后，服务端会逐步执行并核验。`);
    historyVersion.value++;
    sourceItems.value = []; availableRoutes.value=[]; selected.value = -1;
  } catch (e) { fail(e); error.value += "。重新提交前请先检查离线任务，避免重复转存。"; }
  finally { busy.value = ""; }
}
</script>

<template>
  <section class="assistant-workspace" aria-labelledby="assistant-title">
    <header class="assistant-header">
      <div class="heading-mark" aria-hidden="true"><SvgIcon name="robot" :size="24" /></div>
      <div class="heading-copy">
        <h2 id="assistant-title">AI 媒体助手</h2>
        <p>查找资源、核对 TMDB 作品，并在你确认后整理入库。</p>
      </div>
      <AIToolCard compact v-slot="{ loaded, enabled, model, saving, openSettings, toggleEnabled }">
        <div class="model-controls">
          <span class="model-state" :class="{ 'model-state--active': loaded && enabled }">
            <span class="state-dot" />{{ !loaded ? '读取模型…' : enabled ? (model || '已启用') : '模型未启用' }}
          </span>
          <AppButton v-if="loaded && !enabled && model" type="button" size="sm" :disabled="saving" @click="toggleEnabled">启用</AppButton>
          <AppButton type="button" size="sm" :disabled="!loaded || saving" @click="openSettings">
            <SvgIcon name="sliders" :size="14" /> 模型设置
          </AppButton>
        </div>
      </AIToolCard>
    </header>

    <div class="assistant-layout">
      <section class="chat-panel" aria-label="入库对话">
        <div class="panel-head"><h3>入库对话</h3><span>确认前不会转存</span></div>
        <div ref="conversation" class="conversation">
          <div v-if="!turns.length" class="welcome">
            <div class="welcome-mark" aria-hidden="true"><SvgIcon name="wand-magic-sparkles" :size="23" /></div>
            <h3>想找哪部作品？</h3>
            <p>写下片名、年份、季数或画质。只搜索不会写入网盘；想入库时，可以直接指定电影库或剧集库。</p>
            <div class="suggestions" aria-label="示例消息">
              <button v-for="example in suggestions" :key="example.label" type="button" :disabled="!!busy" @click="draft(example.text)">
                <SvgIcon :name="example.icon" :size="16" /><span>{{ example.label }}</span>
              </button>
            </div>
          </div>
          <div v-else class="transcript" role="log" aria-label="对话消息">
            <div v-for="(turn, i) in turns" :key="i" :class="['message', `message--${turn.role}`]">
              <span class="message-label">{{ turn.role === 'user' ? '你' : '助手' }}</span>
              <p class="bubble">{{ turn.text }}</p>
            </div>
          </div>
          <p v-if="busy" class="notice" role="status"><SvgIcon name="clock" :size="15" />{{ busy }}</p>
          <p v-if="error" class="notice notice--error" role="alert"><SvgIcon name="circle-exclamation" :size="15" /><span>{{ error }}</span></p>

          <section v-if="hits.length" class="result-card" aria-labelledby="assistant-result-title">
            <h3 id="assistant-result-title">搜索结果 <span class="meta-pill">{{ hits.length }} 项</span></h3>
            <label v-if="works.length" for="assistant-work">TMDB 作品</label>
            <select v-if="works.length" id="assistant-work" v-model="workIndex" :disabled="!!busy">
              <option :value="-1">请选择准确的电影或剧集版本</option>
              <option v-for="(w, i) in works" :key="w.media_type + w.tmdb_id" :value="i">{{ w.title }} · {{ w.year || '年份未知' }} · {{ w.media_type === 'tv' ? '剧集' : '电影' }} · TMDB {{ w.tmdb_id }}</option>
            </select>
            <label for="assistant-resource">候选资源</label>
            <select id="assistant-resource" v-model="selected" :disabled="!!busy">
              <option :value="-1">请选择资源</option>
              <option v-for="({ item, route }, i) in hits" :key="i" :value="i">{{ i + 1 }}. [{{ item.platform }}] {{ item.title || '未命名' }}{{ route ? ` → ${route.account_name} · ${route.library}` : '' }}</option>
            </select>
            <div v-if="hit" class="resource-detail">
              <strong>{{ hit.title || '未命名资源' }}</strong>
              <p v-if="choice?.route">{{ describe(choice.route) }}</p>
              <details v-if="hit.url"><summary>查看来源链接</summary><code>{{ hit.url }}</code></details>
            </div>
            <AppButton v-if="choice?.route && !preview" type="button" size="sm" :disabled="!!busy || !work || choice.route.media_type !== work.media_type" @click="prepare">
              预览入库计划
            </AppButton>
          </section>

          <section v-if="preview && hit" class="result-card confirm-card" aria-labelledby="assistant-confirm-title">
            <h3 id="assistant-confirm-title">确认入库计划</h3>
            <p><strong>{{ preview.plan.work.title }}</strong> · {{ preview.plan.work.year || '年份未知' }} · {{ preview.plan.work.media_type === 'tv' ? '剧集' : '电影' }} · TMDB {{ preview.plan.work.tmdb_id }}</p>
            <dl>
              <dt>转存账号</dt><dd>{{ choice?.route?.account_name || `#${preview.plan.account_id}` }}</dd>
              <dt>暂存位置</dt><dd>{{ preview.plan.path }}（新建独立子目录）</dd>
              <dt>目标媒体库</dt><dd>{{ preview.plan.library }}</dd>
              <dt>本地 STRM</dt><dd>{{ preview.plan.local_group || '根目录' }}</dd>
            </dl>
            <details v-if="preview.count"><summary>查看已选 {{ preview.count }} 个分享条目</summary><ul><li v-for="(file, i) in preview.files" :key="i">{{ file }}</li></ul><p v-if="preview.count > 5">仅展示前 5 项</p></details>
            <ol class="plan-steps"><li v-for="(step, i) in preview.plan.steps" :key="i">{{ step }}</li></ol>
            <p class="confirm-note">仅处理本次转存文件。季集无法确认或 NFO 身份冲突时会停止，不回滚已执行步骤。</p>
            <div class="confirm-actions">
              <AppButton type="button" size="sm" variant="primary" :disabled="!!busy" @click="confirm">确认并自动执行</AppButton>
              <AppButton type="button" size="sm" variant="ghost" @click="preview = undefined">取消</AppButton>
            </div>
          </section>
        </div>
        <form class="composer" @submit.prevent="send">
          <label class="sr-only" for="assistant-input">消息</label>
          <textarea id="assistant-input" ref="composer" v-model="input" rows="2" maxlength="1500" placeholder="输入片名、年份或入库要求…" @keydown.enter="enter" />
          <div class="composer-actions">
            <span>Enter 发送 · Shift + Enter 换行</span>
            <AppButton type="submit" variant="primary" size="sm" :disabled="!!busy || !input.trim()"><SvgIcon name="arrow-right-long" :size="14" />发送</AppButton>
          </div>
        </form>
      </section>

      <AssistantRunStatus :revision="historyVersion" />
    </div>
  </section>
</template>

<style scoped>
.assistant-workspace { width: 100%; max-width: 1440px; margin: 0 auto; container-type: inline-size; }
.assistant-header { display: flex; align-items: center; gap: 14px; margin-bottom: 18px; }
.heading-mark, .welcome-mark { display: grid; place-items: center; flex: none; color: var(--accent-text); background: var(--accent-soft); border-radius: var(--radius-md); width: 48px; height: 48px; }
.heading-copy { flex: 1; min-width: 0; }
.heading-copy h2 { font-size: 22px; line-height: 1.2; margin: 0 0 6px; }
.heading-copy p, .panel-head span { color: var(--text-muted); margin: 0; }
.model-controls { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.model-state { display: inline-flex; align-items: center; gap: 6px; color: var(--text-muted); font-size: 12px; max-width: 180px; overflow-wrap: anywhere; }
.state-dot { width: 7px; height: 7px; border-radius: 50%; background: var(--text-muted); flex: none; }
.model-state--active .state-dot { background: var(--success); }
.assistant-layout { display: grid; grid-template-columns: minmax(0, 1fr) minmax(250px, 320px); gap: 16px; align-items: start; }
.chat-panel { min-width: 0; display: grid; grid-template-rows: auto minmax(0, 1fr) auto; height: clamp(460px, calc(100dvh - 166px), 900px); background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius-card); box-shadow: var(--shadow-card); }
.panel-head { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 6px; padding: 13px 18px; border-bottom: 1px solid var(--border); }
.panel-head h3, .result-card h3 { margin: 0; font-size: 15px; }
.panel-head span { font-size: 12px; }
.conversation { min-width: 0; overflow: auto; min-height: 0; padding: 18px; }
.welcome { min-height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: center; text-align: center; padding: 12px 0; }
.welcome h3 { font-size: 21px; margin: 14px 0 4px; }
.welcome p { color: var(--text-muted); max-width: 34em; margin: 0; }
.suggestions { display: flex; justify-content: center; flex-wrap: wrap; gap: 8px; margin-top: 20px; }
.suggestions button { display: flex; gap: 8px; align-items: center; background: var(--surface); color: var(--text); padding: 8px 10px; border: 1px solid var(--border); border-radius: var(--radius-control); cursor: pointer; }
.suggestions button:hover { background: var(--accent-soft); }
.suggestions svg { color: var(--accent-text); }
.transcript { display: grid; grid-template-columns: minmax(0, 1fr); gap: 14px; }
.message { display: grid; grid-template-columns: minmax(0, 1fr); min-width: 0; gap: 3px; justify-items: start; text-align: left; }
.message--user { justify-items: end; }
.message-label { font-size: 12px; font-weight: 600; color: var(--text-muted); }
.bubble { white-space: pre-wrap; overflow-wrap: anywhere; max-width: min(92%, 62em); min-width: 0; margin: 0; padding: 8px 12px; background: var(--surface-sunken); border-radius: var(--radius-md); }
.message--user .bubble { background: var(--accent-soft); }
.notice { display: flex; align-items: flex-start; gap: 8px; color: var(--text-muted); overflow-wrap: anywhere; }
.notice svg { flex: none; margin-top: 3px; }
.notice--error { color: var(--danger); }
.result-card { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; min-width: 0; margin-top: 16px; padding: 14px; border: 1px solid var(--border); border-radius: var(--radius-md); overflow-wrap: anywhere; }
.result-card label { font-size: 12px; font-weight: 600; color: var(--text-muted); }
.result-card select { min-width: 0; width: 100%; text-overflow: ellipsis; padding: 8px; font: inherit; color: inherit; background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius-sm); }
.result-card > button { justify-self: start; }
.meta-pill { color: var(--text-muted); font-size: 12px; font-weight: 400; margin-left: 5px; }
.resource-detail { padding: 8px 10px; border-radius: var(--radius-sm); background: var(--surface-sunken); }
.resource-detail p, .result-card p { margin: 0; }
.resource-detail details { margin-top: 4px; font-size: 12px; color: var(--text-muted); }
summary { cursor: pointer; }
.confirm-card { border-color: var(--tab-active-border); }
.confirm-card dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 4px 12px; margin: 4px 0; }
.confirm-card dt, .confirm-note { color: var(--text-muted); }
.confirm-card dd { margin: 0; }
.plan-steps { margin: 0; padding-left: 1.5rem; }
.confirm-actions { display: flex; flex-wrap: wrap; gap: 8px; padding-top: 4px; }
.composer { display: grid; gap: 8px; padding: 12px; margin: 0 12px 12px; border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--surface); }
.composer:focus-within { border-color: var(--brand); }
.composer textarea { min-width: 0; width: 100%; padding: 0; resize: vertical; min-height: 44px; max-height: 24dvh; background: transparent; outline: none; border: none; color: var(--text); font: inherit; }
.composer-actions { display: flex; justify-content: space-between; align-items: center; gap: 8px; }
.composer-actions span { font-size: 12px; color: var(--text-muted); }
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
@container (max-width: 760px) { .assistant-layout { grid-template-columns: minmax(0, 1fr); } }
@container (max-width: 530px) {
  .assistant-header { flex-wrap: wrap; }
  .assistant-header > :last-child { width: 100%; }
  .chat-panel { height: clamp(430px, calc(100dvh - 185px), 710px); }
  .conversation { padding: 12px; }
}
@media (hover: none) { .composer-actions span { visibility: hidden; } }
</style>
