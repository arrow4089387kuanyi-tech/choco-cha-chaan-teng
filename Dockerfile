# Stage 1: Build Frontend (Vite + React)
FROM node:18-alpine AS frontend-builder
WORKDIR /app
COPY frontend/package*.json ./
RUN npm install
COPY frontend/ ./
RUN npm run build

# Stage 2: Build Backend (Go)
FROM golang:1.23-alpine AS backend-builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -v -o server ./cmd/api

# Stage 3: Final Production Image
FROM alpine:3.19
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Taipei

WORKDIR /app

# 把編譯好的 Go 執行檔拿過來
COPY --from=backend-builder /app/server /server

# 把舊的 static 拿過來（例如 admin.html 放這，如果有的話）
COPY --from=backend-builder /app/static /app/static

# 把新的 React 前端拿過來，覆蓋 index.html 與加入 assets
COPY --from=frontend-builder /app/dist /app/static

EXPOSE 8080

RUN adduser -D -u 1001 appuser
USER appuser

CMD ["/server"]
