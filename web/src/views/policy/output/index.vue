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
    <NAlert type="info" title="宿主机出站策略">
      本页面拒绝宿主机访问指定的目标端口，未匹配时本策略继续交给其他 firewalld 策略处理；其他策略仍可能阻止出站。Docker bridge 容器流量通常走转发链，不一定受此规则控制。
    </NAlert>
    <NAlert type="warning" title="添加后自动重载 firewalld">
      重载会丢失未保存的 firewalld 临时规则。请先确认现有连接和临时规则；面板不会清空 Docker 或其他工具的规则表。
    </NAlert>
    <NAlert v-if="pending" type="warning">永久策略已保存，但尚未在运行配置生效。请检查 firewalld 状态并手动重载。</NAlert>
    <NCard title="出站拒绝规则">
      <template #header-extra><NSpace><NButton @click="refresh">刷新</NButton><NButton type="primary" @click="editing = null; port = ''; protocol = 'tcp'; showAdd = true">新增拒绝</NButton></NSpace></template>
      <NDataTable :columns="columns" :data="rules" :loading="loading" />
    </NCard>
    <NModal v-model:show="showAdd" preset="card" :title="editing ? '编辑出站拒绝' : '新增出站拒绝'" style="width: min(560px, 95vw)">
      <NForm label-placement="top">
        <NFormItem label="协议"><NSelect v-model:value="protocol" :options="[{label:'TCP',value:'tcp'},{label:'UDP',value:'udp'}]" /></NFormItem>
        <NFormItem label="目标端口或范围"><NInput v-model:value="port" placeholder="例如 25 或 8000-8010" /></NFormItem>
      </NForm>
      <template #footer><NSpace justify="end"><NButton @click="showAdd = false">取消</NButton><NButton type="primary" @click="add">保存并重载</NButton></NSpace></template>
    </NModal>
  </div>
</template>
