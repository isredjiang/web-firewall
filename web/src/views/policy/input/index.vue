<script setup lang="tsx">
import { computed, h, ref } from 'vue';
import { NButton, NSelect, NTag } from 'naive-ui';
import { requestV1 } from '@/service/request';

interface Port { zone: string; port: string; protocol: string; runtime: boolean; permanent: boolean; group: string }
interface Zones { zones: string[]; default: string }
interface Ports { ports: Port[] }
interface Groups { groups: string[] }

const loading = ref(false);
const zones = ref<string[]>([]);
const zone = ref('');
const ports = ref<Port[]>([]);
const groups = ref<string[]>([]);
const filter = ref('all');
const groupName = ref('');
const addPorts = ref('');
const protocol = ref('tcp');
const groupForNew = ref('');
const zoneOptions = computed(() => zones.value.map(value => ({ label: value, value })));
const groupOptions = computed(() => [{ label: '未分组', value: '' }, ...groups.value.map(value => ({ label: value, value }))]);
const filterOptions = computed(() => [{ label: '全部分组', value: 'all' }, { label: '未分组', value: 'ungrouped' }, ...groups.value.map(value => ({ label: value, value: `group:${value}` }))]);
const filtered = computed(() => ports.value.filter(p => filter.value === 'all' || (filter.value === 'ungrouped' ? !p.group : p.group === filter.value.slice(6))));

async function loadGroups() {
  const { data, error } = await requestV1<Groups>({ url: '/firewalld/groups', method: 'GET' });
  if (!error && data) groups.value = data.groups || [];
}
async function loadPorts() {
  if (!zone.value) return;
  loading.value = true;
  const { data, error } = await requestV1<Ports>({ url: '/firewalld/ports', method: 'GET', params: { zone: zone.value } });
  loading.value = false;
  if (!error && data) ports.value = data.ports || [];
}
async function initialize() {
  loading.value = true;
  const { data, error } = await requestV1<Zones>({ url: '/firewalld/zones', method: 'GET' });
  loading.value = false;
  if (error || !data) { window.$message?.error('无法连接宿主机 firewalld，请确认服务正在运行且 D-Bus 已挂载'); return; }
  zones.value = data.zones || [];
  zone.value = data.default || zones.value[0] || '';
  await Promise.all([loadGroups(), loadPorts()]);
}
async function createGroup() {
  const name = groupName.value.trim();
  if (!name) { window.$message?.warning('请输入分组名称'); return; }
  const { error } = await requestV1({ url: '/firewalld/groups', method: 'POST', data: { name } });
  if (!error) { groupName.value = ''; await loadGroups(); window.$message?.success('分组已创建'); }
}
function deleteGroup() {
  if (!filter.value.startsWith('group:')) { window.$message?.warning('请先筛选需要删除的分组'); return; }
  const name = filter.value.slice(6);
  window.$dialog?.warning({ title: '删除分组', content: `删除“${name}”后，其中端口变为未分组，防火墙规则不会删除。`, positiveText: '删除分组', negativeText: '取消', onPositiveClick: async () => {
    const { error } = await requestV1({ url: '/firewalld/groups/delete', method: 'POST', data: { name } });
    if (!error) { filter.value = 'all'; await Promise.all([loadGroups(), loadPorts()]); }
  } });
}
async function assign(row: Port, group: string) {
  const { error } = await requestV1({ url: '/firewalld/groups/assign', method: 'POST', data: { zone: row.zone, port: row.port, protocol: row.protocol, group } });
  if (!error) await loadPorts();
}
async function add() {
  const values = [...new Set(addPorts.value.split(/[,，\s]+/).map(v => v.trim()).filter(Boolean))];
  if (!values.length || !zone.value) { window.$message?.warning('请输入端口'); return; }
  for (const port of values) {
    const item = { zone: zone.value, port, protocol: protocol.value };
    const { error } = await requestV1({ url: '/firewalld/ports', method: 'POST', data: item });
    if (error) { window.$message?.error(`添加 ${port} 失败，已停止；之前添加的端口已保留`); await loadPorts(); return; }
    if (groupForNew.value) {
      const result = await requestV1({ url: '/firewalld/groups/assign', method: 'POST', data: { ...item, group: groupForNew.value } });
      if (result.error) { window.$message?.error(`端口 ${port} 已添加，但分组失败`); await loadPorts(); return; }
    }
  }
  addPorts.value = ''; await loadPorts(); window.$message?.success('端口已添加');
}
function remove(row: Port) {
  window.$dialog?.warning({ title: '关闭端口', content: `确定从 ${row.zone} 区域的运行和永久配置中移除 ${row.port}/${row.protocol}？请确保不会中断远程连接。`, positiveText: '移除', negativeText: '取消', onPositiveClick: async () => {
    const { error } = await requestV1({ url: '/firewalld/ports/delete', method: 'POST', data: { zone: row.zone, port: row.port, protocol: row.protocol } });
    if (!error) { await loadPorts(); window.$message?.success('端口已移除'); }
  } });
}
const columns = computed<any>(() => [
  { title: '端口', key: 'port', width: 160 },
  { title: '协议', key: 'protocol', width: 90 },
  { title: '运行状态', key: 'runtime', render: (row: Port) => h(NTag, { type: row.runtime ? 'success' : 'warning' }, { default: () => row.runtime ? '已放行' : '未放行' }) },
  { title: '永久配置', key: 'permanent', render: (row: Port) => h(NTag, { type: row.permanent ? 'success' : 'warning' }, { default: () => row.permanent ? '已保存' : '未保存' }) },
  { title: '分组', key: 'group', minWidth: 180, render: (row: Port) => h(NSelect, { value: row.group || '', options: groupOptions.value, onUpdateValue: (value: string) => assign(row, value) }) },
  { title: '操作', key: 'action', render: (row: Port) => h(NButton, { size: 'small', type: 'error', secondary: true, onClick: () => remove(row) }, { default: () => '移除' }) }
]);
initialize();
</script>

