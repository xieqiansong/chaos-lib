//go:build windows

package tools

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

const (
	ioReparseTagMountPoint = 0xA0000003
	ioReparseTagSymlink    = 0xA000000C
	fsctlGetReparsePoint   = 0x900A8
	fsctlSetReparsePoint   = 0x900A4
	maxReparseBufferSize   = 16 * 1024
)

// GetLinkInfo 通过重解析点读取目录联接 / 符号链接信息，替代 PowerShell 的 Get-Item。
// 领域层只依赖 Target 字段判断链接是否指向源路径，其余字段保持结构兼容。
func GetLinkInfo(path string) (*LinkInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	li := &LinkInfo{
		Path:       path,
		Attributes: info.Mode().String(),
		Mode:       info.Mode().String(),
	}
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	attrs, err := windows.GetFileAttributes(pathPtr)
	if err != nil || attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		return li, nil
	}
	handle, err := windows.CreateFile(
		pathPtr,
		0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("打开链接失败: %w", err)
	}
	defer windows.CloseHandle(handle)

	buf := make([]byte, maxReparseBufferSize)
	var returned uint32
	if err := windows.DeviceIoControl(handle, fsctlGetReparsePoint, nil, 0, &buf[0], uint32(len(buf)), &returned, nil); err != nil {
		return nil, fmt.Errorf("读取重解析点失败: %w", err)
	}
	if returned < 8 {
		return li, nil
	}

	tag := binary.LittleEndian.Uint32(buf[0:4])
	switch tag {
	case ioReparseTagMountPoint:
		li.LinkType = "Junction"
	case ioReparseTagSymlink:
		li.LinkType = "SymbolicLink"
	default:
		return li, nil
	}
	li.IsLink = true

	// REPARSE_DATA_BUFFER 公共头 8 字节；随后 SubstituteNameOffset/Length（4 字节）。
	// 符号链接的联合体额外带 4 字节 Flags，数据区从偏移 20 开始；挂载点从 16 开始。
	nameBase := 16
	if tag == ioReparseTagSymlink {
		nameBase = 20
	}
	subOff := int(binary.LittleEndian.Uint16(buf[8:10]))
	subLen := int(binary.LittleEndian.Uint16(buf[10:12]))
	start := nameBase + subOff
	end := start + subLen
	if start < nameBase || end > int(returned) || start >= end {
		return li, nil
	}
	target := utf16BytesToString(buf[start:end])
	// Junction 的 SubstituteName 形如 \??\C:\dir，转成普通 Windows 路径供领域层比对。
	target = strings.TrimPrefix(target, `\??\`)
	li.Target = target
	return li, nil
}

// CreateJunction 通过 FSCTL_SET_REPARSE_POINT 创建目录联接，替代 PowerShell 的 New-Item。
func CreateJunction(linkPath, targetPath string) error {
	if _, err := os.Lstat(linkPath); err == nil {
		return fmt.Errorf("链接路径已存在: %s", linkPath)
	}
	if parent := filepath.Dir(linkPath); parent != "" {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return fmt.Errorf("创建父目录失败: %v", err)
		}
	}

	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return fmt.Errorf("解析目标路径失败: %w", err)
	}
	substitute := absTarget
	if strings.HasPrefix(absTarget, `\\`) {
		// UNC 目标需映射为 \??\UNC\server\share
		substitute = `\??\UNC\` + absTarget[2:]
	} else {
		substitute = `\??\` + absTarget
	}

	reparseBuf := buildMountPointReparseData(substitute, absTarget)

	if err := os.Mkdir(linkPath, 0o755); err != nil {
		return fmt.Errorf("创建链接目录失败: %w", err)
	}

	pathPtr, err := windows.UTF16PtrFromString(linkPath)
	if err != nil {
		os.Remove(linkPath)
		return err
	}
	handle, err := windows.CreateFile(
		pathPtr,
		windows.GENERIC_WRITE,
		0,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		os.Remove(linkPath)
		return fmt.Errorf("打开链接目录失败: %w", err)
	}
	defer windows.CloseHandle(handle)

	var returned uint32
	if err := windows.DeviceIoControl(handle, fsctlSetReparsePoint, &reparseBuf[0], uint32(len(reparseBuf)), nil, 0, &returned, nil); err != nil {
		os.Remove(linkPath)
		return fmt.Errorf("设置 Junction 重解析点失败: %w", err)
	}
	return nil
}

// buildMountPointReparseData 构造 MOUNT_POINT 类型的 REPARSE_DATA_BUFFER。
// 布局：ReparseTag(4) + ReparseDataLength(2) + Reserved(2) + 名称偏移/长度(8) + UTF-16LE 名称区。
func buildMountPointReparseData(substitute, printName string) []byte {
	// 与 Go 标准库 addString 一致：字符串以 NUL 结尾写入 PathBuffer，
	// 但 SubstituteNameLength / PrintNameLength 不含结尾 NUL。
	subChars := windows.StringToUTF16(substitute)
	printChars := windows.StringToUTF16(printName)
	subBytes := utf16ToBytes(subChars)
	printBytes := utf16ToBytes(printChars)
	subLen := (len(subChars) - 1) * 2
	printLen := (len(printChars) - 1) * 2

	dataLen := 8 + len(subBytes) + len(printBytes)
	buf := make([]byte, 8+dataLen)

	binary.LittleEndian.PutUint32(buf[0:4], ioReparseTagMountPoint)
	binary.LittleEndian.PutUint16(buf[4:6], uint16(dataLen))
	binary.LittleEndian.PutUint16(buf[6:8], 0)
	binary.LittleEndian.PutUint16(buf[8:10], 0)
	binary.LittleEndian.PutUint16(buf[10:12], uint16(subLen))
	binary.LittleEndian.PutUint16(buf[12:14], uint16(len(subBytes)))
	binary.LittleEndian.PutUint16(buf[14:16], uint16(printLen))
	copy(buf[16:], subBytes)
	copy(buf[16+len(subBytes):], printBytes)
	return buf
}

func utf16ToBytes(u []uint16) []byte {
	b := make([]byte, len(u)*2)
	for i, v := range u {
		binary.LittleEndian.PutUint16(b[i*2:], v)
	}
	return b
}

func utf16BytesToString(b []byte) string {
	if len(b)%2 != 0 {
		b = b[:len(b)-1]
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[i*2:])
	}
	return windows.UTF16ToString(u)
}
