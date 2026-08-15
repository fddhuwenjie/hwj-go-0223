# 甲方评测容器

本目录的 `benzhi.Dockerfile` 与项目 `Dockerfile` 内容完全一致，用于保证本地运行环境与评测环境一致。

使用 `./build_benzhi_docker.sh 镜像名 linux/amd64` 构建评测镜像。流水线已对当前统一环境策略完成全局 canary 构建和断网启动；后续项目只进行静态一致性检查，项目自身的 linux/amd64 与 linux/arm64 完整验收仍由 `build_docker.sh` 负责。
