FROM node:22-alpine@sha256:1314fb30ec37592d5845e5a160d522c0e680972aa534549940b8d73bde88481a AS build
WORKDIR /web
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
# Vite ghi địa chỉ API vào file JS lúc build: đổi VITE_API_URL thì build lại (docker compose up -d --build web)
ARG VITE_API_URL
# không bắt buộc: AI demo_web.py cho trang Camera nhận diện, link tải app cho mã QR ở kiosk
ARG VITE_AI_URL
ARG VITE_APP_DOWNLOAD_URL
ARG PBL4_ENV=development
RUN npm run build

FROM nginx:stable-alpine@sha256:3bc3836dc0be3b811f238210360bf8e7ca8a2d0effdae46160bf1f3578710051
# /stores -> /stores/: chuyển hướng tương đối để giữ host:cổng trình duyệt đang dùng
RUN echo 'absolute_redirect off;' > /etc/nginx/conf.d/redirect.conf
COPY --from=build /web/dist /usr/share/nginx/html
