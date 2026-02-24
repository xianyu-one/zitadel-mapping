# 第一阶段：编译
FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY main.go ./
# 静态编译以防在 scratch 镜像中缺少 CGO 依赖
RUN go mod init webhook-server && \
    go mod tidy && \
    CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o webhook-server .

# 第二阶段：运行环境 (使用超轻量的 alpine)
FROM scratch
WORKDIR /app
COPY --from=builder /app/webhook-server .

EXPOSE 8081
CMD ["./webhook-server"]