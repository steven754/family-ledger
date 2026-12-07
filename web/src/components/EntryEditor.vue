<script setup>
import { ref, computed, watch } from 'vue'
import { showToast } from 'vant'
import { api } from '../api'
import { dayString, toMinor, rateMicros } from '../utils'
import CategoryForm from './CategoryForm.vue'
const props = defineProps({ ledger: Object, user: Object, members: Array, categories: Array, accounts: Array, entry: Object })
const emit = defineEmits(['saved', 'close', 'category-created'])
const draftKey = `family-draft-${props.user.id}-${props.ledger.id}`
let draft = {}; try { draft = JSON.parse(localStorage.getItem(draftKey) || '{}') } catch { /* unavailable storage */ }
const initial = props.entry ? { ...props.entry, amount: (props.entry.amount_minor / 100).toFixed(2), rate: String(props.entry.fx_rate_micros / 1e6), to_account_id: props.entry.meta?.to_account_id || '' } : { type: 'EXPENSE', amount: '', currency: props.ledger.base_currency, rate: '1', day: dayString(), paid_by_user_id: props.user.id, category_id: '', account_id: props.accounts[0]?.id || '', to_account_id: '', note: '', ...draft }
const form = ref(initial), busy = ref(false), calendar = ref(false), quickCategory = ref(false)
const options = computed(() => props.categories.filter(x => x.kind === form.value.type))
const draftSave = () => { if (!props.entry) { try { localStorage.setItem(draftKey, JSON.stringify(form.value)) } catch { /* storage full */ } } }
watch(form, draftSave, { deep: true })
watch(() => form.value.type, () => { if (!options.value.some(c => c.id === form.value.category_id)) form.value.category_id = '' })
watch(() => form.value.currency, value => { if (value === props.ledger.base_currency) form.value.rate = '1' })
function chooseDate(date) { form.value.day = dayString(date); calendar.value = false }
function created(category) { form.value.category_id = category.id; quickCategory.value = false; emit('category-created', category) }
async function save() {
  if (busy.value) return; busy.value = true
  try { const body = { ...form.value, amount_minor: toMinor(form.value.amount), fx_rate_micros: rateMicros(form.value.rate), paid_by_user_id: Number(form.value.paid_by_user_id), category_id: form.value.type === 'TRANSFER' ? null : Number(form.value.category_id) || null, account_id: Number(form.value.account_id) || null, meta: { ...(props.entry?.meta || {}), ...(form.value.type === 'TRANSFER' ? { to_account_id: Number(form.value.to_account_id) } : {}) }, occurred_at: props.entry?.occurred_at || new Date().toISOString() }
    const saved = await api(`/ledgers/${props.ledger.id}/entries${props.entry ? '/' + props.entry.id : ''}`, { method: props.entry ? 'PUT' : 'POST', body }); if (!props.entry) { try { localStorage.removeItem(draftKey) } catch {} }; showToast('已保存'); emit('saved', saved)
  } catch (e) { showToast(e.message) } finally { busy.value = false }
}
</script>
<template>
  <section class="entry-editor"><form @submit.prevent="save">
    <div class="segmented type-tabs"><button v-for="[key,label] in [['EXPENSE','支出'],['INCOME','收入'],['TRANSFER','转账']]" :key="key" type="button" :class="{active:form.type===key}" @click="form.type=key">{{label}}</button></div>
    <div class="card amount-card"><label for="entry-amount">{{form.type==='EXPENSE'?'支出金额':form.type==='INCOME'?'收入金额':'转账金额'}}</label><div class="amount-input"><input id="entry-amount" v-model="form.amount" inputmode="decimal" placeholder="0.00" required aria-label="金额"><span>{{form.currency}}</span></div></div>
    <div v-if="form.type!=='TRANSFER'" class="card"><div class="card-heading"><h2>分类</h2><button type="button" class="text-button" @click="quickCategory=true">＋ 新分类</button></div><div class="category-grid"><button v-for="cat in options" :key="cat.id" type="button" :class="{selected:form.category_id===cat.id}" @click="form.category_id=cat.id">{{cat.name}}</button></div></div>
    <div class="card info-card"><button type="button" class="date-callout" @click="calendar=true" aria-label="选择记账日期"><span>记账日期<small>统计以此为准</small></span><b>{{form.day}} <van-icon aria-hidden="true" name="arrow"/></b></button><label class="inline-field"><span>{{form.type==='TRANSFER'?'转出账户':'账户'}}</span><select v-model="form.account_id" aria-label="账户"><option value="">未指定账户</option><option v-for="a in accounts" :key="a.id" :value="a.id">{{a.name}}</option></select></label><label v-if="form.type==='TRANSFER'" class="inline-field"><span>转入账户</span><select v-model="form.to_account_id" required aria-label="转入账户"><option value="">请选择</option><option v-for="a in accounts.filter(a=>a.id!==Number(form.account_id))" :key="a.id" :value="a.id">{{a.name}}</option></select></label><label class="inline-field"><span>备注</span><textarea v-model="form.note" rows="1" maxlength="1000" placeholder="选填" aria-label="备注"></textarea></label></div>
    <div class="card payer-card"><div class="card-heading"><h2>{{form.type==='INCOME'?'谁收入的钱':'谁付的钱'}}</h2></div><label v-for="m in members" :key="m.id" class="payer-item"><i class="avatar">{{m.display_name.slice(0,1)}}</i><span>{{m.display_name}}{{m.user_id===user.id?'（我）':''}}</span><input type="radio" v-model="form.paid_by_user_id" :value="m.user_id" name="payer" :aria-label="`付款人 ${m.display_name}`"></label></div>
    <div class="card info-card"><label class="inline-field"><span>币种</span><input v-model="form.currency" maxlength="3" pattern="[A-Z]{3}" required aria-label="币种"></label><label v-if="form.currency!==ledger.base_currency" class="inline-field"><span>折合 {{ledger.base_currency}} 汇率</span><input v-model="form.rate" inputmode="decimal" aria-label="汇率"></label></div>
    <p v-if="form.type==='TRANSFER'" class="muted transfer-tip">转账不计入收入和支出。</p>
    <div class="submit-area"><van-button block round type="primary" native-type="submit" :loading="busy">{{entry?'保存修改':'保存'}}</van-button><van-button v-if="entry" block round plain class="cancel-button" type="default" @click="emit('close')">取消</van-button></div>
  </form></section>
  <van-calendar v-model:show="calendar" :min-date="new Date(1900,0,1)" :max-date="new Date(2199,11,31)" :default-date="new Date(form.day+'T12:00:00')" switch-mode="year-month" title="选择记账日期" @confirm="chooseDate"/>
  <van-popup v-model:show="quickCategory" round position="bottom" :style="{maxHeight:'90dvh'}"><CategoryForm v-if="quickCategory" :ledger-id="ledger.id" :kind="form.type" @close="quickCategory=false" @saved="created"/></van-popup>
</template>
