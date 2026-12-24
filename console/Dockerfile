# Build stage — pinned to the builder platform so the Vite build (arch-independent
# JS) runs natively instead of under QEMU when building multi-arch images.
FROM --platform=$BUILDPLATFORM node:20-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
# Playwright is a devDependency for host e2e. Skip the browser download in this
# image build; the published stage only ships Vite's dist.
ENV PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1
RUN npm ci
COPY . .
RUN npm run build

# Runtime stage — nginx:alpine is multi-arch, so this layer is per-target-arch.
FROM nginx:1.27-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html
COPY LICENSE NOTICE THIRD_PARTY_LICENSES.md TRADEMARKS.md /licenses/simulith/
EXPOSE 8080
