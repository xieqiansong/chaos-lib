#!/bin/bash
# chaos-daemon Termux 构建脚本
# 只负责：构建 → 输出到 ~/chaos/chaos-daemon
set -e
cd ~/chaos-lib/chaos-daemon
mkdir -p ~/chaos
go build -o ~/chaos/chaos-daemon .
