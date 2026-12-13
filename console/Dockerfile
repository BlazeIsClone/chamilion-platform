# Build from the repository root (the brand file lives there):
#   docker build -f console/Dockerfile .
# A deployment supplies its own brand as a directory holding brand.json:
#   docker build -f console/Dockerfile --build-context brand=/path/to/brand-dir .
FROM scratch AS brand
COPY config/brand.json /brand.json

FROM node:24-alpine AS build
WORKDIR /app/console
RUN corepack enable
COPY console/package.json console/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY console/ ./
COPY --from=brand /brand.json /app/brand.json
ENV APP_BRAND_FILE=/app/brand.json
RUN pnpm run build

FROM node:24-alpine
WORKDIR /app
ENV NODE_ENV=production PORT=3000
RUN corepack enable
COPY console/package.json console/pnpm-lock.yaml ./
# The server bundle imports its dependencies at runtime instead of inlining them.
RUN pnpm install --prod --frozen-lockfile && rm -rf /root/.cache /root/.local/share/pnpm
COPY --from=build /app/console/dist ./dist
COPY --from=build /app/console/server.mjs ./server.mjs
USER node
EXPOSE 3000
CMD ["node", "server.mjs"]
