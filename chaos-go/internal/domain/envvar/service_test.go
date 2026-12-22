package envvar

import (
	"reflect"
	"testing"
)

func TestEnvHelpers(t *testing.T) {
	if got := splitAndTrim(" a ; b ;; c ", ";"); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("splitAndTrim = %v", got)
	}
	if got := splitAndTrim("", ";"); len(got) != 0 {
		t.Fatalf("empty split = %v", got)
	}
	if got := trimSpaces(" \t a b \n"); got != "a b" {
		t.Fatalf("trimSpaces = %q", got)
	}
	if got := joinNonEmpty([]string{"a", "", "b"}, ";"); got != "a;b" {
		t.Fatalf("joinNonEmpty = %q", got)
	}
	if got := joinNonEmpty(nil, ";"); got != "" {
		t.Fatalf("joinNonEmpty(nil) = %q", got)
	}
	if got := dedupedCopy([]string{"a", "", "b", "a"}); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("dedupedCopy = %v", got)
	}
	if got := dedupedCopy(nil); len(got) != 0 {
		t.Fatalf("dedupedCopy(nil) = %v", got)
	}
	src := map[string]string{"a": "1"}
	clone := cloneMap(src)
	clone["a"] = "2"
	if src["a"] != "1" {
		t.Fatalf("cloneMap 应返回独立副本")
	}
}

func TestTomlRoundTrip(t *testing.T) {
	snap := &EnvSnapshot{
		Meta:   EnvMeta{SavedAt: "2026-12-22T00:00:00Z"},
		System: map[string]string{"PATH": `C:\Windows`, "EMPTY": ""},
		User:   map[string]string{"FOO": "bar"},
	}
	content, err := MarshalEnvToTOML(snap)
	if err != nil {
		t.Fatalf("MarshalEnvToTOML: %v", err)
	}
	parsed, err := ParseEnvFromTOML(content)
	if err != nil {
		t.Fatalf("ParseEnvFromTOML: %v", err)
	}
	if parsed.Meta.SavedAt != snap.Meta.SavedAt || parsed.System["PATH"] != `C:\Windows` || parsed.User["FOO"] != "bar" {
		t.Fatalf("往返结果不一致: %+v", parsed)
	}

	// nil 快照报错
	if _, err := MarshalEnvToTOML(nil); err == nil {
		t.Fatalf("nil 快照应报错")
	}
	// 非法 TOML 报错
	if _, err := ParseEnvFromTOML("not = [toml"); err == nil {
		t.Fatalf("非法 TOML 应报错")
	}
	// 空 system/user 自动归一化为空 map
	empty, err := ParseEnvFromTOML("")
	if err != nil || empty.System == nil || empty.User == nil {
		t.Fatalf("空 TOML 应归一化: %+v err=%v", empty, err)
	}
}

func TestApplySectionPatch(t *testing.T) {
	section := EnvSection{"Path": `C:\a;C:\b`, "OLD": "1"}
	ApplySectionPatch(&section, &EnvSectionPatch{
		Set:   map[string]string{"NEW": "2"},
		Unset: []string{"OLD"},
		Path: EnvPathPatch{
			Prepend: []string{`C:\p`},
			Append:  []string{`C:\z`},
			Remove:  []string{`C:\b`},
		},
	})
	if section["Path"] != `C:\p;C:\a;C:\z` || section["NEW"] != "2" {
		t.Fatalf("patch 结果不正确: %+v", section)
	}
	if _, ok := section["OLD"]; ok {
		t.Fatalf("Unset 未生效")
	}

	// Replace 优先于其它 Path 操作，并去重
	section2 := EnvSection{"Path": `C:\old`}
	ApplySectionPatch(&section2, &EnvSectionPatch{
		Path: EnvPathPatch{Replace: []string{`C:\x`, ``, `C:\x`, `C:\y`}, Append: []string{`C:\z`}},
	})
	if section2["Path"] != `C:\x;C:\y` {
		t.Fatalf("Replace 结果不正确: %q", section2["Path"])
	}

	// nil patch / nil map section
	var nilSection EnvSection
	ApplySectionPatch(&nilSection, &EnvSectionPatch{Set: map[string]string{"A": "1"}})
	if nilSection["A"] != "1" {
		t.Fatalf("nil section 应初始化并应用 Set")
	}
	ApplySectionPatch(&nilSection, nil)
}
