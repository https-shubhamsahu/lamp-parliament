FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
COPY internal internal
COPY web web
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /lamp-parliament .

FROM scratch
COPY --from=build /lamp-parliament /lamp-parliament
EXPOSE 8080/tcp 8080/udp
VOLUME /data
ENTRYPOINT ["/lamp-parliament"]
