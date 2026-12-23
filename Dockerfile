FROM registry.cn-hangzhou.aliyuncs.com/alidock_svc/alpine:latest

ARG BUILDARCH
WORKDIR /app
RUN apk add --no-cache tzdata \
    && addgroup -S app && adduser -S app -G app \
    && mkdir -p /app/data \
    && chown -R app:app /app
COPY ./${BUILDARCH}/release /app/
RUN chown -R app:app /app
VOLUME /app/data

ENV RUSTDESK_API_RUN_USER=app
EXPOSE 21114
CMD ["./apimain"]
