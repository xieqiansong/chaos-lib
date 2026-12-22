package portfwd

import (
	"strings"
	"testing"
)

func TestPortForwardingDefaultsAndAddresses(t *testing.T) {
	pf := &PortForwarding{Port: 8080, TargetHost: "10.0.0.2", TargetPort: 80}
	if err := pf.normalize(); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if pf.Direction != DirectionLocal || pf.BindAddress != DefaultLocalBindAddress {
		t.Fatalf("local 默认值不正确: %+v", pf)
	}
	if pf.listenAddr() != "0.0.0.0:8080" || pf.targetAddr() != "10.0.0.2:80" || pf.displayBindAddress() != "0.0.0.0" || pf.directionLabel() != "本地" {
		t.Fatalf("地址/标签不正确: listen=%q target=%q label=%q", pf.listenAddr(), pf.targetAddr(), pf.directionLabel())
	}

	remote := &PortForwarding{Direction: DirectionRemote, Port: 8081, TargetHost: "h", TargetPort: 81}
	if err := remote.normalize(); err != nil || remote.BindAddress != DefaultRemoteBindAddress {
		t.Fatalf("remote 默认监听地址不正确: %+v err=%v", remote, err)
	}
	if remote.directionLabel() != "远端" {
		t.Fatalf("remote label 不正确")
	}
	if display := (&PortForwarding{Direction: DirectionRemote}).displayBindAddress(); display != DefaultRemoteBindAddress {
		t.Fatalf("空 BindAddress 的 displayBindAddress 不正确: %q", display)
	}

	direct := &PortForwarding{Direction: DirectionDirect, BindAddress: " 127.0.0.1 ", Port: 8082, TargetHost: "h", TargetPort: 82}
	if err := direct.normalize(); err != nil || direct.BindAddress != "127.0.0.1" {
		t.Fatalf("显式 BindAddress 应保留并 trim: %+v err=%v", direct, err)
	}
	if direct.directionLabel() != "直接" {
		t.Fatalf("direct label 不正确")
	}

	bad := &PortForwarding{Direction: "bogus"}
	if err := bad.normalize(); err == nil {
		t.Fatalf("非法 direction 应报错")
	}

	// IPv6 地址拼接
	v6 := &PortForwarding{BindAddress: "::1", Port: 9000, TargetHost: "::1", TargetPort: 9001}
	if got := v6.listenAddr(); got != "[::1]:9000" {
		t.Fatalf("IPv6 listenAddr 不正确: %q", got)
	}
}

func TestPortForwardingValidateFields(t *testing.T) {
	okRule := &PortForwarding{Port: 8080, BindAddress: "0.0.0.0", TargetHost: "10.0.0.2", TargetPort: 80}
	if err := okRule.validateFields(); err != nil {
		t.Fatalf("合法规则不应报错: %v", err)
	}
	cases := []*PortForwarding{
		{Port: 0, BindAddress: "0.0.0.0", TargetHost: "h", TargetPort: 80},
		{Port: 70000, BindAddress: "0.0.0.0", TargetHost: "h", TargetPort: 80},
		{Port: 80, BindAddress: "bad host", TargetHost: "h", TargetPort: 80},
		{Port: 80, BindAddress: "0.0.0.0", TargetHost: " ", TargetPort: 80},
		{Port: 80, BindAddress: "0.0.0.0", TargetHost: "h", TargetPort: 0},
	}
	for i, pf := range cases {
		if err := pf.validateFields(); err == nil {
			t.Fatalf("case %d 应校验失败: %+v", i, pf)
		}
	}
}

func TestSshConnectionNormalizeAndValidate(t *testing.T) {
	conn := &SshConnection{Name: "j", Host: "10.0.0.2", Username: "root", AuthType: "weird"}
	if conn.normalizedPort() != 22 || conn.sshAddr() != "10.0.0.2:22" {
		t.Fatalf("默认端口/地址不正确: %d %q", conn.normalizedPort(), conn.sshAddr())
	}
	conn.normalizeAuthType()
	if conn.AuthType != AuthTypePassword {
		t.Fatalf("未知认证方式应归一化为 password: %q", conn.AuthType)
	}

	// 创建校验：密码认证必须有密码
	if err := conn.validateForSave(true); err == nil || !strings.Contains(err.Error(), "密码认证需要提供密码") {
		t.Fatalf("缺密码应校验失败: %v", err)
	}
	conn.Password = "pw"
	if err := conn.validateForSave(true); err != nil {
		t.Fatalf("合法密码连接不应报错: %v", err)
	}
	if conn.Port != 22 || conn.AuthType != AuthTypePassword {
		t.Fatalf("校验应回填默认端口/认证方式: %+v", conn)
	}

	keyConn := &SshConnection{Name: "k", Host: "h", Username: "u", AuthType: AuthTypeKey}
	if err := keyConn.validateForSave(true); err == nil || !strings.Contains(err.Error(), "私钥认证需要提供私钥") {
		t.Fatalf("缺私钥应校验失败: %v", err)
	}
	keyConn.PrivateKey = "key-data"
	if err := keyConn.validateForSave(true); err != nil {
		t.Fatalf("合法 key 连接不应报错: %v", err)
	}
	// 更新场景不要求凭据
	if err := (&SshConnection{Name: "u", Host: "h", Username: "u"}).validateForSave(false); err != nil {
		t.Fatalf("更新校验不应要求凭据: %v", err)
	}
	// 缺必填字段
	for i, c := range []*SshConnection{{Host: "h", Username: "u"}, {Name: "n", Username: "u"}, {Name: "n", Host: "h"}} {
		if err := c.validateForSave(false); err == nil {
			t.Fatalf("case %d 缺必填字段应失败", i)
		}
	}
	if isLocalSideListen(DirectionRemote) || !isLocalSideListen(DirectionLocal) || !isLocalSideListen(DirectionDirect) {
		t.Fatalf("isLocalSideListen 判定不正确")
	}
}
