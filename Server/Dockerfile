FROM golang:1.26-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# cleanup: dọn dữ liệu mồ côi, chạy tay (docs/production.md)
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/api ./cmd/cleanup

FROM alpine:3.22@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f
# tzdata: giờ trả về và thống kê theo ngày dùng múi giờ máy (TZ trong docker-compose.yml)
RUN apk add --no-cache tzdata
COPY --from=build /out/ /usr/local/bin/
RUN mkdir -p /data/uploads && chown nobody:nobody /data/uploads
USER nobody
EXPOSE 8080
CMD ["api"]
