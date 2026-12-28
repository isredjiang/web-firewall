// Package firewalld manages only explicit zone ports through the host daemon.
package firewalld

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Port identifies a firewalld zone port (not a service, rich rule or Docker rule).
type Port struct {
	Zone        string `json:"zone"`
	Port        string `json:"port"`
	Protocol    string `json:"protocol"`
	Runtime     bool   `json:"runtime"`
	Permanent   bool   `json:"permanent"`
	Group       string `json:"group"`
	Description string `json:"description"`
	Action      string `json:"action"`
}

type Backend interface {
	Zones(context.Context) ([]string, string, error)
	Ports(context.Context, string, bool) ([]Port, error)
	Change(context.Context, Port, bool, bool) error
	RichRules(context.Context, string, bool) ([]string, error)
	ChangeRich(context.Context, string, string, bool, bool) error
}

type Manager struct {
	backend Backend
	groups  *Groups
	mu      sync.Mutex
}

func NewManager(backend Backend, groups *Groups) *Manager {
	return &Manager{backend: backend, groups: groups}
}

func (m *Manager) Zones(ctx context.Context) ([]string, string, error) { return m.backend.Zones(ctx) }

func validPort(p Port) error {
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`).MatchString(p.Zone) {
		return fmt.Errorf("无效区域")
	}
	if p.Protocol != "tcp" && p.Protocol != "udp" {
		return fmt.Errorf("协议必须为 tcp 或 udp")
	}
	parts := strings.Split(p.Port, "-")
	if len(parts) > 2 {
		return fmt.Errorf("无效端口")
	}
	for _, part := range parts {
		if !regexp.MustCompile(`^[0-9]{1,5}$`).MatchString(part) {
			return fmt.Errorf("无效端口")
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("端口必须在 1 到 65535 之间")
		}
	}
	if len(parts) == 2 {
		a, _ := strconv.Atoi(parts[0])
		b, _ := strconv.Atoi(parts[1])
		if a >= b {
			return fmt.Errorf("端口范围起点必须小于终点")
		}
	}
	return nil
}

func key(p Port) string {
	k := p.Zone + "/" + p.Protocol + "/" + p.Port
	if p.Action == "reject" {
		return k + "/reject"
	}
	return k
}

func normalizeAction(p Port) (Port, error) {
	if p.Action == "" {
		p.Action = "allow"
	}
	if p.Action != "allow" && p.Action != "reject" {
		return p, fmt.Errorf("动作必须为允许或阻止")
	}
	return p, nil
}
func richPortRule(p Port) string {
	return fmt.Sprintf(`rule port port="%s" protocol="%s" reject`, p.Port, p.Protocol)
}

var inboundRejectPattern = regexp.MustCompile(`^rule port port="([0-9]+(?:-[0-9]+)?)" protocol="(tcp|udp)" reject$`)

func (m *Manager) List(ctx context.Context, zone string) ([]Port, error) {
	if err := validPort(Port{Zone: zone, Port: "1", Protocol: "tcp"}); err != nil {
		return nil, err
	}
	runtime, err := m.backend.Ports(ctx, zone, false)
	if err != nil {
		return nil, fmt.Errorf("读取运行配置: %w", err)
	}
	permanent, err := m.backend.Ports(ctx, zone, true)
	if err != nil {
		return nil, fmt.Errorf("读取永久配置: %w", err)
	}
	all := make(map[string]Port)
	for _, p := range runtime {
		p.Zone = zone
		p.Action = "allow"
		p.Runtime = true
		all[key(p)] = p
	}
	for _, p := range permanent {
		p.Zone = zone
		p.Action = "allow"
		k := key(p)
		existing := all[k]
		if existing.Zone == "" {
			existing = p
		}
		existing.Permanent = true
		all[k] = existing
	}
	for _, permanent := range []bool{false, true} {
		rules, e := m.backend.RichRules(ctx, zone, permanent)
		if e != nil {
			return nil, fmt.Errorf("读取阻止规则: %w", e)
		}
		for _, rule := range rules {
			match := inboundRejectPattern.FindStringSubmatch(rule)
			if match == nil {
				continue
			}
			p := Port{Zone: zone, Port: match[1], Protocol: match[2], Action: "reject"}
			k := key(p)
			v := all[k]
			if v.Zone == "" {
				v = p
			}
			if permanent {
				v.Permanent = true
			} else {
				v.Runtime = true
			}
			all[k] = v
		}
	}
	assignments, err := m.groups.Assignments()
	if err != nil {
		return nil, err
	}
	descriptions, err := m.groups.Descriptions()
	if err != nil {
		return nil, err
	}
	list := make([]Port, 0, len(all))
	for k, p := range all {
		p.Group = assignments[k]
		p.Description = descriptions[k]
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool {
		a, _ := strconv.Atoi(strings.SplitN(list[i].Port, "-", 2)[0])
		b, _ := strconv.Atoi(strings.SplitN(list[j].Port, "-", 2)[0])
		if a != b {
			return a < b
		}
		if list[i].Port != list[j].Port {
			return list[i].Port < list[j].Port
		}
		if list[i].Protocol != list[j].Protocol {
			return list[i].Protocol < list[j].Protocol
		}
		return list[i].Action < list[j].Action
	})
	return list, nil
}

// Set updates only the specified port, compensating the first change if the
// second fails. No reload is used: unrelated runtime-only rules are preserved.
func (m *Manager) Set(ctx context.Context, p Port, add bool) error {
	var err error
	p, err = normalizeAction(p)
	if err != nil {
		return err
	}
	if err := validPort(p); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.setLocked(ctx, p, add)
}

func (m *Manager) setLocked(ctx context.Context, p Port, add bool) error {
	list, err := m.List(ctx, p.Zone)
	if err != nil {
		return err
	}
	var current Port
	for _, v := range list {
		if key(v) == key(p) {
			current = v
			break
		}
	}
	needRuntime := current.Runtime != add
	needPermanent := current.Permanent != add
	if !needRuntime && !needPermanent {
		return fmt.Errorf("端口已处于目标状态")
	}
	// Persistent first avoids changing the live firewall when persistence fails.
	if needPermanent {
		if err = m.change(ctx, p, true, add); err != nil {
			return fmt.Errorf("修改永久配置失败: %w", err)
		}
	}
	if needRuntime {
		if err = m.change(ctx, p, false, add); err != nil {
			if needPermanent {
				if rollback := m.change(ctx, p, true, !add); rollback != nil {
					return fmt.Errorf("修改运行配置失败: %v；永久配置回滚失败: %v，请手动检查", err, rollback)
				}
			}
			return fmt.Errorf("修改运行配置失败，永久配置已回滚: %w", err)
		}
	}
	return nil
}

func (m *Manager) change(ctx context.Context, p Port, permanent, add bool) error {
	if p.Action == "reject" {
		return m.backend.ChangeRich(ctx, p.Zone, richPortRule(p), permanent, add)
	}
	return m.backend.Change(ctx, p, permanent, add)
}

// Edit adds the replacement before removing the original and compensates on failure.
func (m *Manager) Edit(ctx context.Context, oldPort, newPort Port) error {
	var err error
	oldPort, err = normalizeAction(oldPort)
	if err != nil {
		return err
	}
	newPort, err = normalizeAction(newPort)
	if err != nil {
		return err
	}
	if err = validPort(oldPort); err != nil {
		return err
	}
	if err = validPort(newPort); err != nil {
		return err
	}
	if oldPort.Zone != newPort.Zone {
		return fmt.Errorf("不能跨区域编辑")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	list, err := m.List(ctx, oldPort.Zone)
	if err != nil {
		return err
	}
	found := false
	var oldState Port
	for _, p := range list {
		if key(p) == key(oldPort) {
			found = true
			oldState = p
		}
		if key(p) == key(newPort) && key(oldPort) != key(newPort) {
			return fmt.Errorf("目标规则已存在")
		}
	}
	if !found {
		return fmt.Errorf("原规则不存在，请刷新后重试")
	}
	if key(oldPort) == key(newPort) {
		return nil
	}
	if err = m.setLocked(ctx, newPort, true); err != nil {
		return err
	}
	if err = m.setLocked(ctx, oldPort, false); err != nil {
		if rollback := m.setLocked(ctx, newPort, false); rollback != nil {
			return fmt.Errorf("移除原规则失败: %v；回滚新规则失败: %v", err, rollback)
		}
		return fmt.Errorf("移除原规则失败，新规则已回滚: %w", err)
	}
	if err = m.groups.Move(key(oldPort), key(newPort)); err != nil {
		var permErr, runErr error
		if oldState.Permanent {
			permErr = m.change(ctx, oldPort, true, true)
		}
		if oldState.Runtime {
			runErr = m.change(ctx, oldPort, false, true)
		}
		newErr := m.setLocked(ctx, newPort, false)
		if permErr != nil || runErr != nil || newErr != nil {
			return fmt.Errorf("保存分组备注失败: %v；规则回滚失败: %v / %v / %v", err, permErr, runErr, newErr)
		}
		return fmt.Errorf("保存分组备注失败，规则已回滚: %w", err)
	}
	return nil
}

func (m *Manager) Groups() *Groups { return m.groups }

func (m *Manager) Assign(ctx context.Context, p Port, group string) error {
	var err error
	p, err = normalizeAction(p)
	if err != nil {
		return err
	}
	if err := validPort(p); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ports, err := m.List(ctx, p.Zone)
	if err != nil {
		return err
	}
	for _, v := range ports {
		if key(v) == key(p) {
			return m.groups.Assign(key(p), group)
		}
	}
	return fmt.Errorf("该区域中不存在此端口")
}

func (m *Manager) Describe(ctx context.Context, p Port, description string) error {
	var err error
	p, err = normalizeAction(p)
	if err != nil {
		return err
	}
	if err := validPort(p); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ports, err := m.List(ctx, p.Zone)
	if err != nil {
		return err
	}
	for _, v := range ports {
		if key(v) == key(p) {
			return m.groups.Describe(key(p), description)
		}
	}
	return fmt.Errorf("该区域中不存在此端口")
}
