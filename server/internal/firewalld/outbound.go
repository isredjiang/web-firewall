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

const outboundPolicyName = "web-firewall-outbound"

var outboundRulePattern = regexp.MustCompile(`^rule port port="([0-9]+(?:-[0-9]+)?)" protocol="(tcp|udp)" reject$`)

type PolicyState struct {
	Exists          bool
	Ingress, Egress []string
	Target          string
	Rules           []string
}
type PolicyBackend interface {
	ReadPolicy(context.Context, bool) (PolicyState, error)
	CreatePolicy(context.Context, []string) error
	WritePolicyRules(context.Context, bool, []string) error
}
type OutboundPort struct {
	Port      string `json:"port"`
	Protocol  string `json:"protocol"`
	Runtime   bool   `json:"runtime"`
	Permanent bool   `json:"permanent"`
}
type OutboundManager struct {
	backend PolicyBackend
	mu      sync.Mutex
}

func NewOutboundManager(backend PolicyBackend) *OutboundManager {
	return &OutboundManager{backend: backend}
}
func (m *OutboundManager) states(ctx context.Context) (PolicyState, PolicyState, error) {
	r, err := m.backend.ReadPolicy(ctx, false)
	if err != nil {
		return r, PolicyState{}, err
	}
	p, err := m.backend.ReadPolicy(ctx, true)
	if err != nil {
		return r, p, err
	}
	for _, s := range []PolicyState{r, p} {
		if s.Exists && (len(s.Ingress) != 1 || s.Ingress[0] != "HOST" || len(s.Egress) != 1 || s.Egress[0] != "ANY" || s.Target != "CONTINUE") {
			return r, p, fmt.Errorf("出站策略配置与面板预期不符，为保护现有规则已停止操作")
		}
	}
	return r, p, nil
}
func (m *OutboundManager) List(ctx context.Context) ([]OutboundPort, bool, error) {
	r, p, err := m.states(ctx)
	if err != nil {
		return nil, false, err
	}
	all := map[string]OutboundPort{}
	for i, state := range []PolicyState{r, p} {
		for _, rule := range state.Rules {
			match := outboundRulePattern.FindStringSubmatch(rule)
			if match == nil {
				continue
			}
			k := match[2] + "/" + match[1]
			v := all[k]
			v.Port = match[1]
			v.Protocol = match[2]
			if i == 0 {
				v.Runtime = true
			} else {
				v.Permanent = true
			}
			all[k] = v
		}
	}
	ports := make([]OutboundPort, 0, len(all))
	for _, p := range all {
		ports = append(ports, p)
	}
	sort.Slice(ports, func(i, j int) bool {
		a, _ := strconv.Atoi(strings.SplitN(ports[i].Port, "-", 2)[0])
		b, _ := strconv.Atoi(strings.SplitN(ports[j].Port, "-", 2)[0])
		if a != b {
			return a < b
		}
		if ports[i].Port != ports[j].Port {
			return ports[i].Port < ports[j].Port
		}
		return ports[i].Protocol < ports[j].Protocol
	})
	return ports, p.Exists && !r.Exists, nil
}
func alterRules(rules []string, rule string, add bool) ([]string, bool) {
	out := make([]string, 0, len(rules)+1)
	found := false
	for _, v := range rules {
		if v == rule {
			found = true
			if !add {
				continue
			}
		}
		out = append(out, v)
	}
	if add && !found {
		out = append(out, rule)
	}
	return out, found != add
}

// Set updates the selected policy without reloading; the API layer reloads
// after additions as configured by the administrator.
func (m *OutboundManager) Set(ctx context.Context, port, protocol string, add bool) (bool, error) {
	p := Port{Zone: "public", Port: port, Protocol: protocol}
	if err := validPort(p); err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.setLocked(ctx, port, protocol, add)
}
func (m *OutboundManager) setLocked(ctx context.Context, port, protocol string, add bool) (bool, error) {
	runtime, permanent, err := m.states(ctx)
	if err != nil {
		return false, err
	}
	rule := fmt.Sprintf(`rule port port="%s" protocol="%s" reject`, port, protocol)
	newPerm, changePerm := alterRules(permanent.Rules, rule, add)
	newRun, changeRun := alterRules(runtime.Rules, rule, add)
	if !permanent.Exists && runtime.Exists {
		return false, fmt.Errorf("出站策略仅存在于运行配置，请先手动核对")
	}
	if !permanent.Exists && !add && !runtime.Exists {
		return false, fmt.Errorf("出站规则不存在")
	}
	if !permanent.Exists && add {
		if err = m.backend.CreatePolicy(ctx, newPerm); err != nil {
			return false, err
		}
		return true, nil
	}
	if changePerm && permanent.Exists {
		if err = m.backend.WritePolicyRules(ctx, true, newPerm); err != nil {
			return false, err
		}
	}
	if runtime.Exists && changeRun {
		if err = m.backend.WritePolicyRules(ctx, false, newRun); err != nil {
			if changePerm && permanent.Exists {
				if rollback := m.backend.WritePolicyRules(ctx, true, permanent.Rules); rollback != nil {
					return false, fmt.Errorf("运行配置失败：%v；永久配置回滚失败：%v", err, rollback)
				}
			}
			return false, fmt.Errorf("运行配置失败，永久配置已回滚：%w", err)
		}
	}
	return permanent.Exists && !runtime.Exists, nil
}

func (m *OutboundManager) Edit(ctx context.Context, oldPort, oldProtocol, port, protocol string) error {
	if err := validPort(Port{Zone: "public", Port: oldPort, Protocol: oldProtocol}); err != nil {
		return err
	}
	if err := validPort(Port{Zone: "public", Port: port, Protocol: protocol}); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	list, _, err := m.List(ctx)
	if err != nil {
		return err
	}
	found := false
	for _, v := range list {
		if v.Port == oldPort && v.Protocol == oldProtocol {
			found = true
		}
		if v.Port == port && v.Protocol == protocol && (port != oldPort || protocol != oldProtocol) {
			return fmt.Errorf("目标规则已存在")
		}
	}
	if !found {
		return fmt.Errorf("原规则不存在，请刷新后重试")
	}
	if port == oldPort && protocol == oldProtocol {
		return nil
	}
	if _, err = m.setLocked(ctx, port, protocol, true); err != nil {
		return err
	}
	if _, err = m.setLocked(ctx, oldPort, oldProtocol, false); err != nil {
		if _, rollback := m.setLocked(ctx, port, protocol, false); rollback != nil {
			return fmt.Errorf("移除原规则失败: %v；回滚新规则失败: %v", err, rollback)
		}
		return fmt.Errorf("移除原规则失败，新规则已回滚: %w", err)
	}
	return nil
}
