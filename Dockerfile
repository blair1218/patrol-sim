# syntax=docker/dockerfile:1

# 构建阶段：编译 Go 后端静态二进制
FROM golang:1.27-alpine AS builder

WORKDIR /src/backend
COPY backend/go.mod ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/server .

# 运行阶段：只保留二进制和前端静态资源
FROM alpine:3.20

WORKDIR /app/backend
COPY --from=builder /out/server /app/backend/server
COPY frontend/ /app/frontend/

ENV PORT=8080
EXPOSE 8080

CMD ["/app/backend/server"]