<template>
  <div class="flex-col gap-16px">
    <NAlert type="info" title="宿主机 firewalld 入站端口">
      此页面只管理选定区域的直接端口；服务、富规则和 Docker 规则不会显示或更改。分组仅用于整理，不改变防火墙规则。
    </NAlert>
    <NAlert type="warning" title="原有防火墙规则仍可能生效">
      本版本不会删除旧 Web Firewall 或其他工具创建的规则；即使此处显示已放行，其他规则仍可能阻止连接。
    </NAlert>
    <NCard title="区域与分组">
      <NSpace align="center" wrap>
        <span>区域</span><NSelect v-model:value="zone" :options="zoneOptions" style="width: 160px" @update:value="loadPorts" />
        <span>筛选</span><NSelect v-model:value="filter" :options="filterOptions" style="width: 160px" />
        <NInput v-model:value="groupName" placeholder="新分组名称" style="width: 180px" @keyup.enter="createGroup" />
        <NButton @click="createGroup">创建分组</NButton><NButton @click="deleteGroup">删除所选分组</NButton>
        <NButton @click="initialize">刷新</NButton>
      </NSpace>
    </NCard>
    <NCard title="添加入站端口">
      <NSpace align="center" wrap>
        <NInput v-model:value="addPorts" placeholder="例如 80,443,8080-8200" style="width: 260px" />
        <NSelect v-model:value="protocol" :options="[{label:'TCP',value:'tcp'},{label:'UDP',value:'udp'}]" style="width: 100px" />
        <NSelect v-model:value="groupForNew" :options="groupOptions" style="width: 160px" />
        <NButton type="primary" @click="add">添加并保存</NButton>
      </NSpace>
    </NCard>
    <NCard title="入站端口">
      <NDataTable :columns="columns" :data="filtered" :loading="loading" :pagination="{ pageSize: 20 }" />
    </NCard>
  </div>
</template>
