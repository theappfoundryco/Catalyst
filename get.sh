#!/bin/sh
# One-line install: downloads the newest release for this machine, checks it, and puts it in ~/.local/bin.
#   curl -fsSL https://raw.githubusercontent.com/theappfoundryco/catalyst/main/get.sh | sh
# Nothing else is needed: no Python, no git, no Xcode. On a Mac the desktop Kit app goes in ~/Applications, where
# it waits until it is shown from Catalyst's home screen. Nothing else outside ~/.local/bin changes without asking.
# At a terminal it opens Catalyst when it finishes. In a script or CI it only installs.
# Environment: CATALYST_DIR (folder, default ~/.local/bin), CATALYST_VERSION (for example v0.1.0, default the newest),
#              CATALYST_BASE (another download address, for testing), CATALYST_NO_OPEN (any value: install without opening)
set -eu
REPO="theappfoundryco/catalyst"
DIR="${CATALYST_DIR:-$HOME/.local/bin}"

# The same marks, colours and spinner as Catalyst itself, so the install looks like the program it installs.
if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
  E=$(printf '\033')
  G="$E[32m" RD="$E[31m" D="$E[2m" B="$E[1m" R="$E[0m" CY="$E[36m" BLUE="$E[38;5;75m" GREY="$E[38;5;240m"
  OKM="${G}✓${R}    " STOPM="${RD}✗${R}    "
else E='' G='' RD='' D='' B='' R='' CY='' BLUE='' GREY='' OKM='ok   ' STOPM='stop '; fi
live=''
[ -t 1 ] && [ "${TERM:-dumb}" != dumb ] && [ -z "${CI:-}" ] && live=1
ok() { printf '  %s%s\n' "$OKM" "$*"; }
stop() { [ -n "$live" ] && printf '\r\033[K\033[?25h'; printf '  %s%s\n' "$STOPM" "$*" >&2; exit 1; }

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux; if uname -r | grep -qi microsoft; then stop "Windows (WSL2) is not supported yet. macOS and Linux work today."; fi ;;
  *) stop "This system ($(uname -s)) is not supported. macOS and Linux work today." ;;
esac
case "$(uname -m)" in
  arm64|aarch64) arch=arm64 ;;
  x86_64|amd64) arch=amd64 ;;
  *) stop "This processor ($(uname -m)) is not supported yet." ;;
esac

if command -v curl >/dev/null 2>&1; then
  # A connection that stalls gives up after 30 seconds without data, instead of waiting for ever.
  fetch() { curl -fsSL --proto '=https,http' --connect-timeout 20 --speed-limit 1 --speed-time 30 "$1" -o "$2"; }
  # Only the headers, following each redirect: where the newest release points says its version, the last length its size.
  peek() { curl -fsSIL --proto '=https,http' --max-time 10 "$1" 2>/dev/null; }
elif command -v wget >/dev/null 2>&1; then
  fetch() { wget -q -T 30 "$1" -O "$2"; }
  peek() { wget -q -T 10 -S --spider "$1" 2>&1; }
else stop "This needs curl or wget to download."; fi

