# Paths
ZIG			?= zig
GO			?= go
OUT_DIR		?= out

# Targets
ARCHS		?= amd64 arm64 loongarch64 riscv64

ZIG_TARGET_amd64		:= x86_64-linux-musl
GOOS_amd64				:= linux
GOARCH_amd64			:= amd64

ZIG_TARGET_arm64		:= aarch64-linux-musl
GOOS_arm64				:= linux
GOARCH_arm64			:= arm64

ZIG_TARGET_loongarch64	:= loongarch64-linux-musl
GOOS_loongarch64		:= linux
GOARCH_loongarch64		:= loong64

ZIG_TARGET_riscv64		:= riscv64-linux-musl
GOOS_riscv64			:= linux
GOARCH_riscv64			:= riscv64

# GO options
TAGS			:= goolm,cgolottie,nomsteams,nozulip,nowhatsappmulti,novk,nomattermost,nomastodon,norocketchat,nostoat,nofluxer,nonctalk,noslack,nomumble
EXTLDFLAGS		:= -static -Wl,--gc-sections -flto
LDFLAGS			:= -linkmode external -extldflags '$(EXTLDFLAGS)' -w
LDFLAGS			+= -X github.com/matterbridge-org/matterbridge/version.GitHash=$(shell git log --pretty=format:'%h' -n 1)
CGO_CFLAGS		:= -flto -ffunction-sections -fdata-sections -O3
# Note: addressing with compile errors from github.com/Benau/go_rlottie by including headers
CGO_CXXFLAGS	:= $(CGO_CFLAGS) -std=c++17 -include functional -include iterator -include memory

.PHONY: default all clean $(addprefix build-,$(ARCHS))
ALL_TARGETS		:= $(addprefix build-,$(ARCHS)) $(OUT_DIR)/matterbridge.toml
default: build-amd64 $(OUT_DIR)/matterbridge.toml
all: $(ALL_TARGETS)
clean:
	rm -f $(OUT_DIR)

define prepare_arch
CC_$(1) ?= $(ZIG) cc -target $(ZIG_TARGET_$(1))
CXX_$(1) ?= $(ZIG) c++ -target $(ZIG_TARGET_$(1))
endef

$(foreach arch,$(ARCHS),$(eval $(call prepare_arch,$(arch))))

define build_arch
build-$(1):
	@echo "==> Building $$@ ($(ZIG_TARGET_$(1)))"
	@mkdir -p $(OUT_DIR)
	CC="$(CC_$(1))" LD="$(CC_$(1))" CXX="$(CXX_$(1))" \
	CGO_ENABLED=1 CGO_CFLAGS="$(CGO_CFLAGS)" CGO_CXXFLAGS="$(CGO_CXXFLAGS)" \
	GOOS=$(GOOS_$(1)) GOARCH=$(GOARCH_$(1)) \
	$(GO) build \
		-ldflags "$(LDFLAGS)" \
		-tags "$(TAGS)" \
		-o "$(OUT_DIR)/matterbridge.$(1)"
endef

$(foreach arch,$(ARCHS),$(eval $(call build_arch,$(arch))))

$(OUT_DIR)/matterbridge.toml: matterbridge.tpl.toml .env
	@echo "==> Generating configuration file"
	@set -a && eval "$$(yq -p toml -o shell .env)" && set +a && \
	yq '(.. | select(tag == "!!str")) |= envsubst' $< > $@
