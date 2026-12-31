#!/bin/sh
# Miora installer for macOS and Linux.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/ywxzm03/Miora/main/scripts/install.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/ywxzm03/Miora/main/scripts/install.sh | sh -s -- --version v0.1.0
#   curl -fsSL https://raw.githubusercontent.com/ywxzm03/Miora/main/scripts/install.sh | sh -s -- --uninstall
#
# Environment variables:
#   MIORA_VERSION      Release tag to install (e.g. v0.1.0); defaults to latest GitHub release
#   MIORA_INSTALL_DIR  Override install directory (macOS: /Applications, Linux: ~/.local/miora.app)
#   MIORA_REPO         Override GitHub repository (default: ywxzm03/Miora)
set -eu

REPO="${MIORA_REPO:-ywxzm03/Miora}"
APP_NAME="Miora"
SLUG="miora"
VERSION="${MIORA_VERSION:-}"
ACTION="install"

WORK_DIR=""
MOUNT_DIR=""

log() {
	printf '%s\n' "$*"
}

fail() {
	printf 'install.sh: %s\n' "$*" >&2
	exit 1
}

cleanup() {
	if [ -n "$MOUNT_DIR" ] && [ -d "$MOUNT_DIR" ]; then
		hdiutil detach "$MOUNT_DIR" -quiet >/dev/null 2>&1 || hdiutil detach "$MOUNT_DIR" -force -quiet >/dev/null 2>&1 || true
	fi
	if [ -n "$WORK_DIR" ] && [ -d "$WORK_DIR" ]; then
		rm -rf "$WORK_DIR"
	fi
}

usage() {
	cat <<EOF
Usage: sh install.sh [OPTIONS]

Install or uninstall $APP_NAME on macOS and Linux.

Options:
  -v, --version TAG   Install a specific release tag (e.g. v0.1.0)
      --uninstall     Uninstall $APP_NAME (keeps user settings and notes)
  -h, --help          Show this help message
EOF
}

parse_args() {
	while [ $# -gt 0 ]; do
		case "$1" in
		-v | --version)
			[ $# -ge 2 ] || fail "$1 requires a tag argument"
			VERSION="$2"
			shift 2
			;;
		--version=*)
			VERSION="${1#--version=}"
			shift
			;;
		--uninstall)
			ACTION="uninstall"
			shift
			;;
		-h | --help)
			usage
			exit 0
			;;
		*)
			fail "unknown option: $1 (use --help for usage)"
			;;
		esac
	done
}

detect_os() {
	case "$(uname -s)" in
	Darwin) printf 'darwin' ;;
	Linux) printf 'linux' ;;
	*) fail "unsupported operating system: $(uname -s)" ;;
	esac
}

detect_arch() {
	os="$1"
	arch="$(uname -m)"
	# Apple Silicon 上若在 Rosetta 转译环境中执行，优先安装原生 arm64 包
	if [ "$os" = "darwin" ] && [ "$arch" = "x86_64" ]; then
		if [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" = "1" ]; then
			arch="arm64"
		fi
	fi
	case "$arch" in
	arm64 | aarch64) printf 'arm64' ;;
	x86_64 | amd64) printf 'amd64' ;;
	*) fail "unsupported CPU architecture: $arch" ;;
	esac
}

http_get() {
	url="$1"
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL -H "User-Agent: Miora-Installer" "$url"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO- --header="User-Agent: Miora-Installer" "$url"
	else
		fail "curl or wget is required"
	fi
}

http_download() {
	url="$1"
	dest="$2"
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --retry 3 -H "User-Agent: Miora-Installer" -o "$dest" "$url"
	elif command -v wget >/dev/null 2>&1; then
		wget -q --tries=3 --header="User-Agent: Miora-Installer" -O "$dest" "$url"
	else
		fail "curl or wget is required"
	fi
}

resolve_tag() {
	if [ -n "$VERSION" ]; then
		case "$VERSION" in
		v*) printf '%s' "$VERSION" ;;
		*) printf 'v%s' "$VERSION" ;;
		esac
		return
	fi

	api_url="https://api.github.com/repos/$REPO/releases/latest"
	json="$(http_get "$api_url" 2>/dev/null || true)"
	if [ -z "$json" ]; then
		fail "failed to fetch latest release from https://github.com/$REPO/releases (is a release published yet?)"
	fi
	tag="$(printf '%s\n' "$json" | sed -n 's/^[[:space:]]*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
	[ -n "$tag" ] || fail "no published release found in $REPO"
	printf '%s' "$tag"
}

