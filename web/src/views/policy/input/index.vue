<script setup lang="tsx">
import { computed, h, ref } from 'vue';
import { NButton, NSpace, NSwitch, NTag } from 'naive-ui';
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
const selectedGroup = ref('__all__');
const search = ref('');
const sidebarCollapsed = ref(false);
const switching = ref<Record<string, boolean>>({});
const zoneOptions = computed(() => zones.value.map(value => ({ label: value, value })));
const groupOptions = computed(() => [{ label: '未分组', value: '' }, ...groups.value.map(value => ({ label: value, value }))]);
const displayedGroups = computed(() => [{ id: '__ungrouped__', name: '', label: '未分组' }, ...groups.value.map(name => ({ id: `group:${name}`, name, label: name }))]);
function groupPorts(name: string) { return ports.value.filter(p => (p.group || '') === name); }
const visiblePorts = computed(() => {
  const query = search.value.trim().toLowerCase();
  return ports.value.filter(p => (selectedGroup.value === '__all__' || (p.group || '') === selectedGroup.value) && (!query || p.port.toLowerCase().includes(query) || (p.description || '').toLowerCase().includes(query))).slice().sort((a, b) => Number(a.port.split('-')[0]) - Number(b.port.split('-')[0]) || a.port.localeCompare(b.port) || a.protocol.localeCompare(b.protocol));
});
const selectedTitle = computed(() => selectedGroup.value === '__all__' ? '全部规则' : selectedGroup.value || '未分组');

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
    if (!error) { if (selectedGroup.value === name) selectedGroup.value = '__all__'; await Promise.all([loadGroups(), loadPorts()]); }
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
function confirmEdit() {
  const row = editing.value;
  if (!row) return;
  const port = editingPort.value.trim();
  const changesRule = port !== row.port || editingProtocol.value !== row.protocol || editingAction.value !== row.action;
  const touchesManagement = (row.protocol === 'tcp' && (includesPort(row.port, 22) || includesPort(row.port, 8000))) ||
    (editingProtocol.value === 'tcp' && (includesPort(port, 22) || includesPort(port, 8000)));
  if (changesRule && touchesManagement) {
    window.$dialog?.warning({ title: '确认修改规则', content: '规则可能涉及 SSH 或面板端口，修改后可能断开连接。保存后会重载 firewalld。', positiveText: '确认保存', negativeText: '取消', onPositiveClick: saveEdit });
    return;
  }
  void saveEdit();
}
async function assign(row: Port, group: string) {
  const { error } = await requestV1({ url: '/firewalld/groups/assign', method: 'POST', data: { zone: row.zone, port: row.port, protocol: row.protocol, action:row.action, group } });
  if (!error) await loadPorts();
}
function ruleId(row: Port) { return `${row.zone}/${row.protocol}/${row.port}`; }
function includesPort(range: string, target: number) {
  const [start, end] = range.split('-').map(Number);
  return Number.isInteger(start) && target >= start && target <= (end ?? start);
}
async function applyAction(row: Port, nextAction: 'allow' | 'reject') {
  const id = ruleId(row);
  if (switching.value[id] || nextAction === row.action) return;
  switching.value = { ...switching.value, [id]: true };
  try {
    const { error } = await requestV1({ url: '/firewalld/ports/edit', method: 'POST', data: {
      zone: row.zone, oldPort: row.port, oldProtocol: row.protocol, oldAction: row.action,
      port: row.port, protocol: row.protocol, action: nextAction
    } });
    if (error) window.$message?.error('切换未完成或重载未确认，请检查规则状态');
    else window.$message?.success(`已切换为${nextAction === 'allow' ? '允许' : '拒绝'}`);
    await loadPorts();
  } finally {
    const next = { ...switching.value }; delete next[id]; switching.value = next;
  }
}
function toggleAction(row: Port, enabled: boolean) {
  const nextAction = enabled ? 'allow' : 'reject';
  if (nextAction === 'reject' && row.protocol === 'tcp' && (includesPort(row.port, 22) || includesPort(row.port, 8000))) {
    window.$dialog?.warning({ title: '确认拒绝连接', content: `端口 ${row.port} 可能包含 SSH 或面板端口，切换后可能断开连接。规则保存后会重载 firewalld。`, positiveText: '确认拒绝', negativeText: '取消', onPositiveClick: () => applyAction(row, nextAction) });
    return;
  }
  void applyAction(row, nextAction);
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
function confirmAdd() {
  const values = addPorts.value.split(/[,，\s]+/).map(value => value.trim()).filter(Boolean);
  const touchesManagement = protocol.value === 'tcp' && action.value === 'reject' && values.some(value => includesPort(value, 22) || includesPort(value, 8000));
  if (touchesManagement) {
    window.$dialog?.warning({ title: '确认添加拒绝规则', content: '所选端口可能包含 SSH 或面板端口，添加后可能断开连接。规则保存后会重载 firewalld。', positiveText: '确认添加', negativeText: '取消', onPositiveClick: add });
    return;
  }
  void add();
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
  { title: '动作', key:'action', render:(row:Port) => h(NSwitch, { value: row.action !== 'reject', loading: Boolean(switching.value[ruleId(row)]), disabled: Object.values(switching.value).some(Boolean), 'aria-label': `${row.port}/${row.protocol} 的允许或拒绝状态`, 'onUpdate:value': (value:boolean) => toggleAction(row,value) }, { checked: () => '允许', unchecked: () => '拒绝' }) },
  { title: '备注', key: 'description', minWidth: 180, render: (row: Port) => row.description || '—' },
  { title: '运行配置', key: 'runtime', render: (row: Port) => h(NTag, { type: row.runtime ? 'success' : 'warning' }, { default: () => row.runtime ? '已加载' : '未加载' }) },
  { title: '永久配置', key: 'permanent', render: (row: Port) => h(NTag, { type: row.permanent ? 'success' : 'warning' }, { default: () => row.permanent ? '已保存' : '未保存' }) },
  { title: '操作', key: 'operations', render: (row: Port) => h(NSpace, null, { default: () => [h(NButton, { size: 'small', onClick: () => { editing.value = row; editingPort.value = row.port; editingProtocol.value = row.protocol; editingAction.value = row.action || 'allow'; editingGroup.value = row.group || ''; editingDescription.value = row.description || ''; } }, { default: () => '编辑' }), h(NButton, { size: 'small', type: 'error', secondary: true, onClick: () => remove(row) }, { default: () => '移除' })] }) }
]);
initialize();
</script>

