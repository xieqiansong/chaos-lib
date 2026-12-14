//go:build windows

package tools

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	userEnvPath    = "Environment"
	machineEnvPath = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`
)

func validScope(scope EnvScope) error {
	switch scope {
	case EnvScopeProcess, EnvScopeUser, EnvScopeMachine:
		return nil
	default:
		return fmt.Errorf("非法的作用域: %q，仅支持 Process/User/Machine", scope)
	}
}

// openEnvKey 打开指定作用域对应的注册表键。Process 作用域不走注册表。
func openEnvKey(scope EnvScope, access uint32) (registry.Key, error) {
	switch scope {
	case EnvScopeUser:
		return registry.OpenKey(registry.CURRENT_USER, userEnvPath, access)
	case EnvScopeMachine:
		return registry.OpenKey(registry.LOCAL_MACHINE, machineEnvPath, access)
	default:
		return 0, fmt.Errorf("作用域 %q 不走注册表", scope)
	}
}

// SetEnvVar 写入环境变量。Process 作用域直接调用 Win32 API；User/Machine 写注册表，
// 更新已存在的 REG_EXPAND_SZ 值时保留其类型，避免把 %VAR% 固化为字面量。
func SetEnvVar(name, value string, scope EnvScope) error {
	if err := validScope(scope); err != nil {
		return err
	}
	if scope == EnvScopeProcess {
		nameW, err := windows.UTF16PtrFromString(name)
		if err != nil {
			return err
		}
		valueW, err := windows.UTF16PtrFromString(value)
		if err != nil {
			return err
		}
		return windows.SetEnvironmentVariable(nameW, valueW)
	}

	key, err := openEnvKey(scope, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开环境变量注册表键失败: %w", err)
	}
	defer key.Close()

	expand := false
	if _, valType, e := key.GetValue(name, nil); e == nil {
		expand = valType == registry.EXPAND_SZ
	}
	if expand {
		return key.SetExpandStringValue(name, value)
	}
	return key.SetStringValue(name, value)
}

// RemoveEnvVar 删除环境变量。不存在的变量视为删除成功（幂等）。
func RemoveEnvVar(name string, scope EnvScope) error {
	if err := validScope(scope); err != nil {
		return err
	}
	if scope == EnvScopeProcess {
		nameW, err := windows.UTF16PtrFromString(name)
		if err != nil {
			return err
		}
		return windows.SetEnvironmentVariable(nameW, nil)
	}

	key, err := openEnvKey(scope, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开环境变量注册表键失败: %w", err)
	}
	defer key.Close()

	if err := key.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("删除环境变量 %s 失败: %w", name, err)
	}
	return nil
}

// ListEnvVars 列出指定作用域下的所有字符串环境变量，按变量名排序。
// 注册表中的非字符串值（如 REG_DWORD）会被跳过，与 [Environment]::GetEnvironmentVariables 行为一致。
func ListEnvVars(scope EnvScope) ([]EnvVar, error) {
	if err := validScope(scope); err != nil {
		return nil, err
	}
	if scope == EnvScopeProcess {
		env := os.Environ()
		vars := make([]EnvVar, 0, len(env))
		for _, kv := range env {
			for i := 0; i < len(kv); i++ {
				if kv[i] == '=' {
					vars = append(vars, EnvVar{Name: kv[:i], Value: kv[i+1:], Scope: scope, Exists: true})
					break
				}
			}
		}
		sort.Slice(vars, func(i, j int) bool { return vars[i].Name < vars[j].Name })
		return vars, nil
	}

	key, err := openEnvKey(scope, registry.QUERY_VALUE)
	if err != nil {
		return nil, fmt.Errorf("打开环境变量注册表键失败: %w", err)
	}
	defer key.Close()

	info, err := key.Stat()
	if err != nil {
		return nil, fmt.Errorf("读取环境变量注册表键信息失败: %w", err)
	}
	names, err := key.ReadValueNames(int(info.ValueCount))
	if err != nil {
		return nil, fmt.Errorf("枚举环境变量失败: %w", err)
	}

	vars := make([]EnvVar, 0, len(names))
	for _, name := range names {
		value, _, e := key.GetStringValue(name)
		if e != nil {
			if errors.Is(e, registry.ErrUnexpectedType) {
				continue
			}
			return nil, fmt.Errorf("读取环境变量 %s 失败: %w", name, e)
		}
		vars = append(vars, EnvVar{Name: name, Value: value, Scope: scope, Exists: true})
	}
	sort.Slice(vars, func(i, j int) bool { return vars[i].Name < vars[j].Name })
	return vars, nil
}

// ── 系统级 Windows 原语（供 envvar 领域层调用）────────────────────

const (
	hwndBroadcast   = uintptr(0xFFFF)
	wmSettingChange = uintptr(0x001A)
	smtoAbortIfHung = 0x0002
	smtoNormal      = 0x0000
	tokenElevation  = 20
)

var (
	procSendMessageTimeoutW = windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	procGetComputerNameW    = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetComputerNameW")
	procGetUserNameW        = windows.NewLazySystemDLL("advapi32.dll").NewProc("GetUserNameW")
	procOpenProcessToken    = windows.NewLazySystemDLL("advapi32.dll").NewProc("OpenProcessToken")
	procGetTokenInformation = windows.NewLazySystemDLL("advapi32.dll").NewProc("GetTokenInformation")
	procGetCurrentProcess   = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentProcess")
	procCloseHandle         = windows.NewLazySystemDLL("kernel32.dll").NewProc("CloseHandle")
)

// IsElevated 判断当前进程是否以管理员（提权）身份运行。
func IsElevated() bool {
	var token windows.Token
	procHandle, _, _ := procGetCurrentProcess.Call()
	r1, _, _ := procOpenProcessToken.Call(procHandle, uintptr(0x0008), uintptr(unsafe.Pointer(&token)))
	if r1 == 0 {
		return false
	}
	defer procCloseHandle.Call(uintptr(token))
	var elevation struct{ TokenIsElevated int32 }
	var returned uint32
	r1, _, _ = procGetTokenInformation.Call(uintptr(token), uintptr(tokenElevation), uintptr(unsafe.Pointer(&elevation)), unsafe.Sizeof(elevation), uintptr(unsafe.Pointer(&returned)))
	return r1 != 0 && elevation.TokenIsElevated != 0
}

// GetHostname 返回计算机名。
func GetHostname() string {
	buf := make([]uint16, 256)
	size := uint32(len(buf))
	r1, _, _ := procGetComputerNameW.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r1 == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// GetUsername 返回当前用户名。
func GetUsername() string {
	buf := make([]uint16, 256)
	size := uint32(len(buf))
	r1, _, _ := procGetUserNameW.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r1 == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// BroadcastEnvironmentChange 广播 WM_SETTINGCHANGE（Environment），通知其它进程环境变量已变更。
func BroadcastEnvironmentChange() error {
	settingChangeStr, _ := windows.UTF16PtrFromString("Environment")
	var result uintptr
	r1, _, _ := procSendMessageTimeoutW.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(settingChangeStr)), uintptr(smtoAbortIfHung|smtoNormal), 5000, uintptr(unsafe.Pointer(&result)))
	if r1 == 0 {
		return fmt.Errorf("SendMessageTimeoutW 失败")
	}
	return nil
}
