# Go 服务构建
FROM public.ecr.aws/docker/library/golang:1.23-alpine AS builder

WORKDIR /app
ENV GOPROXY=https://goproxy.cn,direct
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /gateway ./cmd/gateway

# 运行镜像
FROM public.ecr.aws/docker/library/alpine:3.19
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=builder /gateway .
COPY web ./web

EXPOSE 8080 50051 50053
CMD ["./gateway"]
