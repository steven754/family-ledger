<script setup>
import { ref, computed, watch, onUnmounted } from 'vue'
import { api } from '../api'
import { dayString, formatMoney, rangeFor, debounce } from '../utils'
const props = defineProps({ ledger: Object })
const emit = defineEmits(['member-details'])
const filters = defineModel('filters', { required: true })
const rangeMenu = ref(false), trendScroll = ref(null)
const rangeActions = [{name:'本月',key:'month'},{name:'上月',key:'last'},{name:'近30天',key:'30'},{name:'自定义',key:'custom'}]
function selectRange(action){rangeMenu.value=false;pick(action.key)}
function moveTrend(direction){trendScroll.value?.scrollBy({left:direction*trendScroll.value.clientWidth,behavior:'smooth'})}
const calendar = ref(false), data = ref(null), error = ref(''), busy = ref(false)
const categoryBusy = ref(false), categoryError = ref('')
const chosenDay = ref(null), categoryMenu = ref(false)
const range = computed(() => filters.value.range)
const selection = computed(() => filters.value.selection)
const categoryPayer = computed(() => filters.value.categoryPayer)
let generation = 0
async function load(categoryOnly = false) {
  const current = ++generation
  if (categoryOnly) { categoryBusy.value = true; categoryError.value = '' }
  else { busy.value = true; error.value = ''; categoryError.value = '' }
  const params = new URLSearchParams({from: range.value[0], to: range.value[1]})
  if (categoryPayer.value) params.set('category_paid_by_user_id', categoryPayer.value)
  try {
    const result = await api(`/ledgers/${props.ledger.id}/statistics?${params}`)
    if (generation === current) { data.value = result; if (!categoryOnly) chosenDay.value = null }
  } catch (e) {
    if (generation === current) {
      if (categoryOnly) categoryError.value = e.message
      else { error.value = e.message; data.value = null }
    }
  } finally { if (generation === current) { busy.value = false; categoryBusy.value = false } }
}
const debouncedLoad = debounce(() => load(true), 250)
watch([() => props.ledger.id, () => range.value[0], () => range.value[1], categoryPayer], (next, previous) => {
  debouncedLoad.cancel()
  generation++
  if (data.value && !busy.value && next.slice(0, 3).every((value, i) => value === previous[i])) {
    categoryBusy.value = true
    categoryError.value = ''
    debouncedLoad()
  } else load()
}, { immediate: true })
onUnmounted(() => { generation++; debouncedLoad.cancel() })
function pick(key) { if (key === 'custom') { calendar.value = true; return } filters.value = {...filters.value, selection: key, range: rangeFor(key)} }
function choose(dates) { filters.value = {...filters.value, range: dates.map(dayString), selection: 'custom'}; calendar.value = false }
function selectCategoryPayer(action) { categoryMenu.value = false; filters.value = {...filters.value, categoryPayer: action.value} }
function openMember(member) { emit('member-details', {userId: member.user_id, from: data.value.from, to: data.value.to}) }
const money = n => formatMoney(n, props.ledger.base_currency)
const maxMember = computed(() => Math.max(1, ...(data.value?.members || []).map(m => m.amount)))
const maxDaily = computed(() => Math.max(1, ...(data.value?.daily || []).flatMap(d => [d.expense, d.income])))
const categoryActions = computed(() => [{name:'全部家人',value:''}, ...(data.value?.members || []).map(m => ({name:m.name,value:String(m.user_id)}))])
const categoryName = computed(() => categoryActions.value.find(a => a.value === categoryPayer.value)?.name || '全部家人')
const categoryPercent = amount => data.value.category_expense > 0 ? amount / data.value.category_expense * 100 : 0
</script>
<template>
  <div class="stats-range"><span>按记账日期统计</span><button class="text-button" @click="rangeMenu=true">{{rangeActions.find(r=>r.key===selection)?.name}} <van-icon aria-hidden="true" name="arrow-down"/></button></div>
  <div v-if="error" class="error-box">{{error}} <button @click="load()">重试</button></div>
  <van-loading v-if="busy" class="page-loading">统计中</van-loading>
  <template v-else-if="data">
    <section class="card totals-card"><div class="stats-totals"><div class="card"><span>支出</span><strong class="expense">{{money(data.totals.expense)}}</strong></div><div class="card"><span>收入</span><strong class="income">{{money(data.totals.income)}}</strong></div><div class="card"><span>结余</span><strong>{{money(data.totals.balance)}}</strong></div></div><p class="totals-hint">{{range[0]}} 至 {{range[1]}} · 本位币 {{ledger.base_currency}}</p></section>
    <section class="card">
      <div class="card-heading"><h2>家人支出</h2><span>按付款人 · 点击查看明细</span></div>
      <div class="member-chart">
        <button v-for="m in data.members" :key="m.user_id" class="member-line member-drilldown" :aria-label="`查看${m.name}的支出明细`" @click="openMember(m)">
          <span class="member-chart-head"><span><i class="avatar">{{m.name.slice(0,1)}}</i>{{m.name}}</span><b>{{money(m.amount)}} <van-icon aria-hidden="true" name="arrow"/></b></span>
          <span class="bar-track"><span :style="{width:m.amount/maxMember*100+'%'}"></span></span>
        </button>
      </div>
    </section>
    <section class="card category-chart" aria-label="分类占比">
      <div class="card-heading"><h2>分类占比（支出）</h2><button class="text-button category-person" aria-label="筛选分类统计成员" @click="categoryMenu=true">{{categoryName}} <van-icon aria-hidden="true" name="arrow-down"/></button></div>
      <van-loading v-if="categoryBusy" class="category-loading">正在统计{{categoryName}}的支出</van-loading>
      <div v-else-if="categoryError" class="error-box">{{categoryError}} <button @click="load(true)">重试</button></div>
      <template v-else>
      <p class="category-scope">{{categoryName}} · 支出合计 {{money(data.category_expense)}}</p>
      <van-empty v-if="!data.categories.length" :description="`${categoryName}在此期间暂无支出`"/>
      <div v-for="c in data.categories" :key="c.id" class="member-line">
        <div class="member-chart-head"><span>{{c.name}}</span><b>{{money(c.amount)}} · {{categoryPercent(c.amount).toFixed(1)}}%</b></div>
        <div class="bar-track"><div class="category-bar" :style="{width:categoryPercent(c.amount)+'%'}"></div></div>
      </div>
      </template>
    </section>
    <section class="card trend-card"><div class="card-heading"><h2>每日趋势</h2><div class="trend-controls"><button aria-label="往前7天" @click="moveTrend(-1)">‹</button><span>左右滑动查看</span><button aria-label="往后7天" @click="moveTrend(1)">›</button></div></div><p class="trend-detail">{{chosenDay?`${chosenDay.day} · 支出 ${money(chosenDay.expense)} · 收入 ${money(chosenDay.income)}`:'蓝色支出 · 绿色收入 · 点选查看金额'}}</p><div class="trend-scroll" ref="trendScroll"><div class="trend"><button v-for="d in data.daily" :key="d.day" @click="chosenDay=d" :aria-label="`${d.day} 收支`"><div class="bar-pair"><i :style="{height:Math.max(d.expense?2:0,d.expense/maxDaily*100)+'px'}"></i><i :style="{height:Math.max(d.income?2:0,d.income/maxDaily*100)+'px'}"></i></div><small>{{d.day.slice(5)}}</small></button></div></div></section>
  </template>
  <van-action-sheet v-model:show="categoryMenu" title="按付款人查看分类" :actions="categoryActions" cancel-text="取消" @select="selectCategoryPayer"/>
  <van-action-sheet v-model:show="rangeMenu" :actions="rangeActions" cancel-text="取消" @select="selectRange"/>
  <van-calendar v-model:show="calendar" type="range" :allow-same-day="true" :max-range="367" :min-date="new Date(1900,0,1)" :max-date="new Date(2199,11,31)" switch-mode="year-month" title="选择统计日期范围" @confirm="choose"/>
</template>
