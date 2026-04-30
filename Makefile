# Makefile for 掌上超声智能诊断与设备管理平台

.PHONY: all build run test clean proto docker-up docker-down simulate

# 构建所有服务
all: build

build:
	go build -o bin/gateway ./cmd/gateway
	go build -o bin/simulator ./cmd/simulator

# 运行主服务
run:
	go run ./cmd/gateway

# 运行设备模拟器
simulate:
	DEVICE_COUNT=10 go run ./cmd/simulator

# 运行测试
test:
	go test ./... -v -count=1

# 生成 protobuf 代码
proto:
	protoc --go_out=. --go-grpc_out=. proto/ultrasound.proto

# Docker 启动
docker-up:
	docker-compose up -d

docker-down:
	docker-compose down

# 仅启动基础设施（PG + MinIO）
infra-up:
	docker-compose up -d postgres minio

# 清理
clean:
	rm -rf bin/
	go clean

# 格式化代码
fmt:
	go fmt ./...
	goimports -w .

# 代码检查
lint:
	golangci-lint run ./...
