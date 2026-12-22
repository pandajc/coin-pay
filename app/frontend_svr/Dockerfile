# 收银台前端：Vite 构建静态产物 → nginx:alpine 托管（端口 8088）
FROM node:24-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /var/www/html

EXPOSE 8088

CMD ["nginx", "-g", "daemon off;"]
