<script setup>
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { showToast, showConfirmDialog } from 'vant'
import { api, refreshSession, setToken } from './api'
import { formatMoney, debounce, dayString, rangeFor } from './utils'
import EntryEditor from './components/EntryEditor.vue'
import Statistics from './components/Statistics.vue'
import Settings from './components/Settings.vue'
const user = ref(null), booting = ref(true), bootError = ref(''), authMode = ref('login'), allowRegistration = ref(true), authBusy = ref(false)
const authForm = ref({ email: '', password: '', display_name: '' })
const view = ref('entries'), ledgers = ref([]), ledgerId = ref(0), members = ref([]), categories = ref([]), accounts = ref([]), summary = ref({})
const items = ref([]), cursor = ref(''), finished = ref(false), loading = ref(false), refreshing = ref(false), listError = ref(''), query = ref(''), payer = ref(''), filterDates = ref([]), datePicker = ref(false)
const searchOpen = ref(false), editingEntry = ref(null), ledgerPicker = ref(false), ledgerAction = ref(''), ledgerInput = ref(''), ledgerBusy = ref(false), mutationBusy = ref(false)
const entryType = ref(''), fromStatistics = ref(false)
const statsFilters = ref({selection:'month', range:rangeFor('month'), categoryPayer:''})
const listScopeTitle = computed(() => `${members.value.find(m=>String(m.user_id)===payer.value)?.display_name || '全部家人'}的${{EXPENSE:'支出',INCOME:'收入',TRANSFER:'转账'}[entryType.value] || '账单'}明细`)
let listGeneration = 0, catalogGeneration = 0
const ledger = computed(() => ledgers.value.find(l=>l.id===ledgerId.value))
const money = n=>formatMoney(n, ledger.value?.base_currency || 'CNY')
const groups = computed(()=> { const map = new Map(); for (const e of items.value) { if (!map.has(e.day)) map.set(e.day,[]); map.get(e.day).push(e) } return [...map].sort((a,b)=>b[0].localeCompare(a[0])) })
const categoryFor = entry=>categories.value.find(c=>c.id===entry.category_id)
const payerFor = entry=>members.value.find(m=>m.user_id===entry.paid_by_user_id)?.display_name || '成员'
const dayIncome = rows=>rows.filter(e=>e.type==='INCOME').reduce((n,e)=>n+e.amount_base_minor,0)
const dayTotal = rows=>rows.filter(e=>e.type==='EXPENSE').reduce((n,e)=>n+e.amount_base_minor,0)
const summaryCards = computed(()=>[['近7日支出',summary.value.last_7_expense],['本月支出',summary.value.month_expense],['本月收入',summary.value.month_income],['总支出',summary.value.total_expense],['总收入',summary.value.total_income],['结余',summary.value.balance]])
function rememberLedger(id) { try { localStorage.setItem(`family-ledger-${user.value.id}`,String(id)) } catch {} }
async function loadLedgers(preferred) { ledgers.value=await api('/ledgers'); let remembered=0; try {remembered=Number(localStorage.getItem(`family-ledger-${user.value.id}`))}catch{}; ledgerId.value=ledgers.value.find(l=>l.id===(preferred||ledgerId.value||remembered))?.id || ledgers.value[0]?.id || 0 }
async function catalogs() { const current=++catalogGeneration; const id=ledgerId.value; const results=await Promise.all([api(`/ledgers/${id}/members`),api(`/ledgers/${id}/categories`),api(`/ledgers/${id}/accounts`)]); if(current===catalogGeneration){[members.value,categories.value,accounts.value]=results} }
async function loadSummary() { const id=ledgerId.value; const result=await api(`/ledgers/${id}/summary`);if(id===ledgerId.value)summary.value=result }
async function loadEntries(reset=false) { if(!ledgerId.value) return; if(!reset&&(finished.value||loading.value))return; if(reset){listGeneration++;cursor.value='';finished.value=false;items.value=[]};const generation=listGeneration; loading.value=true;listError.value=''; const params=new URLSearchParams({mode:'browse',limit:'40'});if(cursor.value)params.set('cursor',cursor.value);if(query.value)params.set('q',query.value);if(payer.value)params.set('paid_by_user_id',payer.value);if(entryType.value)params.set('type',entryType.value);if(filterDates.value.length){params.set('from',filterDates.value[0]);params.set('to',filterDates.value[1])}
  try {const data=await api(`/ledgers/${ledgerId.value}/entries?${params}`);if(generation!==listGeneration)return;const known=new Set(items.value.map(e=>e.id));items.value.push(...data.items.filter(e=>!known.has(e.id)));cursor.value=data.next_cursor;finished.value=!data.has_more} catch(e){if(generation===listGeneration){listError.value=e.message;finished.value=true}} finally{if(generation===listGeneration){loading.value=false;refreshing.value=false}} }
