package firewalld

import (
	"context"
	"fmt"
	"server/internal/firewalld"

	"github.com/gogf/gf/v2/frame/g"
)

type Controller struct {
	manager  *firewalld.Manager
	outbound *firewalld.OutboundManager
	reload   func(context.Context) error
}

func New() *Controller {
	backend := firewalld.NewDBus()
	return &Controller{manager: firewalld.NewManager(backend, firewalld.NewGroups("./manifest/config/firewalld-groups.json")), outbound: firewalld.NewOutboundManager(backend), reload: backend.Reload}
}

type ZonesReq struct {
	g.Meta `path:"/zones" method:"get" tags:"Firewalld"`
}
type ZonesRes struct {
	Zones   []string `json:"zones"`
	Default string   `json:"default"`
}

func (c *Controller) Zones(ctx context.Context, _ *ZonesReq) (*ZonesRes, error) {
	zones, def, err := c.manager.Zones(ctx)
	if err != nil {
		return nil, err
	}
	return &ZonesRes{Zones: zones, Default: def}, nil
}

type PortsReq struct {
	g.Meta `path:"/ports" method:"get" tags:"Firewalld"`
	Zone   string `json:"zone" v:"required"`
}
type PortsRes struct {
	Ports []firewalld.Port `json:"ports"`
}

func (c *Controller) Ports(ctx context.Context, req *PortsReq) (*PortsRes, error) {
	ports, err := c.manager.List(ctx, req.Zone)
	if err != nil {
		return nil, err
	}
	return &PortsRes{Ports: ports}, nil
}

type AddPortReq struct {
	g.Meta   `path:"/ports" method:"post" tags:"Firewalld"`
	Zone     string `json:"zone" v:"required"`
	Port     string `json:"port" v:"required"`
	Protocol string `json:"protocol" v:"required"`
	Action   string `json:"action"`
}
type AddPortRes struct{}

func (c *Controller) AddPort(ctx context.Context, req *AddPortReq) (*AddPortRes, error) {
	err := c.manager.Set(ctx, firewalld.Port{Zone: req.Zone, Port: req.Port, Protocol: req.Protocol, Action: req.Action}, true)
	if err != nil {
		return nil, err
	}
	if err = c.reload(ctx); err != nil {
		return nil, fmt.Errorf("端口已添加，但 firewalld 重载未确认完成，请检查运行状态：%w", err)
	}
	return &AddPortRes{}, nil
}

type DeletePortReq struct {
	g.Meta   `path:"/ports/delete" method:"post" tags:"Firewalld"`
	Zone     string `json:"zone" v:"required"`
	Port     string `json:"port" v:"required"`
	Protocol string `json:"protocol" v:"required"`
	Action   string `json:"action"`
}
type DeletePortRes struct{}

func (c *Controller) DeletePort(ctx context.Context, req *DeletePortReq) (*DeletePortRes, error) {
	err := c.manager.Set(ctx, firewalld.Port{Zone: req.Zone, Port: req.Port, Protocol: req.Protocol, Action: req.Action}, false)
	if err != nil {
		return nil, err
	}
	return &DeletePortRes{}, nil
}

type GroupsReq struct {
	g.Meta `path:"/groups" method:"get" tags:"Firewalld"`
}
type GroupsRes struct {
	Groups []string `json:"groups"`
}

func (c *Controller) Groups(_ context.Context, _ *GroupsReq) (*GroupsRes, error) {
	groups, err := c.manager.Groups().List()
	if err != nil {
		return nil, err
	}
	return &GroupsRes{Groups: groups}, nil
}

type AddGroupReq struct {
	g.Meta `path:"/groups" method:"post" tags:"Firewalld"`
	Name   string `json:"name" v:"required"`
}
type AddGroupRes struct{}

func (c *Controller) AddGroup(_ context.Context, req *AddGroupReq) (*AddGroupRes, error) {
	if err := c.manager.Groups().Add(req.Name); err != nil {
		return nil, err
	}
	return &AddGroupRes{}, nil
}

type DeleteGroupReq struct {
	g.Meta `path:"/groups/delete" method:"post" tags:"Firewalld"`
	Name   string `json:"name" v:"required"`
}
type DeleteGroupRes struct{}

func (c *Controller) DeleteGroup(_ context.Context, req *DeleteGroupReq) (*DeleteGroupRes, error) {
	if err := c.manager.Groups().Delete(req.Name); err != nil {
		return nil, err
	}
	return &DeleteGroupRes{}, nil
}

type AssignReq struct {
	g.Meta   `path:"/groups/assign" method:"post" tags:"Firewalld"`
	Zone     string `json:"zone" v:"required"`
	Port     string `json:"port" v:"required"`
	Protocol string `json:"protocol" v:"required"`
	Group    string `json:"group"`
	Action   string `json:"action"`
}
type AssignRes struct{}

func (c *Controller) Assign(ctx context.Context, req *AssignReq) (*AssignRes, error) {
	err := c.manager.Assign(ctx, firewalld.Port{Zone: req.Zone, Port: req.Port, Protocol: req.Protocol, Action: req.Action}, req.Group)
	if err != nil {
		return nil, err
	}
	return &AssignRes{}, nil
}

