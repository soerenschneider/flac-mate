FROM golang:1.26.1 AS build

WORKDIR /src
COPY ./go.mod ./go.sum ./
RUN go mod download

COPY ./ ./

ARG VERSION=dev
ARG COMMIT_HASH

RUN CGO_ENABLED=0 go build -ldflags="-w -X 'github.com/soerenschneider/flac-mate/internal.BuildVersion=${VERSION}' -X 'github.com/soerenschneider/flac-mate/internal.CommitHash=${COMMIT_HASH}'" -o /flac-mate .

# flac-mate shells out to metaflac, so the runtime image needs the flac package.
FROM debian:trixie-slim AS final

LABEL maintainer="soerenschneider"

RUN apt-get update \
    && apt-get install -y --no-install-recommends flac \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --uid 65532 --user-group --no-create-home --shell /usr/sbin/nologin nonroot

USER nonroot:nonroot
COPY --from=build --chown=nonroot:nonroot /flac-mate /flac-mate

ENTRYPOINT ["/flac-mate"]
