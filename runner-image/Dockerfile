# syntax=docker/dockerfile:1
# The Lentera sandbox image: one image for all course languages.
# Build it with runner-image/build.sh. See runner-image/README.md.

ARG GO_IMAGE=golang:1.27-trixie
ARG PYTHON_IMAGE=python:3.14-slim-trixie
ARG NODE_IMAGE=node:24-trixie-slim

FROM ${PYTHON_IMAGE} AS python
ARG PYTEST_VERSION=9.2.0
# Two HTTP clients lessons have async tests (@pytest.mark.asyncio).
ARG PYTEST_ASYNCIO_VERSION=1.5.0
ARG RUFF_VERSION=0.17.7
# The pandas and polars lessons need these. The versions match the venv that
# passed the offline check of the course material.
ARG PANDAS_VERSION=3.1.2
ARG NUMPY_VERSION=2.5.5
ARG POLARS_VERSION=2.2.0
ARG PYARROW_VERSION=26.0.1
# The optional "ca" secret is a CA bundle for a TLS proxy. It is not kept in the image.
RUN --mount=type=secret,id=ca,required=false \
    if [ -f /run/secrets/ca ]; then export PIP_CERT=/run/secrets/ca; fi; \
    pip install --no-cache-dir --root-user-action=ignore "pytest==${PYTEST_VERSION}" "pytest-asyncio==${PYTEST_ASYNCIO_VERSION}" "ruff==${RUFF_VERSION}" \
       "pandas==${PANDAS_VERSION}" "numpy==${NUMPY_VERSION}" "polars==${POLARS_VERSION}" "pyarrow==${PYARROW_VERSION}"

FROM ${NODE_IMAGE} AS node
ARG TSX_VERSION=4.23.16
ARG TYPESCRIPT_VERSION=7.0.2
ARG PRETTIER_VERSION=3.10.2
# tsc --types node needs the Node types (TypeScript lessons).
ARG TYPES_NODE_VERSION=26.6.11
# Two HTTP clients lessons import zod. The version matches the offline check.
ARG ZOD_VERSION=4.6.7
RUN --mount=type=secret,id=ca,required=false \
    if [ -f /run/secrets/ca ]; then export NODE_EXTRA_CA_CERTS=/run/secrets/ca; fi; \
    npm install --global --no-fund --no-audit "tsx@${TSX_VERSION}" "typescript@${TYPESCRIPT_VERSION}" \
       "prettier@${PRETTIER_VERSION}" "@types/node@${TYPES_NODE_VERSION}" "zod@${ZOD_VERSION}" \
    && npm cache clean --force

# The egress proxy of the network sandbox (LEN-071). It uses only the
# standard library, so the build needs no module download.
FROM ${GO_IMAGE} AS proxy
COPY proxy/main.go proxy/learnhttp.go /src/
RUN cd /src && go mod init lentera-proxy && CGO_ENABLED=0 go build -trimpath -o /lentera-proxy .

# The modules of the Laravel for Go and Eino lessons (LEN-075). The sandbox
# has no network, so the image holds them. gomod/go.sum pins every module.
FROM ${GO_IMAGE} AS gomod
COPY gomod/ /src/
RUN --mount=type=secret,id=ca,required=false \
    if [ -f /run/secrets/ca ]; then export SSL_CERT_FILE=/run/secrets/ca; fi; \
    cd /src && GOMODCACHE=/opt/gomod GOFLAGS=-mod=readonly go list -deps -test ./... > /dev/null \
    && find /opt/gomod/cache/download -name '*.zip' -delete

