FROM node:22-alpine@sha256:83d923b3c7447fd998cbada9d918d67f64efc7375a104f4ce681f0e8cd496400 AS build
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

FROM nginx:stable-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce
# absolute_redirect off: /stores -> /stores/ chuyển hướng tương đối để giữ host:cổng trình duyệt đang dùng.
# Header bảo mật (ASVS 3.4): CSP chặn script lạ nằm trong <meta> của từng trang (vite.config.js), ở đây là phần <meta> không làm được.
RUN printf '%s\n' \
    'absolute_redirect off;' \
    'server_tokens off;' \
    'add_header X-Content-Type-Options nosniff always;' \
    'add_header X-Frame-Options DENY always;' \
    'add_header Referrer-Policy no-referrer always;' \
    "add_header Content-Security-Policy \"frame-ancestors 'none'\" always;" > /etc/nginx/conf.d/pbl4.conf
COPY --from=build /web/dist /usr/share/nginx/html