<template>
  <div class="flex-col gap-16px">
    <div class="policy-layout">
      <aside v-if="!sidebarCollapsed" class="policy-sidebar">
        <div class="sidebar-title">入站策略</div>
        <div class="zone-select"><span>区域</span><NSelect v-model:value="zone" :options="zoneOptions" @update:value="loadPorts" /></div>
        <button class="group-item" :class="{ active: selectedGroup === '__all__' }" @click="selectedGroup = '__all__'">全部规则 <span>{{ ports.length }}</span></button>
        <button v-for="group in displayedGroups" :key="group.id" class="group-item" :class="{ active: selectedGroup === group.name }" @click="selectedGroup = group.name" @dragover.prevent @drop.prevent="dropOnGroup(group.name)">
          <span class="group-name">{{ group.label }}</span><span>{{ groupPorts(group.name).length }}</span>
        </button>
        <div class="create-group"><NInput v-model:value="groupName" placeholder="新分组名称" @keyup.enter="createGroup" /><NButton @click="createGroup">创建</NButton></div>
      </aside>
      <main class="policy-content">
        <div class="content-header">
          <NSpace align="center"><NButton @click="sidebarCollapsed = !sidebarCollapsed">{{ sidebarCollapsed ? '显示分组' : '收起分组' }}</NButton><strong>{{ selectedTitle }}</strong><NButton v-if="selectedGroup !== '__all__' && selectedGroup !== ''" size="small" @click="deleteGroup(selectedGroup)">删除分组</NButton></NSpace>
          <NSpace align="center" wrap>
            <NInput v-model:value="search" clearable placeholder="搜索端口或备注" style="width: 200px" />
            <NPopover trigger="click" placement="bottom-end"><template #trigger><NButton text type="primary">规则说明</NButton></template><div class="rule-help">管理当前区域的直接允许端口和简单拒绝规则。其他服务、富规则及 Docker 规则可能影响结果；拒绝通常只针对新连接。<br />新增、编辑或切换动作后会重载 firewalld，未保存的临时规则会丢失。拖动规则到左侧分组可移动分组。</div></NPopover>
            <NButton @click="initialize">刷新</NButton><NButton type="primary" @click="groupForNew = selectedGroup === '__all__' ? '' : selectedGroup; showAdd = true">新增端口</NButton>
          </NSpace>
        </div>
        <NDataTable :columns="columns" :data="visiblePorts" :loading="loading" :row-props="rowProps" :scroll-x="900" />
      </main>
    </div>
    <NModal v-model:show="showAdd" preset="card" title="新增入站端口" style="width: min(560px, 95vw)">
      <NForm label-placement="top">
        <NFormItem label="协议"><NSelect v-model:value="protocol" :options="[{label:'TCP',value:'tcp'},{label:'UDP',value:'udp'}]" /></NFormItem>
        <NFormItem label="端口"><NInput v-model:value="addPorts" placeholder="例如 80,443,8080-8200" /></NFormItem>
        <NFormItem label="动作"><NRadioGroup v-model:value="action"><NSpace><NRadio value="allow">允许</NRadio><NRadio value="reject">拒绝</NRadio></NSpace></NRadioGroup></NFormItem>
        <NFormItem label="分组"><NSelect v-model:value="groupForNew" :options="groupOptions" /></NFormItem>
        <NFormItem label="备注"><NInput v-model:value="description" type="textarea" maxlength="500" show-count /></NFormItem>
      </NForm>
      <template #footer><NSpace justify="end"><NButton @click="showAdd = false">取消</NButton><NButton type="primary" @click="confirmAdd">添加并保存</NButton></NSpace></template>
    </NModal>
    <NModal :show="!!editing" preset="card" title="编辑入站规则" style="width: min(560px, 95vw)" @update:show="value => { if (!value) editing = null; }">
      <NForm label-placement="top">
        <NFormItem label="协议"><NSelect v-model:value="editingProtocol" :options="[{label:'TCP',value:'tcp'},{label:'UDP',value:'udp'}]" /></NFormItem>
        <NFormItem label="端口"><NInput v-model:value="editingPort" /></NFormItem>
        <NFormItem label="动作"><NRadioGroup v-model:value="editingAction"><NSpace><NRadio value="allow">允许</NRadio><NRadio value="reject">拒绝</NRadio></NSpace></NRadioGroup></NFormItem>
        <NFormItem label="分组"><NSelect v-model:value="editingGroup" :options="groupOptions" /></NFormItem>
        <NFormItem label="备注"><NInput v-model:value="editingDescription" type="textarea" maxlength="500" show-count /></NFormItem>
      </NForm>
      <template #footer><NSpace justify="end"><NButton @click="editing = null">取消</NButton><NButton type="primary" @click="confirmEdit">保存并重载</NButton></NSpace></template>
    </NModal>
  </div>
</template>

<style scoped>
.policy-layout { display: flex; min-height: 70vh; background: var(--card-color, #fff); }
.policy-sidebar { width: 240px; flex: 0 0 240px; padding: 16px; border-right: 1px solid #e5e7eb; }
.sidebar-title { font-weight: 600; margin-bottom: 20px; }
.zone-select { display: flex; align-items: center; gap: 10px; margin-bottom: 18px; }
.zone-select > span { white-space: nowrap; }
.group-item { display: flex; align-items: center; gap: 8px; width: 100%; border: 0; border-radius: 5px; background: transparent; color: inherit; text-align: left; padding: 11px 10px; cursor: pointer; }
.group-item.active { background: rgba(99, 102, 241, .12); color: #6366f1; }
.group-name { overflow-wrap: anywhere; }
.create-group { display: flex; gap: 6px; margin-top: 16px; }
.policy-content { flex: 1; min-width: 0; padding: 16px; }
.content-header { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 16px; }
@media (max-width: 700px) { .policy-layout { flex-direction: column; } .policy-sidebar { width: 100%; flex-basis: auto; border-right: 0; border-bottom: 1px solid #e5e7eb; } }
.rule-help { max-width: 320px; line-height: 1.7; }
</style>
