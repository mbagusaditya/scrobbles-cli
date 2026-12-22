#!/usr/bin/env sh
set -eu

REPO="mbagusaditya/scrobbles-cli"
BINARY="scrobbles"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"

main() {
    need_cmd curl
    need_cmd tar
    need_cmd mktemp

    os="$(detect_os)"
    arch="$(detect_arch)"

    if [ -n "${VERSION:-}" ]; then
        tag="$VERSION"
    else
        echo "==> Fetching latest release metadata from GitHub..."
        tag="$(fetch_latest_tag)"
    fi

    if [ -z "$tag" ]; then
        err "Failed to determine latest release tag for ${REPO}."
    fi

    # GoReleaser strips leading 'v' for {{ .Version }}
    version="${tag#v}"
    archive="${BINARY}-cli_${version}_${os}_${arch}.tar.gz"
    base_url="https://github.com/${REPO}/releases/download/${tag}"
    archive_url="${base_url}/${archive}"
    checksum_url="${base_url}/checksums.txt"

    tmpdir="$(mktemp -d)"
    trap 'rm -rf "$tmpdir"' EXIT INT TERM

    echo "==> Downloading ${archive} (${tag})..."
    curl -fsSL "$archive_url" -o "${tmpdir}/${archive}" || err "Failed to download ${archive_url}"

    verify_checksum "$tmpdir" "$archive" "$checksum_url"

    echo "==> Extracting binary..."
    tar -xzf "${tmpdir}/${archive}" -C "$tmpdir" "$BINARY" || err "Failed to extract ${BINARY} from ${archive}"

    mkdir -p "$INSTALL_DIR"
    mv "${tmpdir}/${BINARY}" "${INSTALL_DIR}/${BINARY}"
    chmod +x "${INSTALL_DIR}/${BINARY}"

    echo "==> Installed ${BINARY} (${tag}) to ${INSTALL_DIR}/${BINARY}"

    case ":$PATH:" in
        *":${INSTALL_DIR}:"*) ;;
        *)
            echo ""
            echo "Note: ${INSTALL_DIR} is not in your \$PATH."
            echo "Add this line to your shell profile (~/.bashrc, ~/.zshrc, etc.):"
            echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
            ;;
    esac

    echo "==> Done! Run: ${BINARY} version"
}

detect_os() {
    case "$(uname -s)" in
        Linux*)  echo "linux" ;;
        Darwin*) echo "darwin" ;;
        *)       err "Unsupported OS: $(uname -s). For Windows, use scripts/install.ps1." ;;
    esac
}

detect_arch() {
    case "$(uname -m)" in
        x86_64|amd64)  echo "amd64" ;;
        arm64|aarch64) echo "arm64" ;;
        *)             err "Unsupported architecture: $(uname -m)" ;;
    esac
}

fetch_latest_tag() {
    curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
        | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' \
        | head -n 1
}

verify_checksum() {
    dir="$1"
    file="$2"
    url="$3"

    if ! curl -fsSL "$url" -o "${dir}/checksums.txt"; then
        echo "Warning: Could not download checksums.txt, skipping SHA-256 verification."
        return 0
    fi

    expected="$(awk -v f="$file" '$2 == f { print $1 }' "${dir}/checksums.txt" | head -n 1)"
    if [ -z "$expected" ]; then
        echo "Warning: Entry for ${file} not found in checksums.txt, skipping verification."
        return 0
    fi

    if command -v sha256sum >/dev/null 2>&1; then
        actual="$(sha256sum "${dir}/${file}" | awk '{ print $1 }')"
    elif command -v shasum >/dev/null 2>&1; then
        actual="$(shasum -a 256 "${dir}/${file}" | awk '{ print $1 }')"
    else
        echo "Warning: Neither sha256sum nor shasum found, skipping SHA-256 verification."
        return 0
    fi

    if [ "$expected" != "$actual" ]; then
        err "SHA-256 checksum mismatch for ${file}! Expected ${expected}, got ${actual}."
    fi

    echo "==> SHA-256 checksum verified."
}

need_cmd() {
    if ! command -v "$1" >/dev/null 2>&1; then
        err "Required command not found: $1"
    fi
}

err() {
    echo "Error: $1" >&2
    exit 1
}

main "$@"
