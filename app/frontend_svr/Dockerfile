# 收银台前端：纯静态，nginx:alpine 直接托管
FROM nginx:alpine

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY index.html app.js style.css /var/www/html/

EXPOSE 8088

CMD ["nginx", "-g", "daemon off;"]
