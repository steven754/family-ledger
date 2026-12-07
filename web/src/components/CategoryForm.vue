<script setup>
import { ref } from 'vue'
import { showToast } from 'vant'
import { api } from '../api'
const props = defineProps({ ledgerId: Number, category: Object, kind: { default: 'EXPENSE' } })
const emit = defineEmits(['saved', 'close'])
const form = ref({ name: '', kind: props.kind, icon: '🧾', color: '#5CA58A', sort: 100, ...props.category })
const busy = ref(false)
const icons = ['🍜','🥬','🛍️','🚇','🏠','💡','💧','🍼','🪞','🎮','💊','🧾','💼','🧧','🌱','🐈','📚','☕']
async function save() { if (busy.value) return; busy.value = true; try { const data = await api(`/ledgers/${props.ledgerId}/categories${form.value.id ? '/' + form.value.id : ''}`, { method: form.value.id ? 'PUT' : 'POST', body: form.value }); emit('saved', data) } catch (e) { showToast(e.message) } finally { busy.value = false } }
</script>
<template><section class="sheet-content"><div class="sheet-heading"><h2>{{ category ? '编辑分类' : '新建分类' }}</h2><button class="icon-button" aria-label="关闭分类窗口" @click="emit('close')">×</button></div><form @submit.prevent="save"><label class="field-label">分类名称<input v-model.trim="form.name" required maxlength="40" placeholder="例如：宠物用品" aria-label="分类名称"></label><label class="field-label">类型<select v-model="form.kind" :disabled="!!category"><option value="EXPENSE">支出</option><option value="INCOME">收入</option></select></label><div class="field-label">图标<div class="icon-grid"><button v-for="icon in icons" :key="icon" type="button" :class="{ selected: form.icon === icon }" @click="form.icon = icon">{{ icon }}</button></div></div><div class="field-row"><label class="field-label">颜色<input type="color" v-model="form.color" aria-label="分类颜色"></label><label class="field-label">排序<input type="number" v-model.number="form.sort" min="0" max="9999" aria-label="分类排序"></label></div><van-button block round type="primary" native-type="submit" :loading="busy">保存分类</van-button></form></section></template>
