<script setup lang="ts">
import { onActivated, onDeactivated, onMounted, onUnmounted, ref, watch } from "vue";
import { assistantApi, type HistoryItem } from "@/api/aiAssistant";
import SvgIcon from "@/components/icons/SvgIcon.vue";

const props = defineProps<{ revision: number }>();
const items = ref<HistoryItem[]>([]);
const error = ref("");
const loaded = ref(false);
let active = false;
let busy = false;
let timer: ReturnType<typeof setTimeout> | undefined;

async function refresh() {
  if (!active || busy) return;
  clearTimeout(timer);
  busy = true;
  try {
    items.value = await assistantApi.history();
    error.value = "";
  } catch (e) {
    error.value = e instanceof Error ? e.message : "读取失败";
  } finally {
    loaded.value = true;
    busy = false;
    if (active) timer = setTimeout(refresh, 5000);
  }
}
function start() {
  if (active) return;
  active = true;
  void refresh();
}
function stop() {
  active = false;
  clearTimeout(timer);
}
function badge(job: HistoryItem) {
  if (job.receipt?.status === "failed" || job.status === "failed") return { kind: "failed", label: "未完成" };
  if (job.receipt?.status === "success") return { kind: "success", label: "已入库" };
  if (job.receipt?.status === "running") return { kind: "active", label: "核验中" };
  if (job.status === "success") return { kind: "active", label: "等待整理" };
  if (job.status === "retrying") return { kind: "active", label: "转存重试" };
  if (job.status === "running") return { kind: "active", label: "转存中" };
  return { kind: "active", label: "等待转存" };
}
watch(() => props.revision, refresh);
onMounted(start);
onActivated(start);
onDeactivated(stop);
onUnmounted(stop);
</script>

<template>
  <section class="history" aria-labelledby="assistant-history-title">
    <header>
      <SvgIcon name="clock-rotate-left" :size="17" />
      <h3 id="assistant-history-title">最近入库</h3>
      <span v-if="items.length" class="history-count">{{ items.length }}</span>
    </header>
    <p v-if="error" class="history-note history-note--error" role="alert">读取入库记录失败：{{ error }}</p>
    <p v-else-if="!loaded" class="history-note" role="status">正在读取入库记录…</p>
    <div v-else-if="!items.length" class="history-note empty">
      <SvgIcon name="box-archive" :size="22" />
      <strong>还没有入库记录</strong>
      <span>确认转存后，可以在这里查看进度。</span>
    </div>
    <div v-if="items.length" class="history-list">
      <details v-for="job in items" :key="job.task_id" class="history-entry">
        <summary>
          <span class="entry-title" :title="job.name">{{ job.name || '未命名资源' }}</span>
          <span class="badge" :class="`badge--${badge(job).kind}`">{{ badge(job).label }}</span>
          <SvgIcon name="chevron-down" :size="12" class="entry-arrow" />
        </summary>
        <div class="entry-detail">
          <strong>{{ job.receipt?.message || job.message || badge(job).label }}</strong>
          <dl>
            <dt>资源</dt><dd>{{ job.name || '未命名资源' }}</dd>
            <dt>路径</dt><dd>{{ job.path || '—' }}</dd>
            <dt>任务 ID</dt><dd>{{ job.task_id }}</dd>
          </dl>
          <ol v-if="job.receipt?.steps?.length">
            <li v-for="(step, i) in job.receipt.steps" :key="i">
              <b>{{ step.name }}</b> · {{ step.message }}<p v-if="step.ai_review" class="review">AI：{{ step.ai_review }}</p>
            </li>
          </ol>
        </div>
      </details>
    </div>
  </section>
</template>

<style scoped>
.history { min-width: 0; background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius-card); box-shadow: var(--shadow-card); }
header { display: flex; align-items: center; gap: 8px; padding: 13px 15px; border-bottom: 1px solid var(--border); }
header svg { color: var(--accent-text); }
h3 { flex: 1; margin: 0; font-size: 15px; }
.history-count, .badge { border-radius: var(--radius-pill); background: var(--surface-sunken); padding: 2px 8px; font-size: 11px; font-weight: 600; color: var(--text-muted); white-space: nowrap; }
.history-note { margin: 0; padding: 16px; color: var(--text-muted); overflow-wrap: anywhere; }
.history-note--error { color: var(--danger); }
.empty { display: grid; gap: 4px; justify-items: center; text-align: center; padding-block: 24px; font-size: 12px; }
.empty svg { margin-bottom: 4px; }
.history-list { max-height: min(64dvh, 680px); overflow: auto; }
.history-entry + .history-entry { border-top: 1px solid var(--border); }
summary { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; align-items: center; gap: 8px; padding: 12px 14px; cursor: pointer; list-style: none; }
summary::-webkit-details-marker { display: none; }
summary:hover { background: var(--surface-hover); }
.entry-title { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; font-weight: 600; }
.entry-arrow { color: var(--text-muted); }
[open] > summary .entry-arrow { transform: rotate(180deg); }
.badge--failed { color: var(--danger); background: color-mix(in srgb, var(--danger) 10%, var(--surface)); }
.badge--active { color: var(--accent-text); background: var(--accent-soft); }
.badge--success { color: var(--text); background: color-mix(in srgb, var(--success) 18%, var(--surface)); }
.entry-detail { padding: 0 14px 12px; font-size: 12px; overflow-wrap: anywhere; }
.entry-detail dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 4px 8px; margin: 8px 0; }
.entry-detail dt, .review { color: var(--text-muted); }
.entry-detail dd, .review { margin: 0; }
.entry-detail ol { padding-left: 18px; margin: 6px 0 0; }
.entry-detail li + li { margin-top: 6px; }
</style>
