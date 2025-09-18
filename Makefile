.PHONY: build clean test proto server client help

# 默认目标
help:
	@echo "可用的命令:"
	@echo "  build     - 构建所有组件"
	@echo "  clean     - 清理构建文件"
	@echo "  test      - 运行测试"
	@echo "  proto     - 重新生成 protobuf 代码"
	@echo "  server    - 启动 mock 服务器"
	@echo "  client    - 运行客户端示例"
	@echo "  deps      - 安装依赖"
	@echo "  help      - 显示此帮助信息"

# 安装依赖
deps:
	go mod tidy
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# 重新生成 protobuf 代码
proto:
	protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/riva_asr.proto

# 构建所有组件
build:
	go build -o bin/server examples/server_demo/main.go
	go build -o bin/client examples/client_demo/main.go

# 清理构建文件
clean:
	rm -rf bin/
	go clean

# 运行测试
test:
	go test -v ./...

# 启动 mock 服务器
server:
	@echo "启动 Riva ASR Mock 服务器..."
	@echo "服务器地址: localhost:50051"
	@echo "按 Ctrl+C 停止服务器"
	cd examples/server_demo && go run main.go

# 运行客户端示例
client:
	@echo "运行客户端示例..."
	@echo "确保服务器正在运行 (make server)"
	cd examples/client_demo && go run main.go

# 格式化代码
fmt:
	go fmt ./...

# 代码检查
lint:
	golangci-lint run

# 创建发布版本
release: clean build
	@echo "创建发布包..."
	mkdir -p release
	cp -r bin/ release/
	cp README.md release/
	cp -r examples/ release/
	tar -czf release/riva-proxy-go.tar.gz -C release .
	@echo "发布包已创建: release/riva-proxy-go.tar.gz"