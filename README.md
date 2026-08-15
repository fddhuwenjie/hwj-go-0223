# 众筹承诺管理服务

本项目实现一个并发安全的众筹承诺领域服务及 HTTP JSON 接口。项目可以设置目标金额与截止时间；用户可在截止前增加、减少或撤回承诺；截止瞬间起所有承诺变更都会被拒绝。结算达到目标时生成按用户标识稳定排序的收款清单，未达目标时标记失败且不生成收款项，多次并发结算返回同一结果。

## 本地验证

```bash
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go test ./... -count=1
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go test -race ./... -count=1
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go vet ./...
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go build ./...
```

服务默认监听 `:8080`，可通过 `LISTEN_ADDR` 修改。接口请求见 `docs/API.md`。

## Docker 构建与断网验收

仓库固定使用 Go toolchain go1.26.5，`go.mod` language version 为 go 1.21，并设置 `GOTOOLCHAIN=local`。基础镜像使用锁定的多架构 digest；构建脚本复用本地 buildx 与 Go 缓存，使用 `--network none`，缺少基础镜像或缓存时直接失败，不会联网补取。

```bash
BUILDER=desktop-linux ./build_docker.sh crowdfund:amd64 linux/amd64
BUILDER=desktop-linux ./build_docker.sh crowdfund:arm64 linux/arm64
docker run --rm --network none crowdfund:amd64 bash -c 'go version && go env GOOS GOARCH GOTOOLCHAIN && go test ./... -count=1'
docker run --rm --network none crowdfund:arm64 bash -c 'go version && go env GOOS GOARCH GOTOOLCHAIN && go test ./... -count=1'
```

`benzhi.Dockerfile`、`build_benzhi_docker.sh` 和 `BENZHI_README.md` 是相同策略下的评测入口。
