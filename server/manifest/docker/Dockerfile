FROM golang:alpine AS builder

WORKDIR /building
COPY ./server /building

RUN go env -w GOPROXY=https://goproxy.cn,direct
RUN go build .

FROM node:20 AS building
WORKDIR /building
COPY ./web /building
RUN npm install -g pnpm@9
RUN pnpm install --frozen-lockfile
RUN pnpm build

FROM alpine:latest

WORKDIR /web-firewall

RUN apk add nftables

COPY --from=builder /building/server /web-firewall/server
COPY ./server/resource /web-firewall/resource
COPY --from=building /building/dist /web-firewall/resource/public/html
COPY ./server/manifest/config /web-firewall/manifest/config 
RUN rm -rf /web-firewall/manifest/config/config.yaml 
RUN mv /web-firewall/manifest/config/config.yaml.docker /web-firewall/manifest/config/config.yaml
COPY ./server/resource/db.sqlite3.bak /web-firewall/manifest/config/db.sqlite3
RUN mkdir -p /web-firewall/default-config && cp /web-firewall/manifest/config/config.yaml /web-firewall/manifest/config/db.sqlite3 /web-firewall/default-config/
COPY ./server/manifest/docker/entrypoint.sh /web-firewall/entrypoint.sh
RUN chmod +x /web-firewall/entrypoint.sh

VOLUME [ "/web-firewall/manifest/config", "/web-firewall/log" ]
ENTRYPOINT ["/web-firewall/entrypoint.sh"]
