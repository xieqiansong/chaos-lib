package portfwd

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

var (
	ErrAlreadyRunning = errors.New("portfwd: 该端口转发已启动")
	ErrNotRunning     = errors.New("portfwd: 该端口转发未启动")
	ErrConnRequired   = errors.New("portfwd: SSH 连接不存在，无法启动")
	ErrInvalidRule    = errors.New("portfwd: 转发规则不合法")
)

func ValidateSshConnForCreate(conn *SshConnection) error {
	return conn.validateForSave(true)
}

func ValidateSshConnForUpdate(conn *SshConnection) error {
	return conn.validateForSave(false)
}

func GuardSshConnDeletion(conn *SshConnection) error {
	count, err := CountPortForwardingsByConn(conn.ID)
	if err != nil {
		return fmt.Errorf("校验关联转发失败: %v", err)
	}
	if count > 0 {
		return fmt.Errorf("该 SSH 连接被 %d 条转发规则引用，请先删除相关规则", count)
	}
	return nil
}

func TestSshConn(id int) (*SshTestResult, error) {
	conn, err := FindSshConnByID(id)
	if err != nil {
		return nil, err
	}
	client, err := conn.dial()
	if err != nil {
		slog.Warn("SSH 连接测试失败", "sshAddr", conn.sshAddr(), "username", conn.Username, "err", err)
		return nil, fmt.Errorf("连接失败: %w", err)
	}
	defer client.Close()
	return &SshTestResult{
		SshAddr:       conn.sshAddr(),
		ServerVersion: string(client.ServerVersion()),
		RemoteAddr:    client.RemoteAddr().String(),
	}, nil
}

func ValidatePortForward(pf *PortForwarding) error {
	if err := pf.normalize(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRule, err)
	}
	if err := pf.validateFields(); err != nil {
		return err
	}

	if pf.Direction != DirectionDirect {
		if pf.SshConnectionId <= 0 {
			return fmt.Errorf("请选择 SSH 连接")
		}
		exists, err := SshConnExists(pf.SshConnectionId)
		if err != nil {
			return fmt.Errorf("校验 SSH 连接失败: %v", err)
		}
		if !exists {
			return fmt.Errorf("SSH 连接不存在")
		}
	}
	if strings.TrimSpace(pf.Name) == "" {
		switch pf.Direction {
		case DirectionRemote:
			pf.Name = fmt.Sprintf("[R] %s → %s", pf.listenAddr(), pf.targetAddr())
		case DirectionDirect:
			pf.Name = fmt.Sprintf("[D] %s → %s", pf.listenAddr(), pf.targetAddr())
		default:
			pf.Name = fmt.Sprintf("[L] %s → %s", pf.listenAddr(), pf.targetAddr())
		}
	}
	return nil
}

func PreparePortForwardForCreate(pf *PortForwarding) error {
	pf.Status = false
	pf.Source = SourceManual
	return ValidatePortForward(pf)
}

func GuardPortForwardUpdate(pf *PortForwarding) error {
	if running, _ := GlobalPortForwarder.Status(pf.ID); running {
		return fmt.Errorf("该转发正在运行，请先停止后再修改")
	}
	return ValidatePortForward(pf)
}

func StopPortForwardOnDelete(pf *PortForwarding) error {
	if running, _ := GlobalPortForwarder.Status(pf.ID); running {
		if err := GlobalPortForwarder.RemoveForward(pf.ID); err != nil {
			return fmt.Errorf("停止端口转发失败: %v", err)
		}
	}
	return nil
}

func SetForwardStatus(id int, enable bool) (*PortForwardingResponse, error) {
	rule, err := FindPortForwardingByID(id)
	if err != nil {
		return nil, err
	}
	if err := rule.normalize(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidRule, err)
	}
	running, _ := GlobalPortForwarder.Status(rule.ID)
	if enable {
		if running {
			return nil, ErrAlreadyRunning
		}

		var conn *SshConnection
		if rule.Direction != DirectionDirect {
			loaded, err := FindSshConnByID(rule.SshConnectionId)
			if err != nil {
				return nil, ErrConnRequired
			}
			conn = loaded
		}
		if err := GlobalPortForwarder.AddForward(nil, rule, conn, nil); err != nil {
			return nil, fmt.Errorf("启动端口转发失败: %w", err)
		}
		rule.Status = true
	} else {
		if !running {
			return nil, ErrNotRunning
		}
		if err := GlobalPortForwarder.RemoveForward(rule.ID); err != nil {
			return nil, fmt.Errorf("停止端口转发失败: %w", err)
		}
		rule.Status = false
	}
	if err := SavePortForwarding(rule); err != nil {
		return nil, fmt.Errorf("更新状态失败: %w", err)
	}
	running, lastErr := GlobalPortForwarder.Status(rule.ID)
	resp := toPortForwardingResponse(rule, running, lastErr)
	return &resp, nil
}

func PortForwardingsToResponse(rows []*PortForwarding) any {
	out := make([]PortForwardingResponse, 0, len(rows))
	for _, r := range rows {

		_ = r.normalize()
		running, lastErr := GlobalPortForwarder.Status(r.ID)
		out = append(out, toPortForwardingResponse(r, running, lastErr))
	}
	return out
}

// PruneAutoForwards 清理指定来源下已不在注册表快照中的自动转发规则。
// keepNames 为快照里仍存在的 service_key；不在其中的规则会先停隧道再删除。
// 只处理 svcreg: 前缀的来源，手动规则不受影响。
func PruneAutoForwards(source string, keepNames []string) (int, error) {
	if !strings.HasPrefix(source, SourceServiceRegistryPrefix) {
		return 0, nil
	}
	rules, err := FindPortForwardingsBySource(source)
	if err != nil {
		return 0, err
	}
	keep := make(map[string]struct{}, len(keepNames))
	for _, name := range keepNames {
		keep[name] = struct{}{}
	}

	removed := 0
	for i := range rules {
		if _, ok := keep[rules[i].Name]; ok {
			continue
		}
		if running, _ := GlobalPortForwarder.Status(rules[i].ID); running {
			if err := GlobalPortForwarder.RemoveForward(rules[i].ID); err != nil {
				slog.Warn("portfwd: 停止待清理的自动转发失败",
					"ruleId", rules[i].ID, "name", rules[i].Name, "err", err)
				continue
			}
		}
		if err := DeletePortForwarding(&rules[i]); err != nil {
			slog.Error("portfwd: 删除自动转发失败",
				"ruleId", rules[i].ID, "name", rules[i].Name, "err", err)
			continue
		}
		removed++
	}
	return removed, nil
}