sha256_file() {
	file="$1"
	if command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$file" | awk '{print $1}'
	elif command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$file" | awk '{print $1}'
	elif command -v openssl >/dev/null 2>&1; then
		openssl dgst -sha256 "$file" | awk '{print $NF}'
	else
		fail "shasum, sha256sum, or openssl is required to verify download integrity"
	fi
}

verify_checksum() {
	sums_file="$1"
	asset_name="$2"
	asset_path="$3"

	expected="$(awk -v name="$asset_name" '{
		f = $2
		sub(/^\*/, "", f)
		if (f == name) { print $1; exit }
	}' "$sums_file")"
	[ -n "$expected" ] || fail "checksum entry for $asset_name not found in SHA256SUMS.txt"

	actual="$(sha256_file "$asset_path")"
	if [ "$(printf '%s' "$actual" | tr 'A-F' 'a-f')" != "$(printf '%s' "$expected" | tr 'A-F' 'a-f')" ]; then
		fail "SHA-256 mismatch for $asset_name (expected $expected, got $actual)"
	fi
}

install_macos() {
	dmg_path="$1"
	install_dir="${MIORA_INSTALL_DIR:-/Applications}"

	if [ -z "${MIORA_INSTALL_DIR:-}" ] && [ ! -w "$install_dir" ]; then
		install_dir="$HOME/Applications"
	fi
	mkdir -p "$install_dir"

	MOUNT_DIR="$WORK_DIR/mnt"
	mkdir -p "$MOUNT_DIR"
	hdiutil attach "$dmg_path" -nobrowse -readonly -mountpoint "$MOUNT_DIR" -quiet ||
		fail "failed to mount $dmg_path"

	src_app="$MOUNT_DIR/$APP_NAME.app"
	[ -d "$src_app" ] || fail "$APP_NAME.app not found inside disk image"

	dest_app="$install_dir/$APP_NAME.app"
	staging_app="$install_dir/.$APP_NAME.app.install.$$"
	rm -rf "$staging_app"
	ditto "$src_app" "$staging_app"

	# Release 构建使用 ad-hoc 签名，移除隔离属性以免首次启动被 Gatekeeper 拦截
	xattr -dr com.apple.quarantine "$staging_app" >/dev/null 2>&1 || true

	if [ -d "$dest_app" ]; then
		rm -rf "$dest_app"
	fi
	mv "$staging_app" "$dest_app"

	# 刷新 Launch Services 缓存，确保访达立即识别已更新的文件类型关联
	lsregister="/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"
	if [ -x "$lsregister" ]; then
		"$lsregister" -f "$dest_app" >/dev/null 2>&1 || true
	fi

	hdiutil detach "$MOUNT_DIR" -quiet >/dev/null 2>&1 || true
	MOUNT_DIR=""

	log "Installed $APP_NAME to $dest_app"
	log "Open it from Applications or run: open \"$dest_app\""
}

uninstall_macos() {
	removed=0
	for dir in "${MIORA_INSTALL_DIR:-}" /Applications "$HOME/Applications"; do
		[ -n "$dir" ] || continue
		target="$dir/$APP_NAME.app"
		if [ -d "$target" ]; then
			rm -rf "$target"
			log "Removed $target"
			removed=1
		fi
	done
	if [ "$removed" -eq 0 ]; then
		log "$APP_NAME is not installed"
	fi
}

