// Package tools 提供后端各模块共享的宿主交互与通用工具，不包含业务逻辑。
//
// 文件分组：
//   - alarm.go：告警/通知出口（邮件、短信、微信、Toast）
//   - db.go：原生 SQL 查询辅助
//   - env_var*.go：环境变量读写（Windows 注册表；其他平台降级实现）
//   - file_link*.go：文件连接（Windows Junction；其他平台降级实现）
//   - file_lock*.go：目录快照、占用探测与磁盘可用空间（Windows / 其他平台降级实现）
//   - http.go：带默认超时的 HTTP 客户端封装
//   - port_forwarding.go：遗留进程内 TCP 端口转发器（新代码优先用 domain/portfwd）
//   - project_fs*.go：项目目录与回收站操作（Windows / 其他平台变体）
//   - shell.go：子进程执行与环境辅助
//   - uuid.go：UUID 生成
//   - util.go：杂项函数
package tools
