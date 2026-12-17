#!/bin/sh
# CVGuru Agent installer for Linux and macOS — run: sh install.sh
set -e
here=$(cd "$(dirname "$0")" && pwd)
case "$(uname -s)-$(uname -m)" in
  Linux-x86_64)            bin=cvguru-linux-amd64 ;;
  Linux-aarch64|Linux-arm64) bin=cvguru-linux-arm64 ;;
  Darwin-x86_64)           bin=cvguru-darwin-amd64 ;;
  Darwin-arm64)            bin=cvguru-darwin-arm64 ;;
  *) echo "Unsupported system: $(uname -sm)"; exit 1 ;;
esac
dest="$HOME/.local/bin"
mkdir -p "$dest"
install -m 755 "$here/$bin" "$dest/cvguru"
[ "$(uname -s)" = Darwin ] && xattr -d com.apple.quarantine "$dest/cvguru" 2>/dev/null || true
case ":$PATH:" in
  *":$dest:"*) ;;
  *) for rc in "$HOME/.bashrc" "$HOME/.zshrc"; do
       [ -f "$rc" ] || [ "$rc" = "$HOME/.zshrc" -a "$(uname -s)" = Darwin ] || continue
       grep -q '.local/bin' "$rc" 2>/dev/null || echo 'export PATH="$HOME/.local/bin:$PATH"' >> "$rc"
     done
     export PATH="$dest:$PATH" ;;
esac
printf "\n  CVGuru Agent installed: %s/cvguru\n\n" "$dest"
printf "  Check for new results every 15 minutes with a desktop notification? [y/N] "
read a </dev/tty || a=n
case "$a" in
  y|Y|yes|j|jah)
    ( crontab -l 2>/dev/null | grep -v 'cvguru watch'; echo "*/15 * * * * $dest/cvguru watch --once --notify >/dev/null 2>&1" ) | crontab -
    echo "  Done (crontab)." ;;
esac
printf "\n  Opening CVGuru Agent…\n"
exec "$dest/cvguru" </dev/tty
