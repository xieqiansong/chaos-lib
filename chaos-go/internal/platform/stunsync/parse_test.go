package stunsync

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestParseStunEntries(t *testing.T) {
	mk := func(s string) json.RawMessage { return json.RawMessage(s) }
	raw := []json.RawMessage{
		mk(`{"Enable":true,"Name":"valid","TargetAddrList":["192.168.1.10:8080","10.0.0.1:80"],"PublicAddr":"1.2.3.4:9000"}`),
		mk(`{"Enable":false,"Name":"disabled","TargetAddrList":["192.168.1.10:8080"],"PublicAddr":"1.2.3.4:9000"}`),
		mk(`{"Enable":true,"Name":"","PublicAddr":"1.2.3.4:9000"}`),
		mk(`{"Enable":true,"Name":"no-public","TargetAddrList":["192.168.1.10:8080"],"PublicAddr":""}`),
		mk(`{"Enable":true,"Name":"no-target","PublicAddr":"1.2.3.4:9000"}`),
		mk(`not-json`),
	}

	got := parseStunEntries(raw)
	if len(got) != 2 {
		t.Fatalf("应解析出 2 条有效规则，得到 %d: %+v", len(got), got)
	}
	if got[0] != (stunEntry{Name: "valid", TargetHost: "192.168.1.10", TargetPort: "8080", PublicHost: "1.2.3.4", PublicPort: "9000"}) {
		t.Fatalf("第一条不正确: %+v", got[0])
	}
	// no-target 允许 target 为空（只做公网映射）
	if got[1] != (stunEntry{Name: "no-target", TargetHost: "", TargetPort: "", PublicHost: "1.2.3.4", PublicPort: "9000"}) {
		t.Fatalf("第二条不正确: %+v", got[1])
	}

	if empty := parseStunEntries(nil); !reflect.DeepEqual(empty, []stunEntry{}) {
		t.Fatalf("空列表应返回空切片: %#v", empty)
	}
}
