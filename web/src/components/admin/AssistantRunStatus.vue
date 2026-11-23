<script setup lang="ts">
import { onActivated, onDeactivated, onMounted, onUnmounted, ref, watch } from "vue";
import { assistantApi, type HistoryItem } from "@/api/aiAssistant";
const props=defineProps<{revision:number}>();
const items=ref<HistoryItem[]>([]), error=ref("");
let active=false, busy=false, timer: ReturnType<typeof setTimeout>|undefined;
async function refresh(){if(!active||busy)return;clearTimeout(timer);busy=true;try{items.value=await assistantApi.history();error.value=""}catch(e){error.value=e instanceof Error?e.message:"读取失败"}finally{busy=false;if(active)timer=setTimeout(refresh,5000)}}
function start(){if(!active){active=true;void refresh()}}
function stop(){active=false;clearTimeout(timer)}
watch(()=>props.revision,refresh);onMounted(start);onActivated(start);onDeactivated(stop);onUnmounted(stop);
</script>
<template><section><h3>最近入库记录</h3><p v-if="error">{{error}}</p><p v-else-if="!items.length">尚未提交入库计划。</p>
<details v-for="job in items" :key="job.task_id"><summary>{{job.name}} · {{job.path}} · {{job.receipt?.message || (job.status==='success'?'等待入库任务执行':job.message || job.status)}}</summary>
<small>转存任务 {{job.task_id}}</small><ol><li v-for="(s,i) in job.receipt?.steps" :key="i"><b>{{s.name}}</b> · {{s.message}} <span v-if="s.ai_review">｜AI：{{s.ai_review}}</span></li></ol></details></section></template>