# size is the way Catalyst writes a size: 3 MB, 812 KB.
size() { awk -v b="$1" 'BEGIN { if (b >= 1e9) printf "%.1f GB", b/1e9; else if (b >= 1e6) printf "%.0f MB", b/1e6; else if (b >= 1e3) printf "%.0f KB", b/1e3; else printf "%d bytes", b }'; }
# cols is read again on every frame, so a window made narrower mid-download gets a line that still fits.
cols() {
  c=$(stty size </dev/tty 2>/dev/null | awk '{print $2}')
  [ -n "$c" ] || c=$(tput cols 2>/dev/null) || c=''
  [ -n "$c" ] && [ "$c" -gt 0 ] 2>/dev/null || c=${COLUMNS:-80}
  echo "$c"
}
rep() { awk -v c="$1" -v n="$2" 'BEGIN { for (i = 0; i < n; i++) printf "%s", c }'; }
# frame draws one spinner line, fitted to the window: the sizes go first, then the bar, then the words are cut.
frame() { # tick, label, got, total, seconds
  set -- "$1" "$2" "$3" "$4" "$5" "$(cols)"
  case $(($1 % 10)) in 0) f=⠋ ;; 1) f=⠙ ;; 2) f=⠹ ;; 3) f=⠸ ;; 4) f=⠼ ;; 5) f=⠴ ;; 6) f=⠦ ;; 7) f=⠧ ;; 8) f=⠇ ;; *) f=⠏ ;; esac
  label=$2 secs="($5s)" bar='' bw=0 nums=''
  [ "$3" -gt 0 ] && nums="$(size "$3")"
  if [ "$4" -gt 0 ] 2>/dev/null; then
    pct=$(($3 * 100 / $4)); [ "$pct" -gt 100 ] && pct=100
    fill=$((pct * 18 / 100))
    bar="$BLUE$(rep █ "$fill")$GREY$(rep ░ $((18 - fill)))$R $BLUE$(printf '%3d%%' "$pct")$R"
    bw=23 nums="$(size "$3") of $(size "$4")"
  fi
  room=$(($6 - 6 - ${#label}))
  if [ $room -ge $((bw + 2 + ${#nums} + 2 + ${#secs})) ]; then tail="${bar:+$bar  }$D${nums:+$nums  }$secs$R"
  elif [ $bw -gt 0 ] && [ $room -ge $((bw + 2 + ${#secs})) ]; then tail="$bar  $D$secs$R"
  elif [ $room -ge ${#secs} ]; then tail="$D$secs$R"
  else tail=''; label=$(printf '%s' "$label" | cut -c1-$(($6 - 6 > 1 ? $6 - 6 : 1))); fi
  printf '\r  %s%s%s %s %s\033[K' "$CY" "$f" "$R" "$label" "$tail"
}
# download fetches one file while the spinner turns. It returns what the download returned.
download() { # url, file, label, total
  if [ -z "$live" ]; then fetch "$1" "$2"; return; fi
  fetch "$1" "$2" &
  pid=$! tick=0 t0=$(date +%s)
  printf '\033[?25l'
  while kill -0 "$pid" 2>/dev/null; do
    got=0
    [ -f "$2" ] && got=$(wc -c <"$2" | tr -d ' ')
    frame "$tick" "$3" "${got:-0}" "$4" $(($(date +%s) - t0))
    tick=$((tick + 1))
    sleep 0.1
  done
  if wait "$pid"; then rc=0; else rc=$?; fi
  printf '\r\033[K\033[?25h'
  return $rc
}

name="catalyst_${os}_${arch}.tar.gz"
if [ -n "${CATALYST_BASE:-}" ]; then base="$CATALYST_BASE"
elif [ -n "${CATALYST_VERSION:-}" ]; then base="https://github.com/$REPO/releases/download/$CATALYST_VERSION"
else base="https://github.com/$REPO/releases/latest/download"; fi

work="$(mktemp -d)"
trap 'rm -rf "$work"; if [ -n "$live" ]; then printf "\033[?25h"; fi' EXIT
trap 'exit 130' INT TERM

case "$os/$arch" in
  darwin/arm64) where="macOS, Apple silicon" ;;
  darwin/amd64) where="macOS, Intel" ;;
  *) where="Linux, $arch" ;;
esac
# What is coming, before it comes: the version, where it is from and where it goes. One look at the headers says the
# version and size. If that look fails, the download still runs, as the newest release, with a spinner and no bar.
headers="$(peek "$base/$name" || true)"
version="${CATALYST_VERSION:-}"
[ -n "$version" ] || version="$(printf '%s\n' "$headers" | sed -n 's#.*/releases/download/\(v[^/]*\)/.*#\1#p' | head -n 1)"
total="$(printf '%s\n' "$headers" | tr -d '\r' | awk 'tolower($1) == "content-length:" { n = $2 } END { print n + 0 }')"
from="github.com/$REPO"
[ -n "${CATALYST_BASE:-}" ] && from="$CATALYST_BASE"
printf '\n  %sCatalyst%s%s%s\n' "$B" "$R" "${version:+ ${version#v}}" "$D  for $where$R"
printf '  %s%s from %s%s\n' "$D" "$name" "$from" "$R"
printf '  %sinto %s%s\n' "$D" "$(printf '%s' "$DIR" | sed "s#^$HOME#~#")" "$R"
[ "$os" = darwin ] && printf '  %swith the desktop Kit, into ~/Applications%s\n' "$D" "$R"
printf '\n'

download "$base/$name" "$work/$name" "Downloading" "$total" || stop "Could not download $base/$name. Check the connection and run this again."
download "$base/SHA256SUMS" "$work/SHA256SUMS" "Checking" 0 || stop "Could not download the checksums, so nothing was installed."

want="$(awk -v n="$name" '$2 == n || $2 == "*" n {print $1}' "$work/SHA256SUMS")"
[ -n "$want" ] || stop "The release has no checksum for $name, so nothing was installed."
if command -v sha256sum >/dev/null 2>&1; then got="$(sha256sum "$work/$name" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then got="$(shasum -a 256 "$work/$name" | awk '{print $1}')"
else stop "This needs sha256sum or shasum to check the download."; fi
[ "$got" = "$want" ] || stop "The download does not match its checksum, so nothing was installed."
ok "Downloaded $(size "$(wc -c <"$work/$name" | tr -d ' ')") and checked it"

tar -xzf "$work/$name" -C "$work" catalyst || stop "Could not unpack the download."
mkdir -p "$DIR"
mv "$work/catalyst" "$DIR/catalyst.new"
chmod 755 "$DIR/catalyst.new"
mv "$DIR/catalyst.new" "$DIR/catalyst"  # a rename, so a running copy is never left half written
ok "Installed $("$DIR/catalyst" --version) in $DIR"
# The desktop Kit, on a Mac. A copy already in /Applications is replaced where it is, and a running Kit is reopened
# as the new one. The old copy is Catalyst's own app, so it is replaced like the program above, not put in the Trash.
if [ "$os" = darwin ] && tar -xzf "$work/$name" -C "$work" "Catalyst Kit.app" 2>/dev/null && [ -d "$work/Catalyst Kit.app" ]; then
  apps="$HOME/Applications"
  if [ -d "/Applications/Catalyst Kit.app" ] && [ -w "/Applications" ]; then apps="/Applications"; fi
  was_running=""
  if pgrep -x "Catalyst Kit" >/dev/null 2>&1; then
    was_running=1
    pkill -x "Catalyst Kit" 2>/dev/null || true
    sleep 1
  fi
  mkdir -p "$apps"
  if [ -d "$apps/Catalyst Kit.app" ]; then mv "$apps/Catalyst Kit.app" "$work/old-kit.app"; fi
  if mv "$work/Catalyst Kit.app" "$apps/Catalyst Kit.app"; then
    ok "Installed the desktop Kit in $(printf '%s' "$apps" | sed "s#^$HOME#~#")"
    if [ -n "$was_running" ]; then open "$apps/Catalyst Kit.app" 2>/dev/null || true; fi
  else
    if [ -d "$work/old-kit.app" ]; then mv "$work/old-kit.app" "$apps/Catalyst Kit.app"; fi
    printf '  %sCould not install the desktop Kit. Catalyst itself is installed.%s\n' "$D" "$R"
  fi
fi
# kit is a shorter name for the same program: a link, made only when nothing else is already called kit.
if [ ! -e "$DIR/kit" ] && [ ! -L "$DIR/kit" ] && ! command -v kit >/dev/null 2>&1; then
  ln -s catalyst "$DIR/kit" && ok "You can type kit as well as catalyst"
fi

case ":$PATH:" in
  *":$DIR:"*) cmd=catalyst ;;
  *)
    cmd="$DIR/catalyst"
    if [ "$DIR" = "$HOME/.local/bin" ]; then
      printf '  %sLets you type catalyst from any folder. Adds one marked line to your shell startup file.%s\n' "$D" "$R"
      reply=y
      if [ -r /dev/tty ] && (exec </dev/tty) 2>/dev/null; then  # piped from curl: stdin is this script, so ask the keyboard
        printf '  Add the catalyst command to your terminal? [Y/n] '
        read -r reply </dev/tty || reply=n
      else reply=n; fi
      case "$reply" in
        n|N|no|No|NO) printf '  Skipped. Add it any time with: %s path add\n' "$cmd" ;;
        *) "$DIR/catalyst" path add && cmd=catalyst ;;
      esac
    else
      printf '  Add %s to your PATH to type catalyst from any folder.\n' "$DIR"
    fi ;;
esac

# Open it straight away for a person at a terminal. Piped from curl, stdin is this script, so give it the keyboard.
# It runs as a child rather than through exec, so the temporary folder is still cleaned up and the last note can print.
if [ -t 1 ] && [ -z "${CI:-}" ] && [ -z "${CATALYST_NO_OPEN:-}" ] && [ "${TERM:-dumb}" != dumb ] && (exec </dev/tty) 2>/dev/null; then
  "$DIR/catalyst" </dev/tty || true
  if [ "$cmd" != catalyst ]; then printf '  Open it again with: %s\n' "$cmd"; fi
else
  printf '\n  %s%sReady.%s Try: %s%s doctor%s\n' "$B" "$G" "$R" "$B" "$cmd" "$R"
fi
if [ "$cmd" = catalyst ] && ! command -v catalyst >/dev/null 2>&1; then printf '  %sOpen a new terminal first, so it can find the command.%s\n' "$D" "$R"; fi
