# syntax=docker/dockerfile:1
# SPDX-License-Identifier: MIT
#
# The virtual-evse image (ADR 0004): upstream EVerest built from a release
# tag with no patches, the Mosquitto broker and the vevse command. It runs
# `vevse serve` (process backend) by default. Build it from the repository
# root:
#
#   docker build -f image/Dockerfile -t virtual-evse:dev .
#
# EVEREST_VERSION pins the everest-core release tag. EVEREST_CI_VERSION pins
# the everest-ci build kit that everest-core's own CI uses for that release
# (ref_everest_ci in .github/workflows/on_pr.yaml). Bump them together, in a
# pull request that checks docs/upstream.md again (ADR 0012).

ARG EVEREST_CI_VERSION=v1.6.0
ARG EVEREST_VERSION=2026.10.0
# GO_IMAGE builds vevse: the golang image, pinned by digest so that a moved
# tag cannot change the build. Keep it at or above the go line of go.mod,
# and bump tag and digest together.
ARG GO_IMAGE=golang:1.26@sha256:32e4116251cf38ec753a68834050bf4c973d3fd6678ffc02a0d932d1bcd4b0f3

# Stage 1: EVerest, built with the upstream build kit. Only the modules that
# the rendered manager YAML uses are built (render/templates).
FROM ghcr.io/everest/everest-ci/build-kit-base:${EVEREST_CI_VERSION} AS everest
ARG EVEREST_VERSION
ARG EVEREST_MODULES="OCPPmulti;EvseManager;Auth;YetiSimulator;EvManager;SlacSimulator;EnergyNode;EnergyManager;EvseSecurity;PersistentStore;System;EvAPI;ocpp_consumer_API;auth_token_provider_API;evse_manager_consumer_API;generic_error_raiser_API;Evse15118D20;Ev15118;DCSupplySimulator;IMDSimulator;OVMSimulator"
# The same two fixes as everest-core's own .ci/build-kit/docker/Dockerfile:
# the base image ships an edm older than everest-core needs, and sdbus-c++
# needs libsystemd-dev.
RUN python3 -m pip uninstall -y --break-system-packages edm_tool \
 && apt-get update \
 && apt-get -y install --no-install-recommends libsystemd-dev \
 && rm -rf /var/lib/apt/lists/*
RUN git clone --depth 1 --branch "${EVEREST_VERSION}" \
      https://github.com/EVerest/everest-core /src/everest-core
# MinSizeRel is the build type everest-core's own CI gets (CMakeLists.txt
# picks it when tests are on). GCC 12 of the build kit reports a false
# -Warray-bounds in lib/everest/io (mdns.cpp), which that library builds
# with -Werror; the flag keeps it a warning without touching the source
# (ADR 0002). See docs/upstream.md.
RUN cmake -S /src/everest-core -B /build -G Ninja \
      -DCMAKE_BUILD_TYPE=MinSizeRel \
      -DCMAKE_CXX_FLAGS=-Wno-error=array-bounds \
      -DCMAKE_INSTALL_PREFIX=/opt/everest \
      -DBUILD_TESTING=OFF \
      -DEVEREST_BUILD_APPLICATIONS=OFF \
      -DEVEREST_ENABLE_RUN_SCRIPT_GENERATION=OFF \
      -DISO15118_2_GENERATE_AND_INSTALL_CERTIFICATES=OFF \
      "-DEVEREST_INCLUDE_MODULES=${EVEREST_MODULES}" \
 && ninja -C /build install/strip \
 && rm -rf /build

# Stage 2: the vevse command, static, from this repository.
FROM ${GO_IMAGE} AS vevse
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/vevse ./cmd/vevse

# Stage 3: the run image.
FROM ghcr.io/everest/everest-ci/run-env-base:${EVEREST_CI_VERSION}
ARG EVEREST_VERSION
# No licenses label: the image holds our MIT code, EVerest (Apache-2.0),
# Mosquitto (EPL-2.0 or BSD-3-Clause) and the Ubuntu packages of the base,
# each under its own licence.
LABEL org.opencontainers.image.source="https://github.com/evcorehq/virtual-evse" \
      dev.evcore.everest.version="${EVEREST_VERSION}"
# libnss-myhostname resolves every name below .localhost, which the relay
# needs (backend.ErrProxyName). It comes before dns, so no name server gets
# such a name.
RUN apt-get update \
 && apt-get -y install --no-install-recommends iproute2 libcap2-bin \
      libnss-myhostname mosquitto \
 && rm -rf /var/lib/apt/lists/* \
 && sed -i 's/^hosts:.*/hosts: files myhostname dns/' /etc/nsswitch.conf
COPY --from=everest /opt/everest /opt/everest
# The components of the EVSEs and the connectors for OCPP 2.x. EVerest installs
# them only with LIBOCPP_INSTALL_CUSTOM_COMPONENT_CONFIG; this copy keeps the
# cached build.
COPY --from=everest \
     /src/everest-core/lib/everest/ocpp/config/common/component_config/custom \
     /opt/everest/share/everest/modules/OCPP201/component_config/custom
ENV PATH=/opt/everest/bin:${PATH} \
    LD_LIBRARY_PATH=/opt/everest/lib \
    EVEREST_PREFIX=/opt/everest \
    EVEREST_VERSION=${EVEREST_VERSION}
COPY --from=vevse /out/vevse /usr/local/bin/vevse
# For the link between a DC charger and its car, vevse can change the network
# of its container, also as another user than root. It works only where docker
# run has --cap-add NET_ADMIN. Without the e of "+ep" vevse starts elsewhere
# too.
RUN setcap cap_net_admin+p /usr/local/bin/vevse
# One folder per station (vevse serve --data-dir). The API listens on every
# interface of the container, so publish it on the loopback only, for
# example `docker run -p 127.0.0.1:50051:50051`: it has no TLS and no auth.
RUN mkdir -p /var/lib/vevse
EXPOSE 50051
CMD ["vevse", "serve", "--grpc", "0.0.0.0:50051", "--data-dir", "/var/lib/vevse"]
