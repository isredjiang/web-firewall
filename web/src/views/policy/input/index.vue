<script setup lang="tsx">
import { computed, h, ref } from 'vue';
import { NButton, NSpace, NTag } from 'naive-ui';
import { requestV1 } from '@/service/request';

interface Port { zone: string; port: string; protocol: string; runtime: boolean; permanent: boolean; group: string; description: string; action: 'allow' | 'reject' }
interface Zones { zones: string[]; default: string }
interface Ports { ports: Port[] }
interface Groups { groups: string[] }

const loading = ref(false);
const zones = ref<string[]>([]);
const zone = ref('');
const ports = ref<Port[]>([]);
const groups = ref<string[]>([]);
const groupName = ref('');
const addPorts = ref('');
const protocol = ref('tcp');
const action = ref('allow');
const groupForNew = ref('');
const description = ref('');
const showAdd = ref(false);
const editing = ref<Port | null>(null);
const editingDescription = ref('');
const editingPort = ref('');
const editingProtocol = ref('tcp');
const editingAction = ref('allow');
const editingGroup = ref('');
const dragged = ref<Port | null>(null);
const expanded = ref<string[]>(['__ungrouped__']);
const zoneOptions = computed(() => zones.value.map(value => ({ label: value, value })));
const groupOptions = computed(() => [{ label: '未分组', value: '' }, ...groups.value.map(value => ({ label: value, value }))]);
const displayedGroups = computed(() => [{ id: '__ungrouped__', name: '', label: '未分组' }, ...groups.value.map(name => ({ id: `group:${name}`, name, label: name }))]);
function groupPorts(name: string) { return ports.value.filter(p => (p.group || '') === name).slice().sort((a, b) => Number(a.port.split('-')[0]) - Number(b.port.split('-')[0]) || a.port.localeCompare(b.port) || a.protocol.localeCompare(b.protocol)); }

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
function deleteGroup(name: string) {
  window.$dialog?.warning({ title: '删除分组', content: `删除“${name}”后，其中端口变为未分组，防火墙规则不会删除。`, positiveText: '删除分组', negativeText: '取消', onPositiveClick: async () => {
    const { error } = await requestV1({ url: '/firewalld/groups/delete', method: 'POST', data: { name } });
    if (!error) { await Promise.all([loadGroups(), loadPorts()]); }
  } });
}
function rowProps(row: Port) {
  return { draggable: true, onDragstart: (event: DragEvent) => { dragged.value = row; event.dataTransfer?.setData('text/plain', `${row.port}/${row.protocol}`); }, onDragend: () => { dragged.value = null; } };
}
async function dropOnGroup(name: string) {
  const row = dragged.value;
  dragged.value = null;
  if (row && (row.group || '') !== name) await assign(row, name);
}
async function saveEdit() {
  const row = editing.value;
  if (!row) return;
  const port = editingPort.value.trim();
  if (!port || /[,，\s]/.test(port)) { window.$message?.warning('编辑时请填写一个端口或端口范围'); return; }
  const item = { zone: row.zone, port, protocol: editingProtocol.value, action: editingAction.value };
  const { error } = await requestV1({ url:'/firewalld/ports/edit', method:'POST', data:{ ...item, oldPort:row.port, oldProtocol:row.protocol, oldAction:row.action } });
  if (error) { await loadPorts(); return; }
  const group = await requestV1({ url:'/firewalld/groups/assign',method:'POST',data:{...item,group:editingGroup.value} });
  const desc = await requestV1({ url:'/firewalld/ports/description',method:'POST',data:{...item,description:editingDescription.value} });
  if (group.error || desc.error) window.$message?.error('规则已修改，但分组或备注保存失败，请刷新检查');
  else window.$message?.success('规则已修改并重载');
  editing.value = null; await loadPorts();
}
async function assign(row: Port, group: string) {
  const { error } = await requestV1({ url: '/firewalld/groups/assign', method: 'POST', data: { zone: row.zone, port: row.port, protocol: row.protocol, action:row.action, group } });
  if (!error) await loadPorts();
}
async function add() {
  const values = [...new Set(addPorts.value.split(/[,，\s]+/).map(v => v.trim()).filter(Boolean))];
  if (!values.length || !zone.value) { window.$message?.warning('请输入端口'); return; }
  for (const port of values) {
    const item = { zone: zone.value, port, protocol: protocol.value, action:action.value };
    const { error } = await requestV1({ url: '/firewalld/ports', method: 'POST', data: item });
    if (error) { window.$message?.error(`添加 ${port} 失败，已停止；之前添加的端口已保留`); await loadPorts(); return; }
    if (groupForNew.value) {
      const result = await requestV1({ url: '/firewalld/groups/assign', method: 'POST', data: { ...item, group: groupForNew.value } });
      if (result.error) { window.$message?.error(`端口 ${port} 已添加，但分组失败`); await loadPorts(); return; }
    }
    if (description.value) {
      const result = await requestV1({ url: '/firewalld/ports/description', method: 'POST', data: { ...item, description: description.value } });
      if (result.error) { window.$message?.error(`端口 ${port} 已添加，但备注保存失败`); await loadPorts(); return; }
    }
  }
  addPorts.value = ''; description.value = ''; showAdd.value = false; await loadPorts(); window.$message?.success('端口已添加');
}
function remove(row: Port) {
  window.$dialog?.warning({ title: '删除规则', content: `确定从 ${row.zone} 区域移除 ${row.port}/${row.protocol} 的${row.action === 'reject' ? '阻止' : '允许'}规则？请确认不会影响远程连接。`, positiveText: '移除', negativeText: '取消', onPositiveClick: async () => {
    const { error } = await requestV1({ url: '/firewalld/ports/delete', method: 'POST', data: { zone: row.zone, port: row.port, protocol: row.protocol, action:row.action } });
    if (!error) { await loadPorts(); window.$message?.success('端口已移除'); }
  } });
}
const columns = computed<any>(() => [
  { title: '端口', key: 'port', width: 160 },
  { title: '协议', key: 'protocol', width: 90 },
  { title: '动作', key:'action', render:(row:Port) => h(NTag,{type:row.action==='reject'?'error':'success'},{default:()=>row.action==='reject'?'阻止':'允许'}) },
  { title: '备注', key: 'description', minWidth: 180, render: (row: Port) => row.description || '—' },
  { title: '运行配置', key: 'runtime', render: (row: Port) => h(NTag, { type: row.runtime ? 'success' : 'warning' }, { default: () => row.runtime ? '已加载' : '未加载' }) },
  { title: '永久配置', key: 'permanent', render: (row: Port) => h(NTag, { type: row.permanent ? 'success' : 'warning' }, { default: () => row.permanent ? '已保存' : '未保存' }) },
  { title: '操作', key: 'operations', render: (row: Port) => h(NSpace, null, { default: () => [h(NButton, { size: 'small', onClick: () => { editing.value = row; editingPort.value = row.port; editingProtocol.value = row.protocol; editingAction.value = row.action || 'allow'; editingGroup.value = row.group || ''; editingDescription.value = row.description || ''; } }, { default: () => '编辑' }), h(NButton, { size: 'small', type: 'error', secondary: true, onClick: () => remove(row) }, { default: () => '移除' })] }) }
]);
initialize();
</script>