type DescribeReq struct {
	g.Meta      `path:"/ports/description" method:"post" tags:"Firewalld"`
	Zone        string `json:"zone" v:"required"`
	Port        string `json:"port" v:"required"`
	Protocol    string `json:"protocol" v:"required"`
	Description string `json:"description"`
	Action      string `json:"action"`
}
type DescribeRes struct{}

func (c *Controller) Describe(ctx context.Context, req *DescribeReq) (*DescribeRes, error) {
	err := c.manager.Describe(ctx, firewalld.Port{Zone: req.Zone, Port: req.Port, Protocol: req.Protocol, Action: req.Action}, req.Description)
	if err != nil {
		return nil, err
	}
	return &DescribeRes{}, nil
}

type EditPortReq struct {
	g.Meta      `path:"/ports/edit" method:"post" tags:"Firewalld"`
	Zone        string `json:"zone" v:"required"`
	OldPort     string `json:"oldPort" v:"required"`
	OldProtocol string `json:"oldProtocol" v:"required"`
	OldAction   string `json:"oldAction"`
	Port        string `json:"port" v:"required"`
	Protocol    string `json:"protocol" v:"required"`
	Action      string `json:"action"`
}
type EditPortRes struct{}

func (c *Controller) EditPort(ctx context.Context, req *EditPortReq) (*EditPortRes, error) {
	old := firewalld.Port{Zone: req.Zone, Port: req.OldPort, Protocol: req.OldProtocol, Action: req.OldAction}
	next := firewalld.Port{Zone: req.Zone, Port: req.Port, Protocol: req.Protocol, Action: req.Action}
	if err := c.manager.Edit(ctx, old, next); err != nil {
		return nil, err
	}
	if err := c.reload(ctx); err != nil {
		return nil, fmt.Errorf("规则已修改，但重载未确认完成，请检查防火墙: %w", err)
	}
	return &EditPortRes{}, nil
}

type OutboundReq struct {
	g.Meta `path:"/outbound" method:"get" tags:"Firewalld"`
}
type OutboundRes struct {
	Ports         []firewalld.OutboundPort `json:"ports"`
	PendingReload bool                     `json:"pendingReload"`
}

func (c *Controller) Outbound(ctx context.Context, _ *OutboundReq) (*OutboundRes, error) {
	ports, pending, err := c.outbound.List(ctx)
	if err != nil {
		return nil, err
	}
	return &OutboundRes{Ports: ports, PendingReload: pending}, nil
}

type AddOutboundReq struct {
	g.Meta   `path:"/outbound" method:"post" tags:"Firewalld"`
	Port     string `json:"port" v:"required"`
	Protocol string `json:"protocol" v:"required"`
}
type AddOutboundRes struct {
	PendingReload bool `json:"pendingReload"`
}

func (c *Controller) AddOutbound(ctx context.Context, req *AddOutboundReq) (*AddOutboundRes, error) {
	_, err := c.outbound.Set(ctx, req.Port, req.Protocol, true)
	if err != nil {
		return nil, err
	}
	if err = c.reload(ctx); err != nil {
		return nil, fmt.Errorf("规则已保存，但 firewalld 重载未确认完成，请检查运行状态：%w", err)
	}
	return &AddOutboundRes{PendingReload: false}, nil
}

type DeleteOutboundReq struct {
	g.Meta   `path:"/outbound/delete" method:"post" tags:"Firewalld"`
	Port     string `json:"port" v:"required"`
	Protocol string `json:"protocol" v:"required"`
}
type DeleteOutboundRes struct {
	PendingReload bool `json:"pendingReload"`
}

func (c *Controller) DeleteOutbound(ctx context.Context, req *DeleteOutboundReq) (*DeleteOutboundRes, error) {
	pending, err := c.outbound.Set(ctx, req.Port, req.Protocol, false)
	if err != nil {
		return nil, err
	}
	return &DeleteOutboundRes{PendingReload: pending}, nil
}

type EditOutboundReq struct {
	g.Meta      `path:"/outbound/edit" method:"post" tags:"Firewalld"`
	OldPort     string `json:"oldPort" v:"required"`
	OldProtocol string `json:"oldProtocol" v:"required"`
	Port        string `json:"port" v:"required"`
	Protocol    string `json:"protocol" v:"required"`
}
type EditOutboundRes struct{}

func (c *Controller) EditOutbound(ctx context.Context, req *EditOutboundReq) (*EditOutboundRes, error) {
	if err := c.outbound.Edit(ctx, req.OldPort, req.OldProtocol, req.Port, req.Protocol); err != nil {
		return nil, err
	}
	if err := c.reload(ctx); err != nil {
		return nil, fmt.Errorf("出站规则已修改，但重载未确认完成，请检查防火墙: %w", err)
	}
	return &EditOutboundRes{}, nil
}

type ReloadReq struct {
	g.Meta `path:"/reload" method:"post" tags:"Firewalld"`
}
type ReloadRes struct{}

func (c *Controller) Reload(ctx context.Context, _ *ReloadReq) (*ReloadRes, error) {
	if err := c.reload(ctx); err != nil {
		return nil, err
	}
	return &ReloadRes{}, nil
}
