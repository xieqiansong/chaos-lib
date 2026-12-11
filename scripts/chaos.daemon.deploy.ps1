# chaos-daemon 部署脚本
# 只负责：构建 → 复制 → pm2 restart
# chaos-daemon 是独立 Go module，零前端/扩展依赖。

$daemonDir = "D:\project\chaos\chaos-lib\chaos-daemon"
$outputPath = "D:\data\chaos\chaos-daemon.exe"
$pm2Name    = "chaos-daemon"

$totalSw = [System.Diagnostics.Stopwatch]::StartNew()

# ── 构建 ───────────────────────────────────────────────────────────────
$buildSw = [System.Diagnostics.Stopwatch]::StartNew()
Push-Location $daemonDir
$global:LASTEXITCODE = $null
go build -o $outputPath .
$buildExit = $LASTEXITCODE
Pop-Location
$buildSeconds = [math]::Round($buildSw.Elapsed.TotalSeconds, 1)

if ($buildExit -ne 0) {
    Write-Error "构建失败 (exit $buildExit)，中止部署"
    exit 1
}
if (-not (Test-Path $outputPath)) {
    Write-Error "构建完成但产物不存在: $outputPath"
    exit 1
}

# ── 重启 ────────────────────────────────────────────────────────────────
$restartSw = [System.Diagnostics.Stopwatch]::StartNew()
D:\opt\nvm\v24.21.0\pm2.cmd restart $pm2Name
$restartSeconds = [math]::Round($restartSw.Elapsed.TotalSeconds, 1)

$totalSeconds = [math]::Round($totalSw.Elapsed.TotalSeconds, 1)

Write-Host ""
Write-Host "── chaos-daemon 部署计时 ──────────────"
Write-Host ("  构建 (go build):     {0,6}s" -f $buildSeconds)
Write-Host ("  重启 (pm2 restart):  {0,6}s" -f $restartSeconds)
Write-Host ("  总体耗时:            {0,6}s" -f $totalSeconds)
Write-Host "────────────────────────────────────────"
Write-Host "✅ 部署完成: $outputPath"
Write-Host "   pm2: $pm2Name"
Write-Host "   健康检查: http://127.0.0.1:31100/healthz"
