FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# cleanup: dọn dữ liệu mồ côi, chạy tay (docs/production.md)
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/api ./cmd/cleanup

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
# tzdata: giờ trả về và thống kê theo ngày dùng múi giờ máy (TZ trong docker-compose.yml)
RUN apk add --no-cache tzdata
COPY --from=build /out/ /usr/local/bin/
RUN mkdir -p /data/uploads && chown nobody:nobody /data/uploads
USER nobody
EXPOSE 8080
CMD ["api"]
