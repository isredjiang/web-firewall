<script setup lang="tsx">
import { computed, h, ref } from 'vue';
import { NButton, NTag } from 'naive-ui';
import { requestV1 } from '@/service/request';

interface Rule { port: string; protocol: string; runtime: boolean; permanent: boolean }
interface Result { ports: Rule[]; pendingReload: boolean }
const rules = ref<Rule[]>([]);
const pending = ref(false);
const loading = ref(false);
const showAdd = ref(false);
const editing = ref<Rule | null>(null);
const port = ref('');
const protocol = ref('tcp');
const search = ref('');
const sidebarCollapsed = ref(false);
const visibleRules = computed(() => { const query = search.value.trim().toLowerCase(); return rules.value.filter(rule => !query || rule.port.toLowerCase().includes(query)).slice().sort((a, b) => Number(a.port.split('-')[0]) - Number(b.port.split('-')[0]) || a.port.localeCompare(b.port)); });
async function refresh() {
  loading.value = true;
  const { data, error } = await requestV1<Result>({ url: '/firewalld/outbound', method: 'GET' });
  loading.value = false;
  if (!error && data) { rules.value = data.ports || []; pending.value = data.pendingReload; }
}
async function add() {
  const value = port.value.trim();
  if (!value) { window.$message?.warning('请输入目标端口'); return; }
  const original = editing.value;
  const { error } = await requestV1({ url: original ? '/firewalld/outbound/edit' : '/firewalld/outbound', method: 'POST', data: { port: value, protocol: protocol.value, ...(original ? { oldPort:original.port, oldProtocol:original.protocol } : {}) } });
  if (!error) { showAdd.value = false; editing.value = null; port.value = ''; await refresh(); window.$message?.success('出站规则已保存并重载'); }
  else await refresh();
}
function remove(row: Rule) {
  window.$dialog?.warning({ title:'删除出站拒绝', content:`确定允许 ${row.port}/${row.protocol} 不再被本面板的规则拒绝？其他防火墙策略仍可能阻止它。`, positiveText:'删除', negativeText:'取消', onPositiveClick:async () => {
    const { error } = await requestV1({ url:'/firewalld/outbound/delete', method:'POST', data:{port:row.port,protocol:row.protocol} });
    if (!error) await refresh();
  } });
}
const columns = computed<any>(() => [
  { title:'目标端口',key:'port' }, { title:'协议',key:'protocol' },
  { title:'动作',render:() => h(NTag,{type:'error'},{default:()=> '拒绝'}) },
  { title:'运行中',render:(row:Rule) => h(NTag,{type:row.runtime?'success':'warning'},{default:()=>row.runtime?'生效':'未生效'}) },
  { title:'永久配置',render:(row:Rule) => h(NTag,{type:row.permanent?'success':'warning'},{default:()=>row.permanent?'已保存':'未保存'}) },
  { title:'操作',render:(row:Rule) => h('div',{style:'display:flex;gap:8px'},[h(NButton,{size:'small',onClick:()=>{editing.value=row;port.value=row.port;protocol.value=row.protocol;showAdd.value=true}},{default:()=> '编辑'}),h(NButton,{size:'small',type:'error',secondary:true,onClick:()=>remove(row)},{default:()=> '移除'})]) }
]);
refresh();
</script>

<template>
  <div class="flex-col gap-16px">
    <NAlert v-if="pending" type="warning">永久策略已保存，但尚未在运行配置生效。请检查 firewalld 状态并手动重载。</NAlert>
    <div class="policy-layout">
      <aside v-if="!sidebarCollapsed" class="policy-sidebar"><strong>出站策略</strong><div class="active-group">全部规则 <NTag size="small">{{ rules.length }}</NTag></div></aside>
      <NCard class="policy-content" title="出站拒绝规则">
      <template #header-extra><NSpace align="center" wrap><NButton @click="sidebarCollapsed = !sidebarCollapsed">{{ sidebarCollapsed ? '显示侧栏' : '收起侧栏' }}</NButton><NInput v-model:value="search" clearable placeholder="搜索端口" style="width: 180px" /><NPopover trigger="click" placement="bottom-end"><template #trigger><NButton text type="primary">规则说明</NButton></template><div style="max-width: 320px; line-height: 1.7">本页面只拒绝宿主机访问指定目标端口；其他策略仍可能阻止出站，Docker bridge 流量不一定受此规则控制。<br />添加或编辑会重载 firewalld，未保存的临时规则会丢失。</div></NPopover><NButton @click="refresh">刷新</NButton><NButton type="primary" @click="editing = null; port = ''; protocol = 'tcp'; showAdd = true">新增拒绝</NButton></NSpace></template>
      <NDataTable :columns="columns" :data="visibleRules" :loading="loading" />
      </NCard>
    </div>
    <NModal v-model:show="showAdd" preset="card" :title="editing ? '编辑出站拒绝' : '新增出站拒绝'" style="width: min(560px, 95vw)">
      <NForm label-placement="top">
        <NFormItem label="协议"><NSelect v-model:value="protocol" :options="[{label:'TCP',value:'tcp'},{label:'UDP',value:'udp'}]" /></NFormItem>
        <NFormItem label="目标端口或范围"><NInput v-model:value="port" placeholder="例如 25 或 8000-8010" /></NFormItem>
      </NForm>
      <template #footer><NSpace justify="end"><NButton @click="showAdd = false">取消</NButton><NButton type="primary" @click="add">保存并重载</NButton></NSpace></template>
    </NModal>
  </div>
</template>

<style scoped>
.policy-layout { display: flex; min-height: 70vh; }
.policy-sidebar { width: 240px; flex: 0 0 240px; padding: 20px 16px; border-right: 1px solid #e5e7eb; }
.active-group { margin-top: 20px; padding: 10px; border-radius: 5px; color: #6366f1; background: rgba(99, 102, 241, .12); }
.policy-content { flex: 1; min-width: 0; }
@media (max-width: 700px) { .policy-layout { flex-direction: column; } .policy-sidebar { width: 100%; flex-basis: auto; } }
</style>
