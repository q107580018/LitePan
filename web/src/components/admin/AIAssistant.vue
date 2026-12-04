<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { assistantApi, type Identity, type IngestOption, type IngestPreview, type Turn } from "@/api/aiAssistant";
import { searchMediaOrganizeTmdb } from "@/api/mediaOrganize";
import { asyncAdminPanSouSearch } from "@/utils/pansouAsync";
import { parsePanSouPayload, type PanSouItem } from "@/utils/pansou";
import { accountAccept } from "@/utils/pansouSave";
import AssistantRunStatus from "./AssistantRunStatus.vue";

interface Choice { item: PanSouItem; route?: IngestOption }
const clip = (value: string, limit: number) => [...value].slice(0, limit).join('');
const describe = (r: IngestOption) => `${r.account_name} · ${r.path} → ${r.library} · STRM ${r.local_group} · ${r.name}`;
const turns = ref<Turn[]>([]);
const input = ref("");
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
async function send() {
  const text = input.value.trim();
  if (!text || busy.value) return;
  input.value = ""; turns.value.push({ role: "user", text });
  const context = turns.value.slice(-12);
  works.value=[]; workIndex.value=-1; sourceItems.value = []; availableRoutes.value=[]; selected.value = -1; preview.value = undefined; error.value = "";
  busy.value = "AI 正在理解需求…";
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
  <section class="assistant">
    <header><h2>AI 媒体助手</h2><p>告诉我片名、年份或画质要求。我会搜索资源、推荐候选，在你确认后转存并逐步检查入库结果。</p></header>
    <small>只想找资源可以说「搜索」；要自动转存、整理并刮削可以说「入库到电影库」。助手会自动匹配已有任务，不需要创建联动规则。</small>
    <div class="transcript" role="log" aria-label="对话">
      <div v-for="(turn,i) in turns" :key="i" :class="['bubble', turn.role]"><b>{{ turn.role === 'user' ? '你' : 'AI' }}</b><span>{{ turn.text }}</span></div>
    </div>
    <form @submit.prevent="send"><label for="assistant-input">消息</label><input id="assistant-input" v-model="input" maxlength="1500" placeholder="例如：帮我找《大闹天宫》的高清版本并入库" /><button :disabled="!!busy || !input.trim()">发送</button></form>
    <p v-if="busy" role="status">{{ busy }}</p><p v-if="error" role="alert">{{ error }}</p>
    <div v-if="hits.length" class="card">
      <label v-if="works.length">确认作品 <select v-model="workIndex" :disabled="!!busy"><option :value="-1">候选不唯一，请选择作品</option><option v-for="(w,i) in works" :key="w.media_type+w.tmdb_id" :value="i">{{w.title}} · {{w.year || '年份未知'}} · {{w.media_type==='tv'?'剧集':'电影'}} · TMDB {{w.tmdb_id}}</option></select></label>
      <label>候选资源（{{ hits.length }}）<select v-model="selected" :disabled="!!busy"><option :value="-1">请选择资源</option><option v-for="({item,route},i) in hits" :key="i" :value="i">{{ i+1 }}. [{{ item.platform }}] {{ item.title || '未命名' }} {{ route ? ' → ' + describe(route) : '' }}</option></select></label>
      <small v-if="hit" class="source">{{ hit.url }}</small>
      <button v-if="choice?.route" :disabled="!hit || !!busy || !work || choice.route.media_type!==work.media_type" @click="prepare">预览入库计划</button>
    </div>
    <div v-if="preview && hit" class="card"><h3>确认入库 · {{ hit.title }}</h3>
      <p><strong>{{preview.plan.work.title}}</strong> · {{preview.plan.work.year}} · {{preview.plan.work.media_type==='tv'?'剧集':'电影'}} · TMDB {{preview.plan.work.tmdb_id}}</p>
      <p>转存到账号 #{{ preview.plan.account_id }} 的 <strong>{{ preview.plan.path }}</strong>。{{ preview.count ? `分享中已选 ${preview.count} 项：${preview.files?.join('、')}${preview.count > 5 ? '…' : ''}` : '提交一条网盘离线下载任务。' }}</p>
      <ol><li v-for="(step,i) in preview.plan.steps" :key="i">{{ step }}</li></ol>
      <p>确认后在源目录下创建独立暂存子目录。只整理其中通过核对的媒体文件，目标库为 {{preview.plan.library}}，本地 STRM 分组为 {{preview.plan.local_group}}。无法确认季集或旧 NFO 身份冲突时停止，不回滚已执行步骤。</p>
      <button :disabled="!!busy" @click="confirm">确认并自动执行</button> <button @click="preview = undefined">取消</button>
    </div>
    <AssistantRunStatus :revision="historyVersion" />
  </section>
</template>
<style scoped>
.assistant { max-width: 900px; margin: 0 auto; display: grid; gap: 14px; }
.assistant h2,.assistant h3,.assistant p { margin: 0; } header p,small { opacity: .82; }
label { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; } select,input { min-width: 0; max-width: 100%; padding: 8px; color: inherit; background: var(--bg-card, Canvas); border: 1px solid var(--border-color,#8886); border-radius: 6px; }
button { padding: 6px 10px; cursor: pointer; } button:disabled { opacity:.6;cursor:default; } form { display: flex; align-items: center; gap: 8px; } form input { flex: 1; }
.transcript,.card { display: grid; gap: 10px; }.bubble,.card { border: 1px solid var(--border-color,#8886); border-radius: 10px; padding: 12px; }.bubble { white-space: pre-wrap; overflow-wrap: anywhere; }.bubble b { margin-right: 8px; }.bubble.user { margin-left: 8%; }.source { overflow-wrap:anywhere; } .card button { justify-self:start; } [role=alert] { color: var(--danger-color,#bb4433); }
</style>