FROM ${GO_IMAGE}
# The Go image already has gcc, libc6-dev, make, procps and util-linux (prlimit, setsid).
# APT_PACKAGES can be empty only where the Debian mirror is not reachable.
ARG APT_PACKAGES="sqlite3"
RUN if [ -n "${APT_PACKAGES}" ]; then \
      apt-get update && apt-get install -y --no-install-recommends ${APT_PACKAGES} \
      && rm -rf /var/lib/apt/lists/*; \
    fi

COPY --from=node /usr/local/lib/node_modules /usr/local/lib/node_modules
COPY --from=node /usr/local/bin/ /usr/local/bin/
# Node and tsc look for node_modules in the parent folders of /work/<run>, so
# this link gives every run the global tsx, typescript, zod and @types/node.
# It is not in /work: the kernel does not follow a link in a sticky folder
# that another user owns (fs.protected_symlinks).
RUN ln -s /usr/local/lib/node_modules /node_modules

COPY --from=python /usr/local/lib/python3.14 /usr/local/lib/python3.14
COPY --from=python /usr/local/lib/libpython3.14.so.1.0 /usr/local/lib/
# ruff formats Python code for the Format button of the editor.
COPY --from=python /usr/local/bin/python3.14 /usr/local/bin/pytest /usr/local/bin/ruff /usr/local/bin/
RUN ln -s python3.14 /usr/local/bin/python3 && ln -s python3.14 /usr/local/bin/python \
    && sed -i '1s|.*|#!/usr/local/bin/python3.14|' /usr/local/bin/pytest \
    && ldconfig

# munit (MIT) at a fixed commit, for the C lessons.
ARG MUNIT_COMMIT=fbbdf1467eb0d04a6ee465def2e529e4c87f2118
ADD https://raw.githubusercontent.com/nemequ/munit/${MUNIT_COMMIT}/munit.h /usr/local/include/munit.h
ADD https://raw.githubusercontent.com/nemequ/munit/${MUNIT_COMMIT}/munit.c /usr/local/include/munit.c
RUN chmod 0644 /usr/local/include/munit.h /usr/local/include/munit.c

# Course helper files (unit_test.js, unit_test.ts and others). build.sh copies
# them from materials/ on the owner's machine. The folder in git is empty.
COPY helpers/ /opt/lentera/helpers/
COPY sandbox-init lentera-run lentera-python /usr/local/bin/
# The Python HTTP clients lessons import pyodide.http (pyfetch) and run in the
# browser with Pyodide; the sandbox has a small stand-in.
COPY python/pyodide/ /usr/local/lib/python3.14/site-packages/pyodide/
COPY --from=proxy /lentera-proxy /usr/local/bin/lentera-proxy
# The proxy answers https://api.lentera.test with the mock of the HTTP clients
# API (LEN-084). Its certificate comes from a CA made here. The CA key is not
# kept, and only the proxy user (65534) can read the key of the certificate.
RUN lentera-proxy -gen-tls /opt/lentera/proxy -mock api.lentera.test \
    && cp /opt/lentera/proxy/ca.crt /usr/local/share/ca-certificates/lentera-sandbox.crt \
    && update-ca-certificates \
    && chown 65534:65534 /opt/lentera/proxy/tls.key && chmod 0400 /opt/lentera/proxy/tls.key
COPY --from=gomod /opt/gomod /opt/gomod
COPY gomod/go.mod gomod/go.sum gomod/warm.go /opt/lentera/gomod/

# The sandbox has no network, so all tools work offline. The Go build cache
# is made here one time, with the framework packages of the Laravel for Go
# and Eino lessons. sandbox-init links it into the tmpfs at start.
ENV GOTOOLCHAIN=local \
    GOPROXY=off \
    GOFLAGS=-mod=mod \
    GOMODCACHE=/opt/gomod \
    GOTELEMETRY=off \
    GOCACHE=/tmp/gocache \
    GOPATH=/tmp/gopath \
    HOME=/tmp/home \
    PYTHONDONTWRITEBYTECODE=1 \
    PIP_NO_INDEX=1 \
    NPM_CONFIG_OFFLINE=true \
    NODE_PATH=/usr/local/lib/node_modules \
    NODE_EXTRA_CA_CERTS=/usr/local/share/ca-certificates/lentera-sandbox.crt
RUN mkdir -p /tmp/warm && cd /tmp/warm \
    && printf 'package main\n\nimport "fmt"\n\nfunc main() { fmt.Println("ok") }\n' > main.go \
    && printf 'package main\n\nimport "testing"\n\nfunc TestOK(t *testing.T) {}\n' > main_test.go \
    && go mod init warm && go vet ./... && go test ./... && go build -o /dev/null . \
    && mkdir /tmp/warm/lesson && cd /tmp/warm/lesson \
    && cp /opt/lentera/gomod/go.mod /opt/lentera/gomod/go.sum . \
    && printf 'package main\n\nfunc main() {}\n' > main.go \
    && cat /opt/lentera/gomod/warm.go | sed 's/^package lesson/package main/' > warm.go \
    && printf 'package main\n\nimport "testing"\n\nfunc TestOK(t *testing.T) {}\n' > main_test.go \
    && go vet ./... && go test ./... \
    && mv /tmp/gocache /opt/gocache && echo 4102444800 > /opt/gocache/trim.txt \
    && rm -rf /tmp/warm /tmp/gopath /tmp/home

RUN useradd --uid 10001 --no-create-home --home-dir /tmp/home --shell /bin/sh runner
USER runner
WORKDIR /work
ENTRYPOINT ["/usr/local/bin/sandbox-init"]
CMD ["sleep", "infinity"]
