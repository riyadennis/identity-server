# Keep in sync with the `go` directive in go.mod (must be >= that version).
ARG GO_VERSION=1.26
FROM golang:${GO_VERSION} AS builder
WORKDIR /identity

# Download modules first so they are cached until go.mod/go.sum change.
COPY go.mod go.sum ./
RUN go mod download

# Copy local code to the container image.
COPY . ./

RUN CGO_ENABLED=0 GOOS=linux go build -mod=readonly -v -o server ./app/main.go

FROM ubuntu:22.04

RUN apt-get update && \
    groupadd web && \
    useradd -ms /bin/bash webuser -g web && \
    mkdir -p /home/webuser; chown -R webuser:web /home/webuser && \
    mkdir -p /var/folders; chown -R webuser:web /var/folders && \
    mkdir -p /var/keys; chown -R webuser:web /var/keys && \
    apt-get -yq --no-install-recommends install \
    language-pack-en-base \
    software-properties-common && \
    locale-gen en_US.UTF-8 && \
    apt-get clean && \
    rm -rf /var/lib/apt/lists/*

ENV LANG=en_US.UTF-8
ENV LANGUAGE=en_US:en
ENV LC_ALL=en_US.UTF-8

# Defaults for running in Kubernetes; all can be overridden at runtime.
# KEY_PATH is a prefix (keep the trailing slash): the server reads
# ${KEY_PATH}private.pem and ${KEY_PATH}public.pem, normally from a mounted Secret.
# Without a mount, /var/keys is writable by webuser and a key pair is generated on first login.
ENV REST_PORT=8090
ENV KEY_PATH=/var/keys/
ENV MIGRATION_PATH=/home/webuser/migrations

USER webuser
WORKDIR /home/webuser
# Copy the binary to the production image from the builder stage.
COPY --from=builder --chown=root:root --chmod=755  /identity/server /home/webuser/server
COPY --from=builder --chown=root:root --chmod=755  /identity/migrations /home/webuser/migrations

EXPOSE 8090

# Run the web service on container startup.
CMD ["/home/webuser/server","false"]