async function refreshAll() { try { await Promise.all([catalogs(),loadSummary(),loadEntries(true)]) } catch(e){showToast(e.message);refreshing.value=false} }
watch(ledgerId, async id=>{if(!id)return;rememberLedger(id);query.value='';payer.value='';filterDates.value=[];entryType.value='';fromStatistics.value=false;statsFilters.value={selection:'month',range:rangeFor('month'),categoryPayer:''};summary.value={};members.value=[];categories.value=[];accounts.value=[];await refreshAll()})
watch(view, async () => { window.scrollTo(0,0); if (user.value && ledgerId.value) { try { await Promise.all([loadLedgers(), catalogs()]) } catch(e) { showToast(e.message) } } })
const debouncedSearch=debounce(()=>loadEntries(true),300)
watch([query,payer,filterDates,entryType], ([q,p,dates,type], [oldQ,oldP,oldDates,oldType]) => {
  debouncedSearch.cancel()
  if(p!==oldP || dates!==oldDates || type!==oldType) loadEntries(true)
  else if(q!==oldQ) { listGeneration++; loading.value=true; debouncedSearch() }
})
function showMemberEntries({userId,from,to}) {
  debouncedSearch.cancel()
  query.value='';payer.value=String(userId);filterDates.value=[from,to];entryType.value='EXPENSE';fromStatistics.value=true;searchOpen.value=false;view.value='entries'
}
function clearEntryFilters() { query.value='';payer.value='';filterDates.value=[];entryType.value='';fromStatistics.value=false }
function expired(){user.value=null;ledgerId.value=0;items.value=[];editingEntry.value=null;view.value='entries';showToast('登录已过期，请重新登录')}
async function boot(){booting.value=true;bootError.value='';try {const cfg=await api('/auth/config');allowRegistration.value=cfg.registration_enabled;try {const session=await refreshSession();user.value=session.user;await loadLedgers()}catch(e){if(e.code!=='REFRESH_EXPIRED')throw e}}catch(e){bootError.value=e.message||'无法连接服务'}finally{booting.value=false}}
onMounted(()=>{window.addEventListener('session-expired',expired);boot()});onUnmounted(()=>{window.removeEventListener('session-expired',expired);debouncedSearch.cancel()})
async function authenticate(){if(authBusy.value)return;authBusy.value=true;try{const data=await api(`/auth/${authMode.value}`,{method:'POST',body:authForm.value});setToken(data.access_token);user.value=data.user;authForm.value.password='';await loadLedgers()}catch(e){showToast(e.message)}finally{authBusy.value=false}}
async function logout(){if(mutationBusy.value)return;mutationBusy.value=true;try{await api('/auth/logout',{method:'POST'});setToken('');user.value=null;ledgerId.value=0;items.value=[];view.value='entries'}catch(e){showToast(e.message)}finally{mutationBusy.value=false}}
function newEntry(){if(view.value==='add')return;editingEntry.value=null;view.value='add'}
function edit(entry){editingEntry.value=entry;view.value='add'}
async function saved(){view.value='entries';editingEntry.value=null;await Promise.all([loadEntries(true),loadSummary()])}
async function remove(entry){if(mutationBusy.value)return;mutationBusy.value=true;try{await showConfirmDialog({title:'删除这笔记录？',message:`${entry.day} · ${money(entry.amount_base_minor)}，确认后将从统计中移除。`});await api(`/ledgers/${ledgerId.value}/entries/${entry.id}?version=${entry.version}`,{method:'DELETE'});await saved();showToast('记录已删除')}catch(e){if(e?.message)showToast(e.message)}finally{mutationBusy.value=false}}
async function submitLedger(){if(ledgerBusy.value)return;ledgerBusy.value=true;try{const joining=ledgerAction.value==='join';const data=await api(joining?'/ledgers/join':'/ledgers',{method:'POST',body:joining?{invite_code:ledgerInput.value}:{name:ledgerInput.value,base_currency:'CNY'}});ledgerAction.value='';ledgerPicker.value=false;ledgerInput.value='';editingEntry.value=null;view.value='entries';await loadLedgers(data.id)}catch(e){showToast(e.message)}finally{ledgerBusy.value=false}}
function chooseRange(dates){filterDates.value=dates.map(dayString);datePicker.value=false}
</script>
<template>
  <div v-if="booting" class="boot-screen"><van-loading>正在打开家庭账本</van-loading></div>
  <div v-else-if="bootError" class="boot-screen"><h2>暂时无法连接账本</h2><p>{{ bootError }}</p><van-button type="primary" @click="boot">重试连接</van-button></div>
  <div v-else-if="!user" class="auth-page">
    <div class="auth-brand"><div class="brand-mark"><van-icon aria-hidden="true" name="notes-o" /></div><h1>家庭账本</h1><p>多人共享，一起记账</p></div>
    <div class="auth-tabs segmented"><button :class="{active:authMode==='login'}" @click="authMode='login'">登录</button><button v-if="allowRegistration" :class="{active:authMode==='register'}" @click="authMode='register'">立即注册</button></div>
    <form class="auth-form" @submit.prevent="authenticate">
      <div class="card auth-fields">
        <label v-if="authMode==='register'" class="field-label">昵称<input v-model.trim="authForm.display_name" required maxlength="40" autocomplete="nickname" placeholder="请输入昵称" aria-label="昵称"></label>
        <label class="field-label">邮箱<input type="email" v-model.trim="authForm.email" required maxlength="254" autocomplete="username" placeholder="请输入邮箱" aria-label="邮箱"></label>
        <label class="field-label">密码<input type="password" v-model="authForm.password" required minlength="8" maxlength="72" :autocomplete="authMode==='register'?'new-password':'current-password'" placeholder="至少 8 位字符" aria-label="密码"></label>
      </div>
      <div class="submit-area"><van-button block round type="primary" native-type="submit" :loading="authBusy">{{ authMode==='login'?'登录账本':'创建账号' }}</van-button></div>
      <p class="auth-tip">{{authMode==='register'?'注册后将创建以你昵称命名的账本，也可以加入家人的账本。':'登录状态会自动续期，退出登录后失效。'}}</p>
      <p v-if="!allowRegistration" class="auth-tip">注册已关闭，请联系管理员。</p>
    </form>
  </div>
  <div v-else class="app-shell">
    <header class="mobile-header">
      <button v-if="view==='add'" class="header-back" aria-label="返回明细" @click="view='entries'"><van-icon aria-hidden="true" name="arrow-left"/></button>
      <button v-if="view==='entries'||view==='add'" class="header-title" @click="ledgerPicker=true">{{view==='add'&&editingEntry?'编辑账单':ledger?.name||'选择账本'}} <van-icon aria-hidden="true" name="arrow-down"/></button>
      <h1 v-else>{{view==='stats'?'统计':'我的'}}</h1>
      <button v-if="view==='entries'" class="header-action" aria-label="搜索与筛选" :aria-expanded="searchOpen" @click="searchOpen=!searchOpen"><van-icon aria-hidden="true" name="search"/></button>
    </header>
    <main class="main-content">
      <template v-if="ledger">
        <template v-if="view==='entries'">
          <section v-if="!fromStatistics" class="summary-grid" aria-label="收支汇总"><div v-for="([label,value],i) in summaryCards" :key="label" class="summary-item"><span>{{label}}</span><strong>{{money(value)}}</strong></div></section>
          <section v-if="fromStatistics" class="card member-detail-scope" aria-label="成员明细范围"><div><h2>{{listScopeTitle}}</h2><p>{{filterDates.length?filterDates.join(' 至 '):'全部日期'}}</p></div><button class="text-button" @click="view='stats'">返回统计</button></section>
          <p class="date-basis">按记账日期统计 · 本位币 {{ledger.base_currency}}</p>
          <div v-if="searchOpen||query||payer||filterDates.length||entryType" class="list-toolbar">
            <div class="search-field"><van-icon aria-hidden="true" name="search"/><input v-model="query" aria-label="搜索备注" placeholder="搜索备注"></div>
            <select v-model="payer" aria-label="筛选成员"><option value="">所有成员</option><option v-for="m in members" :key="m.id" :value="String(m.user_id)">{{m.display_name}}</option></select>
            <select v-model="entryType" aria-label="筛选账单类型"><option value="">全部类型</option><option value="EXPENSE">支出</option><option value="INCOME">收入</option><option value="TRANSFER">转账</option></select>
            <button class="filter-button" @click="datePicker=true"><van-icon aria-hidden="true" name="calendar-o"/>{{filterDates.length?filterDates.map(d=>d.slice(5)).join(' 至 '):'全部日期'}}</button><button v-if="query||payer||filterDates.length||entryType" class="text-button" @click="clearEntryFilters">清除筛选</button>
          </div>
          <div v-if="listError" class="error-box">{{listError}} <button @click="loadEntries(true)">重试</button></div>
          <van-pull-refresh v-model="refreshing" @refresh="refreshAll">
            <van-list :loading="loading" :finished="finished" :immediate-check="false" @load="loadEntries(false)">
              <div v-for="[day,entries] in groups" :key="day" class="day-group">
                <div class="day-heading"><span>{{day}}{{day===dayString()?' 今天':''}}</span><small>支出 {{money(dayTotal(entries))}} · 收入 {{money(dayIncome(entries))}}</small></div>
                <van-swipe-cell v-for="entry in entries" :key="entry.id">
                  <div class="entry-row" role="button" tabindex="0" :aria-label="`编辑记录 ${entry.id}`" @click="edit(entry)" @keydown.enter.self="edit(entry)" @keydown.space.prevent.self="edit(entry)">
                    <div class="entry-description"><b>{{entry.type==='TRANSFER'?'账户转账':categoryFor(entry)?.name||'已删除分类'}}</b><p>{{new Date(entry.occurred_at).toLocaleTimeString('zh-CN',{hour:'2-digit',minute:'2-digit'})}} · {{payerFor(entry)}}<span v-if="entry.note"> · {{entry.note}}</span></p></div>
                    <div class="entry-amount" :class="{income:entry.type==='INCOME',transfer:entry.type==='TRANSFER'}"><b>{{entry.type==='INCOME'?'+':entry.type==='EXPENSE'?'−':''}}{{money(entry.amount_base_minor)}}</b><small v-if="entry.currency!==ledger.base_currency">{{formatMoney(entry.amount_minor,entry.currency)}}</small></div>
                    <div class="entry-actions"><button @click.stop="edit(entry)" :aria-label="`编辑记录 ${entry.id}`"><van-icon aria-hidden="true" name="edit"/></button><button @click.stop="remove(entry)" :disabled="mutationBusy" :aria-label="`删除记录 ${entry.id}`"><van-icon aria-hidden="true" name="delete-o"/></button></div>
                  </div>
                  <template #right><van-button square type="primary" text="编辑" @click="edit(entry)"/><van-button square type="danger" text="删除" :disabled="mutationBusy" @click="remove(entry)"/></template>
                </van-swipe-cell>
              </div>
              <van-empty v-if="!loading&&!items.length&&!listError" :description="query||payer||filterDates.length||entryType?'当前筛选下暂无账单':'还没有账单，去记一笔吧'"/>
              <div class="list-footer" v-if="items.length"><span v-if="finished">没有更多了</span><button v-else class="text-button" :disabled="loading" @click="loadEntries(false)">加载更多</button></div>
            </van-list>
          </van-pull-refresh>
        </template>
        <EntryEditor v-else-if="view==='add'" :key="editingEntry?.id||'new'" :ledger="ledger" :user="user" :members="members" :categories="categories" :accounts="accounts" :entry="editingEntry" @close="view='entries'" @saved="saved" @category-created="c=>categories.push(c)"/>
        <Statistics v-else-if="view==='stats'" :ledger="ledger" v-model:filters="statsFilters" @member-details="showMemberEntries"/>
        <Settings v-else :ledger="ledger" :user="user" :members="members" :categories="categories" :accounts="accounts" @reload="catalogs" @ledger-updated="loadLedgers()" @logout="logout" @choose-ledger="ledgerPicker=true"/>
      </template>
    </main>
    <nav class="bottom-nav" aria-label="主导航"><button v-for="[key,label,icon] in [['entries','明细','orders-o'],['add','记一笔','add-o'],['stats','统计','chart-trending-o'],['settings','我的','user-o']]" :key="key" :class="{active:view===key}" :aria-current="view===key?'page':undefined" @click="key==='add'?newEntry():view=key"><van-icon aria-hidden="true" :name="icon"/>{{label}}</button></nav>
  </div>
  <van-popup v-model:show="ledgerPicker" round position="bottom"><section class="sheet-content"><div class="sheet-heading"><h2>选择账本</h2><button class="icon-button" aria-label="关闭账本选择" @click="ledgerPicker=false">×</button></div><button v-for="l in ledgers" :key="l.id" class="ledger-option" :class="{selected:ledgerId===l.id}" @click="ledgerId=l.id;ledgerPicker=false;view='entries'"><span><b>{{l.name}}</b><small>{{l.role==='OWNER'?'我的':'共享'}} · {{l.member_count}} 位成员 · {{l.base_currency}}</small></span><van-icon aria-hidden="true" v-if="ledgerId===l.id" name="checked"/></button><div class="ledger-buttons"><van-button round plain type="primary" @click="ledgerAction='create';ledgerInput=''">创建账本</van-button><van-button round type="primary" @click="ledgerAction='join';ledgerInput=''">加入账本</van-button></div><form v-if="ledgerAction" @submit.prevent="submitLedger" class="inline-ledger-form"><label class="field-label">{{ledgerAction==='join'?'六位邀请码':'新账本名称'}}<input v-model.trim="ledgerInput" required :minlength="ledgerAction==='join'?6:1" :maxlength="ledgerAction==='join'?6:80" :placeholder="ledgerAction==='join'?'输入家人分享的邀请码':'请输入账本名称'" aria-label="账本输入"></label><van-button block round type="primary" native-type="submit" :loading="ledgerBusy">{{ledgerAction==='join'?'加入账本':'创建账本'}}</van-button></form></section></van-popup>
  <van-calendar v-model:show="datePicker" type="range" :allow-same-day="true" :min-date="new Date(1900,0,1)" :max-date="new Date(2199,11,31)" switch-mode="year-month" title="按记账日期筛选" @confirm="chooseRange"/>
</template>