<template>
  <div class="flex-col gap-16px">
    <NAlert type="info" title="宿主机 firewalld 入站端口">
      此页面管理选定区域的直接允许端口和简单阻止端口；其他富规则、服务和 Docker 规则不会显示或更改。阻止通常针对新连接，既有连接可能继续。分组仅用于整理。
    </NAlert>
    <NAlert type="warning" title="原有防火墙规则仍可能生效">
      添加端口后会自动重载 firewalld，未保存的临时规则会丢失。其他规则仍可能阻止连接。
    </NAlert>
    <NCard title="区域与分组">
      <NSpace align="center" wrap>
        <span>区域</span><NSelect v-model:value="zone" :options="zoneOptions" style="width: 160px" @update:value="loadPorts" />
        <NInput v-model:value="groupName" placeholder="新分组名称" style="width: 180px" @keyup.enter="createGroup" />
        <NButton @click="createGroup">创建分组</NButton>
        <NButton @click="initialize">刷新</NButton>
        <NButton type="primary" @click="showAdd = true">新增端口</NButton>
      </NSpace>
    </NCard>
    <NCard title="入站端口">
      <p>拖动端口行到分组标题可移动分组；分组仅用于整理。</p>
      <NCollapse v-model:expanded-names="expanded">
        <NCollapseItem v-for="group in displayedGroups" :key="group.id" :name="group.id">
          <template #header>
            <div class="group-heading" @dragover.prevent @drop.prevent="dropOnGroup(group.name)">
              {{ group.label }} <NTag size="small">{{ groupPorts(group.name).length }}</NTag>
            </div>
          </template>
          <template v-if="group.name" #header-extra><NButton size="tiny" @click.stop="deleteGroup(group.name)">删除分组</NButton></template>
          <div @dragover.prevent @drop.prevent="dropOnGroup(group.name)">
            <NDataTable :columns="columns" :data="groupPorts(group.name)" :loading="loading" :row-props="rowProps" />
          </div>
        </NCollapseItem>
      </NCollapse>
    </NCard>
    <NModal v-model:show="showAdd" preset="card" title="新增入站端口" style="width: min(560px, 95vw)">
      <NForm label-placement="top">
        <NFormItem label="协议"><NSelect v-model:value="protocol" :options="[{label:'TCP',value:'tcp'},{label:'UDP',value:'udp'}]" /></NFormItem>
        <NFormItem label="端口"><NInput v-model:value="addPorts" placeholder="例如 80,443,8080-8200" /></NFormItem>
        <NFormItem label="动作"><NSelect v-model:value="action" :options="[{label:'允许',value:'allow'},{label:'阻止',value:'reject'}]" /></NFormItem>
        <NFormItem label="分组"><NSelect v-model:value="groupForNew" :options="groupOptions" /></NFormItem>
        <NFormItem label="备注"><NInput v-model:value="description" type="textarea" maxlength="500" show-count /></NFormItem>
      </NForm>
      <template #footer><NSpace justify="end"><NButton @click="showAdd = false">取消</NButton><NButton type="primary" @click="add">添加并保存</NButton></NSpace></template>
    </NModal>
    <NModal :show="!!editing" preset="card" title="编辑入站规则" style="width: min(560px, 95vw)" @update:show="value => { if (!value) editing = null; }">
      <NAlert type="warning">保存时会替换旧规则并重载 firewalld。修改 SSH 或面板端口可能导致连接中断。</NAlert>
      <NForm label-placement="top">
        <NFormItem label="协议"><NSelect v-model:value="editingProtocol" :options="[{label:'TCP',value:'tcp'},{label:'UDP',value:'udp'}]" /></NFormItem>
        <NFormItem label="端口"><NInput v-model:value="editingPort" /></NFormItem>
        <NFormItem label="动作"><NSelect v-model:value="editingAction" :options="[{label:'允许',value:'allow'},{label:'阻止',value:'reject'}]" /></NFormItem>
        <NFormItem label="分组"><NSelect v-model:value="editingGroup" :options="groupOptions" /></NFormItem>
        <NFormItem label="备注"><NInput v-model:value="editingDescription" type="textarea" maxlength="500" show-count /></NFormItem>
      </NForm>
      <template #footer><NSpace justify="end"><NButton @click="editing = null">取消</NButton><NButton type="primary" @click="saveEdit">保存并重载</NButton></NSpace></template>
    </NModal>
  </div>
</template>

<style scoped>
.group-heading { min-width: 240px; padding: 6px; }
</style>