install_linux() {
	archive="$1"
	[ "$(id -u)" != 0 ] || fail "run this installer as your normal user, not root"

	app_dir="${MIORA_INSTALL_DIR:-$HOME/.local/$SLUG.app}"
	bin_dir="$HOME/.local/bin"
	data_home="${XDG_DATA_HOME:-$HOME/.local/share}"
	desktop_file="$data_home/applications/$SLUG.desktop"

	tar -tzf "$archive" >"$WORK_DIR/names" 2>/dev/null || fail "invalid .tar.gz archive"
	if grep -Eq '^/|(^|/)\.\.(/|$)' "$WORK_DIR/names"; then
		fail "archive contains unsafe paths"
	fi

	parent_dir="$(dirname "$app_dir")"
	mkdir -p "$parent_dir"
	staging="$parent_dir/.$SLUG.app.install.$$"
	rm -rf "$staging"
	mkdir -p "$staging"
	tar -xzf "$archive" -C "$staging"
	[ -f "$staging/$SLUG" ] && [ -x "$staging/$SLUG" ] || fail "archive does not contain executable $SLUG"

	rm -rf "$app_dir"
	mv "$staging" "$app_dir"

	mkdir -p "$bin_dir"
	ln -sf "$app_dir/$SLUG" "$bin_dir/$SLUG"

	if [ -f "$app_dir/$SLUG.xml" ]; then
		mkdir -p "$data_home/mime/packages"
		cp "$app_dir/$SLUG.xml" "$data_home/mime/packages/$SLUG.xml"
		if command -v update-mime-database >/dev/null 2>&1; then
			update-mime-database "$data_home/mime" >/dev/null 2>&1 || true
		fi
	fi

	if [ -f "$app_dir/$SLUG.desktop" ]; then
		mkdir -p "$data_home/applications"
		while IFS= read -r line || [ -n "$line" ]; do
			case "$line" in
			"Exec=$SLUG" | "Exec=$SLUG "*)
				line="Exec=\"$app_dir/$SLUG\"${line#"Exec=$SLUG"}"
				;;
			"Icon=$SLUG")
				if [ -f "$app_dir/$SLUG.png" ]; then
					line="Icon=$app_dir/$SLUG.png"
				fi
				;;
			esac
			printf '%s\n' "$line"
		done <"$app_dir/$SLUG.desktop" >"$desktop_file"
		if command -v update-desktop-database >/dev/null 2>&1; then
			update-desktop-database "$data_home/applications" >/dev/null 2>&1 || true
		fi
	fi

	log "Installed $APP_NAME to $app_dir"
	case ":${PATH:-}:" in
	*":$bin_dir:"*)
		log "Run '$SLUG' from your terminal or open $APP_NAME from the applications menu"
		;;
	*)
		log "Open $APP_NAME from the applications menu, or add $bin_dir to your PATH to run '$SLUG'"
		;;
	esac
}

uninstall_linux() {
	app_dir="${MIORA_INSTALL_DIR:-$HOME/.local/$SLUG.app}"
	bin_link="$HOME/.local/bin/$SLUG"
	data_home="${XDG_DATA_HOME:-$HOME/.local/share}"
	desktop_file="$data_home/applications/$SLUG.desktop"
	mime_file="$data_home/mime/packages/$SLUG.xml"

	rm -rf "$app_dir"
	if [ -L "$bin_link" ]; then
		rm -f "$bin_link"
	fi
	rm -f "$desktop_file" "$mime_file"
	if command -v update-desktop-database >/dev/null 2>&1; then
		update-desktop-database "$data_home/applications" >/dev/null 2>&1 || true
	fi
	if [ -d "$data_home/mime/packages" ] && command -v update-mime-database >/dev/null 2>&1; then
		update-mime-database "$data_home/mime" >/dev/null 2>&1 || true
	fi
	log "Uninstalled $APP_NAME (settings and documents were kept)"
}

main() {
	parse_args "$@"
	os="$(detect_os)"

	if [ "$ACTION" = "uninstall" ]; then
		if [ "$os" = "darwin" ]; then
			uninstall_macos
		else
			uninstall_linux
		fi
		return
	fi

	arch="$(detect_arch "$os")"
	tag="$(resolve_tag)"
	ver="${tag#v}"

	if [ "$os" = "darwin" ]; then
		asset="$SLUG-$ver-$arch.dmg"
	else
		asset="$SLUG-$ver-linux-$arch.tar.gz"
	fi

	WORK_DIR="$(mktemp -d)"
	trap cleanup EXIT
	trap 'exit 1' HUP INT TERM

	base_url="https://github.com/$REPO/releases/download/$tag"
	asset_path="$WORK_DIR/$asset"
	sums_path="$WORK_DIR/SHA256SUMS.txt"

	log "Downloading $APP_NAME $tag ($os/$arch)..."
	http_download "$base_url/$asset" "$asset_path" ||
		fail "failed to download $base_url/$asset"
	http_download "$base_url/SHA256SUMS.txt" "$sums_path" ||
		fail "failed to download $base_url/SHA256SUMS.txt"

	verify_checksum "$sums_path" "$asset" "$asset_path"

	if [ "$os" = "darwin" ]; then
		install_macos "$asset_path"
	else
		install_linux "$asset_path"
	fi
}

main "$@"
