#!/usr/bin/env bash
set -e

APP_NAME="scrobbles"
PKG="github.com/mbagusaditya/scrobbles-cli/cmd"
CONFIG_PKG="github.com/mbagusaditya/scrobbles-cli/internal/config"
INSTALL_DIR="$HOME/.local/bin"
CONFIG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/$APP_NAME"
CONFIG_JSON="$CONFIG_DIR/config.json"

echo "==> 1. Syncing XDG configuration (.env -> config.json)..."
mkdir -p "$CONFIG_DIR"

if [ -f ".env" ]; then
    cp .env "$CONFIG_DIR/config.env"
    chmod 600 "$CONFIG_DIR/config.env"

    python3 - "$CONFIG_JSON" <<'PY'
import json, os, sys

cfg_path = sys.argv[1]
env_vars = {}
with open(".env", "r", encoding="utf-8") as f:
    for line in f:
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        k, v = line.split("=", 1)
        env_vars[k.strip()] = v.strip().strip('"').strip("'")

data = {
    "source": "LISTENBRAINZ",
    "listenbrainz": {"username": "", "token": ""},
    "tealfm": {"identifier": "", "pds_url": ""},
    "rocksky": {"identifier": "", "pds_url": ""},
    "lastfm": {"username": "", "api_key": ""}
}

if os.path.exists(cfg_path):
    try:
        with open(cfg_path, "r", encoding="utf-8") as f:
            loaded = json.load(f)
            if isinstance(loaded, dict):
                data.update({k: v for k, v in loaded.items() if k != "source"})
                if loaded.get("source"):
                    data["source"] = loaded["source"]
    except Exception:
        pass

src = env_vars.get("SOURCE") or env_vars.get("SCROBBLE_SOURCE")
if src and not os.path.exists(cfg_path):
    data["source"] = src.upper()

mapping = [
    ("listenbrainz", "username", ("LISTENBRAINZ_USERNAME",)),
    ("listenbrainz", "token", ("LISTENBRAINZ_TOKEN",)),
    ("tealfm", "identifier", ("TEALFM_IDENTIFIER",)),
    ("tealfm", "pds_url", ("TEALFM_PDS_URL",)),
    ("rocksky", "identifier", ("ROCKSKY_IDENTIFIER",)),
    ("rocksky", "pds_url", ("ROCKSKY_PDS_URL",)),
    ("lastfm", "username", ("LASTFM_USERNAME",)),
    ("lastfm", "api_key", ("LASTFM_API_KEY",)),
    ("lastfm", "shared_secret", ("LASTFM_SHARED_SECRET",)),
    ("db", "path", ("LOCAL_DB_PATH",)),
    ("turso", "url", ("TURSO_DATABASE_URL", "DATABASE_URL")),
    ("turso", "auth_token", ("TURSO_AUTH_TOKEN", "DATABASE_AUTH_TOKEN")),
]

for section, field, env_keys in mapping:
    val = ""
    for ek in env_keys:
        if env_vars.get(ek):
            val = env_vars[ek]
            break
    if val:
        data.setdefault(section, {})[field] = val

with open(cfg_path, "w", encoding="utf-8") as f:
    json.dump(data, f, indent=2)
    f.write("\n")
os.chmod(cfg_path, 0o600)
print(f"Synced .env values into {cfg_path}")
PY
elif [ ! -f "$CONFIG_JSON" ]; then
    cat <<EOF > "$CONFIG_JSON"
{
  "source": "LISTENBRAINZ",
  "listenbrainz": {
    "username": "",
    "token": ""
  },
  "tealfm": {
    "identifier": "",
    "pds_url": ""
  },
  "rocksky": {
    "identifier": "",
    "pds_url": ""
  },
  "lastfm": {
    "username": "",
    "api_key": ""
  }
}
EOF
    chmod 600 "$CONFIG_JSON"
    echo "Initialized default configuration at $CONFIG_JSON"
else
    echo "Configuration found at $CONFIG_JSON"
fi

echo "==> 2. Gathering git metadata & compiling..."
VERSION=$(git describe --tags --always 2>/dev/null || echo "dev")
COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_DATE=$(date -u +'%Y-%m-%dT%H:%M:%SZ')

mkdir -p "$INSTALL_DIR"

go build -ldflags=" \
  -s -w \
  -X '${PKG}.Version=${VERSION}' \
  -X '${PKG}.GitCommit=${COMMIT}' \
  -X '${PKG}.BuildDate=${BUILD_DATE}' \
  -X '${CONFIG_PKG}.AppEnvironment=production'" \
  -o "$INSTALL_DIR/$APP_NAME" main.go

echo "Binary built successfully at: $INSTALL_DIR/$APP_NAME"

echo "==> 3. Checking PATH environment..."
case ":$PATH:" in
    *":$INSTALL_DIR:"*) ;;
    *)
        echo "Note: $INSTALL_DIR is not in your \$PATH."
        echo "Add the following line to ~/.bashrc or ~/.zshrc:"
        echo "  export PATH=\"\$HOME/.local/bin:\$PATH\""
        ;;
esac

echo "==> Done! Run: $APP_NAME version"
