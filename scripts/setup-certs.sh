#!/bin/sh
# Creates an HTTPS certificate for this Mac's current Wi-Fi address and
# hostname, signed by a local mkcert CA. Run again if the Mac's IP changes.
# The CA private key never leaves mkcert's own folder on this Mac.

set -eu
cd "$(dirname "$0")/.."
command -v mkcert >/dev/null || { echo "mkcert is missing. Install it:  brew install mkcert"; exit 1; }
DIR="${LAKHSPOT_DATA:-data}/certs"
mkdir -p "$DIR"
chmod 700 "$DIR"
mkcert -install
HOSTS="localhost 127.0.0.1"
NAME="$(scutil --get LocalHostName 2>/dev/null || hostname -s)"
[ -n "$NAME" ] && HOSTS="$HOSTS $NAME.local"
for IF in $(ifconfig -l); do
  IP="$(ipconfig getifaddr "$IF" 2>/dev/null || true)"
  [ -n "$IP" ] && HOSTS="$HOSTS $IP"
done

# shellcheck disable=SC2086
mkcert -cert-file "$DIR/cert.pem" -key-file "$DIR/key.pem" $HOSTS
chmod 600 "$DIR/key.pem"

# Public CA certificate only, for the phone to trust. Never the CA key.
cp "$(mkcert -CAROOT)/rootCA.pem" "$DIR/rootCA.pem"
echo
echo "Certificate covers: $HOSTS"

echo "Next: start the server, then open the phone setup address it prints."
echo "Everything is fine now continue it they way u done so far..."
