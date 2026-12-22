# Build stage
FROM golang:1.25-bookworm AS builder

# FFmpeg dev библиотеки + pkg-config для CGO
RUN apt-get update && apt-get install -y \
    git \
    pkg-config \
    libjpeg-dev \
    libavcodec-dev \
    libavutil-dev \
    libswscale-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /build

COPY src/go.mod src/go.sum ./

RUN --mount=type=secret,id=gl_registry_token,env=GL_AUTH_TOKEN \
    git config --global url."https://oauth2:${GL_AUTH_TOKEN}@slab.k-telecom.org/".insteadOf "https://slab.k-telecom.org/" && \
    go mod download

COPY src/ ./

# RUN CGO_ENABLED=1 GOOS=linux go build \
#     -ldflags="-s -w" \ 
#     -o /build/bin/rtsp_reader .

RUN CGO_ENABLED=1 GOOS=linux go build -o /build/reader_rtsp .

FROM debian:bookworm-slim

# ffmpeg подтянет нужные runtime библиотеки
RUN apt-get update && apt-get install -y \
    ffmpeg \
    ca-certificates \
    netcat-openbsd \
    && rm -rf /var/lib/apt/lists/* \
    && apt-get clean

WORKDIR /reader_rtsp

COPY --from=builder /build/reader_rtsp /reader_rtsp/reader_rtsp

CMD ["/reader_rtsp/reader_rtsp"]