<script setup>
import { ref, computed, watch } from 'vue'
import { api } from '../api'
import { dayString, formatMoney, rangeFor } from '../utils'
const props = defineProps({ ledger: Object })
const rangeMenu = ref(false), trendScroll = ref(null)
const rangeActions = [{name:'本月',key:'month'},{name:'上月',key:'last'},{name:'近30天',key:'30'},{name:'自定义',key:'custom'}]
function selectRange(action){rangeMenu.value=false;pick(action.key)}
function moveTrend(direction){trendScroll.value?.scrollBy({left:direction*trendScroll.value.clientWidth,behavior:'smooth'})}
const selection = ref('month'), range = ref(rangeFor('month')), calendar = ref(false), data = ref(null), error = ref(''), busy = ref(false), chosenDay = ref(null)
let generation = 0
async function load() { const current = ++generation; busy.value = true; error.value = ''; try { const result = await api(`/ledgers/${props.ledger.id}/statistics?from=${range.value[0]}&to=${range.value[1]}`); if (generation === current) { data.value = result; chosenDay.value = null } } catch (e) { if (generation === current) error.value = e.message } finally { if (generation === current) busy.value = false } }
watch(() => [props.ledger.id, ...range.value], load, { immediate: true })
function pick(key) { if (key === 'custom') { calendar.value = true; return } selection.value = key; range.value = rangeFor(key) }
function choose(dates) { range.value = dates.map(dayString); selection.value = 'custom'; calendar.value = false }
const money = n => formatMoney(n, props.ledger.base_currency)
const maxMember = computed(() => Math.max(1, ...data.value.members.map(m => m.amount)))
const maxDaily = computed(() => Math.max(1, ...data.value.daily.flatMap(d => [d.expense, d.income])))
</script>
<template>
  <div class="stats-range"><span>按记账日期统计</span><button class="text-button" @click="rangeMenu=true">{{rangeActions.find(r=>r.key===selection)?.name}} <van-icon aria-hidden="true" name="arrow-down"/></button></div>
  <div v-if="error" class="error-box">{{error}} <button @click="load">重试</button></div>
  <van-loading v-if="busy" class="page-loading">统计中</van-loading>
  <template v-else-if="data">
    <section class="card totals-card"><div class="stats-totals"><div class="card"><span>支出</span><strong class="expense">{{money(data.totals.expense)}}</strong></div><div class="card"><span>收入</span><strong class="income">{{money(data.totals.income)}}</strong></div><div class="card"><span>结余</span><strong>{{money(data.totals.balance)}}</strong></div></div><p class="totals-hint">{{range[0]}} 至 {{range[1]}} · 本位币 {{ledger.base_currency}}</p></section>
    <section class="card"><div class="card-heading"><h2>家人支出</h2><span>按付款人</span></div><div class="member-chart"><div v-for="m in data.members" :key="m.user_id" class="member-line"><div class="member-chart-head"><span><i class="avatar">{{m.name.slice(0,1)}}</i>{{m.name}}</span><b>{{money(m.amount)}}</b></div><div class="bar-track"><div :style="{width:m.amount/maxMember*100+'%'}"></div></div></div></div></section>
    <section class="card"><div class="card-heading"><h2>分类占比（支出）</h2></div><van-empty v-if="!data.categories.length" description="暂无支出"/><div v-for="c in data.categories" :key="c.id" class="member-line"><div class="member-chart-head"><span>{{c.name}}</span><b>{{money(c.amount)}} · {{(c.amount/data.totals.expense*100).toFixed(1)}}%</b></div><div class="bar-track"><div class="category-bar" :style="{width:c.amount/data.totals.expense*100+'%'}"></div></div></div></section>
    <section class="card trend-card"><div class="card-heading"><h2>每日趋势</h2><div class="trend-controls"><button aria-label="往前7天" @click="moveTrend(-1)">‹</button><span>左右滑动查看</span><button aria-label="往后7天" @click="moveTrend(1)">›</button></div></div><p class="trend-detail">{{chosenDay?`${chosenDay.day} · 支出 ${money(chosenDay.expense)} · 收入 ${money(chosenDay.income)}`:'蓝色支出 · 绿色收入 · 点选查看金额'}}</p><div class="trend-scroll" ref="trendScroll"><div class="trend"><button v-for="d in data.daily" :key="d.day" @click="chosenDay=d" :aria-label="`${d.day} 收支`"><div class="bar-pair"><i :style="{height:Math.max(d.expense?2:0,d.expense/maxDaily*100)+'px'}"></i><i :style="{height:Math.max(d.income?2:0,d.income/maxDaily*100)+'px'}"></i></div><small>{{d.day.slice(5)}}</small></button></div></div></section>
  </template>
  <van-action-sheet v-model:show="rangeMenu" :actions="rangeActions" cancel-text="取消" @select="selectRange"/>
  <van-calendar v-model:show="calendar" type="range" :allow-same-day="true" :max-range="367" :min-date="new Date(1900,0,1)" :max-date="new Date(2199,11,31)" switch-mode="year-month" title="选择统计日期范围" @confirm="choose"/>
</template>
