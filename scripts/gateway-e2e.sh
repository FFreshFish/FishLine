#!/usr/bin/env bash
# Runs gateway mode for real, in three containers on one Docker network:
#
#   gateway  fish daemon as root, TUN and gateway mode on
#   client   a device whose router and DNS are set to the gateway
#   node     a mihomo that listens as a Shadowsocks server, the gateway's node;
#            it also plays the router that hands out addresses (dnsmasq)
#   lease    a device that asks for its address by DHCP
#
# and checks what a device on the LAN would see, and what is left of the
# gateway when fish stops, crashes, comes back after a reboot, or loses
# its core. Nothing outside the containers changes. Needs Docker and Go.
#
#   ./scripts/gateway-e2e.sh          run and clean up
#   KEEP=1 ./scripts/gateway-e2e.sh   leave the containers for a look
set -euo pipefail

MIHOMO_VERSION="${MIHOMO_VERSION:-v1.19.35}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NET=fish-e2e
SUBNET=172.31.77
GW=$SUBNET.2 CLIENT=$SUBNET.10 NODE=$SUBNET.20 LEASE=$SUBNET.30
IMAGE=debian:stable-slim
WORK="$(mktemp -d)"

cleanup() {
  [ -n "${KEEP:-}" ] || {
    docker rm -f fish-e2e-gw fish-e2e-client fish-e2e-node fish-e2e-lease >/dev/null 2>&1 || true
    docker network rm $NET >/dev/null 2>&1 || true
  }
  rm -rf "$WORK"
}
trap cleanup EXIT

arch="$(docker version --format '{{.Server.Arch}}')"
echo "building fish and fetching mihomo $MIHOMO_VERSION for linux/$arch"
(cd "$ROOT" && GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -o "$WORK/fish" .)
curl -fsSL --retry 3 -o "$WORK/mihomo.gz" \
  "https://github.com/MetaCubeX/mihomo/releases/download/$MIHOMO_VERSION/mihomo-linux-$arch-$MIHOMO_VERSION.gz"
gunzip "$WORK/mihomo.gz"
chmod +x "$WORK/mihomo"
cat > "$WORK/node.yaml" <<EOF
mode: direct
listeners:
  - {name: ss-in, type: shadowsocks, listen: 0.0.0.0, port: 8388, cipher: aes-128-gcm, password: e2e, udp: true}
EOF

docker rm -f fish-e2e-gw fish-e2e-client fish-e2e-node fish-e2e-lease >/dev/null 2>&1 || true
docker network rm $NET >/dev/null 2>&1 || true
docker network create --subnet $SUBNET.0/24 $NET >/dev/null

# The containers resolve through a public resolver until the test points
# the client at the gateway: Docker's own is not reachable through TUN.
run() { # run <name> <ip> <docker args...>
  local name=$1 ip=$2
  shift 2
  docker run -d --init --name "$name" --network $NET --ip "$ip" --dns 1.1.1.1 "$@" $IMAGE sleep infinity >/dev/null
  docker exec "$name" sh -c 'apt-get update -qq >/dev/null 2>&1 && apt-get install -y -qq iproute2 curl dnsutils ca-certificates iputils-ping procps dnsmasq-base udhcpc >/dev/null 2>&1'
}
echo "starting the containers"
run fish-e2e-node $NODE --cap-add NET_ADMIN
run fish-e2e-client $CLIENT --cap-add NET_ADMIN
run fish-e2e-lease $LEASE --cap-add NET_ADMIN
run fish-e2e-gw $GW --privileged --sysctl net.ipv4.ip_forward=0 \
  -e FISH_DATA_DIR=/data -e FISH_CORE=/opt/fish/mihomo -e MYGO_ENV=production

docker exec fish-e2e-node mkdir -p /node
docker cp -q "$WORK/mihomo" fish-e2e-node:/node/mihomo
docker cp -q "$WORK/node.yaml" fish-e2e-node:/node/config.yaml
docker exec -d fish-e2e-node sh -c '/node/mihomo -d /node >/node/log 2>&1'

docker exec fish-e2e-gw mkdir -p /opt/fish
docker cp -q "$WORK/fish" fish-e2e-gw:/opt/fish/fish
docker cp -q "$WORK/mihomo" fish-e2e-gw:/opt/fish/mihomo
docker exec fish-e2e-gw ln -sf /opt/fish/fish /usr/local/bin/fish

gw() { docker exec fish-e2e-gw sh -c "$1"; }
client() { docker exec fish-e2e-client sh -c "$1"; }
daemon() { docker exec -d fish-e2e-gw sh -c 'fish daemon >>/var/log/fish.log 2>&1'; }
# up waits for the daemon to answer, and for the gateway to be measured on.
up() {
  for _ in $(seq 60); do
    gw 'fish status --json 2>/dev/null' | grep -A2 '"gateway"' | grep -q '"status": "on"' && return 0
    sleep 0.5
  done
  return 1
}
forwarding() { gw 'cat /proc/sys/net/ipv4/ip_forward'; }
# serving waits for fish to hand out addresses: before each start it asks
# the LAN for a few seconds whether someone else does.
serving() {
  for _ in $(seq "${1:-40}"); do
    gw 'ss -lun' | grep -q ':67 ' && return 0
    sleep 0.5
  done
  return 1
}
cores() { gw "ps -eo stat,comm | grep -c '^[^Z].* mihomo' || true"; }
fetch() { client 'curl -sS -m 10 -o /dev/null -w "%{http_code}" https://example.com 2>/dev/null || true'; }

fails=0
check() { # check <what> <got> <want>
  if [ "$2" = "$3" ]; then
    echo "  ok    $1"
  else
    echo "  FAIL  $1: got '$2', want '$3'"
    fails=$((fails + 1))
  fi
}
like() { # like <what> <got> <pattern>
  if echo "$2" | grep -Eq "$3"; then
    echo "  ok    $1"
  else
    echo "  FAIL  $1: got '$2', want /$3/"
    fails=$((fails + 1))
  fi
}

echo "turning the gateway on"
daemon
for _ in $(seq 40); do gw 'fish status >/dev/null 2>&1' && break; sleep 0.5; done
gw 'fish gateway on' >/dev/null
link="ss://$(printf 'aes-128-gcm:e2e' | base64)@$NODE:8388#e2e-node"
gw "fish providers add '$link'" >/dev/null 2>&1
up || true
sleep 3
client "ip route replace default via $GW && echo 'nameserver $GW' > /etc/resolv.conf"

echo "the gateway itself"
status="$(gw 'fish status --json')"
like "measured on" "$(echo "$status" | grep -A2 '"gateway"')" '"status": "on"'
check "IPv4 forwarding turned on" "$(forwarding)" 1
like "no error for a system proxy a server can't have" "$status" '"state": "(ok|degraded)"'
like "the resolver listens on port 53" "$(gw 'ss -lun')" ':53 '

echo "a device behind it"
like "DNS answers with a fake IP" "$(client 'dig +short +time=3 +tries=1 example.com')" '^198\.18\.'
like "a hard-coded resolver is answered too" "$(client 'dig +short +time=3 +tries=1 example.org @8.8.8.8')" '^198\.18\.'
like "DNS over TCP" "$(client 'dig +tcp +short +time=3 +tries=1 example.net')" '^198\.18\.'
check "HTTPS by name" "$(fetch)" 200
like "HTTP to an address, with no lookup" "$(client 'curl -sS -m 10 -o /dev/null -w "%{http_code}" http://1.1.1.1')" '^(200|301)$'
like "UDP that is not DNS" "$(client 'dig +short +time=4 +tries=3 example.com @208.67.222.222 -p 5353')" '^[0-9]+\.'
like "ping" "$(client 'ping -c 3 -W 3 1.1.1.1 | tail -2')" ' [1-3] received'
like "a neighbour on the LAN is reached directly" "$(client "ping -c 1 -W 2 $NODE | tail -2")" ' 0% packet loss'
like "the traffic left through the node" "$(docker exec fish-e2e-node grep -c -- '--> example.com:443' /node/log)" '^[1-9]'
# Devices are counted from the connections that are open, so one is held.
docker exec -d fish-e2e-client sh -c 'curl -s -m 20 --limit-rate 200 -o /dev/null https://www.cloudflare.com/'
sleep 9
like "the gateway counts the device" "$(gw 'fish status --json' | grep '"devices"')" '[1-9]'

echo "a route of its own for the device"
# by_node counts the node's connections to a host: a fetch the device makes
# through the node adds one.
by_node() { docker exec fish-e2e-node grep -c -- "--> $1" /node/log || true; }
fetch_org() { client 'curl -sS -m 10 -o /dev/null -w "%{http_code}" https://example.org 2>/dev/null || true'; }
like "it is sent direct" "$(gw "fish gateway device $CLIENT direct 2>&1; echo exit=\$?")" 'exit=0'
# The route comes after the device's events, a list of objects.
like "the list says so" "$(gw 'fish gateway devices --json' | tr -d ' \n')" "\"ip\":\"$CLIENT\"[^]]*\],\"route\":\"direct\""
before="$(by_node example.org:443)"
check "it still gets out" "$(fetch_org)" 200
check "but not through the node" "$(by_node example.org:443)" "$before"
like "it is blocked" "$(gw "fish gateway device $CLIENT reject 2>&1; echo exit=\$?")" 'exit=0'
check "and gets nowhere" "$(fetch_org)" 000
like "DNS still answers it" "$(client 'dig +short +time=3 +tries=1 example.org')" '^198\.18\.'
like "it goes back to the rules" "$(gw "fish gateway device $CLIENT rules 2>&1; echo exit=\$?")" 'exit=0'
check "and out through the node again" "$(fetch_org)" 200
like "the node carried it" "$(by_node example.org:443)" "^$((before + 1))$|^$((before + 2))$"
check "no device has a route of its own" "$(gw 'cat /data/settings.json' | grep -c '"gatewayDevices"' || true)" 0

echo "handing out addresses"
# The node plays the router's DHCP server.
router_dhcp() { docker exec -d fish-e2e-node dnsmasq --keep-in-foreground --port=0 --dhcp-range=$SUBNET.150,$SUBNET.160,2m --dhcp-option=3,$NODE; sleep 1; }
router_dhcp
like "the check finds the router's DHCP server" "$(gw 'fish gateway check --json' | tr -d ' \n')" "\"servers\":\[\"$NODE\"\]"
like "automatic is refused while it answers" "$(gw 'fish gateway auto 2>&1; echo exit=$?' | tr '\n' ' ')" "$NODE.*exit=1"
check "and nothing was started" "$(gw 'ss -lun | grep -c ":67 " || true')" 0
docker exec fish-e2e-node pkill dnsmasq || true
sleep 1
like "the check finds none once it is off" "$(gw 'fish gateway check --json' | tr -d ' \n')" '"servers":\[\]'
like "automatic turns on" "$(gw 'fish gateway auto 2>&1; echo exit=$?')" 'exit=0'
like "fish listens for DHCP" "$(gw 'ss -lun')" ':67 '
like "status says automatic, serving" "$(gw 'fish status --json' | tr -d ' \n')" '"auto":\{"supported":true,"wanted":true,"status":"on"'
# A device asks for an address: it gets one of the pool, with the gateway
# as its router and DNS, and gets out through it.
lease() { docker exec fish-e2e-lease sh -c "$1"; }
lease "ip addr flush dev eth0; udhcpc -i eth0 -n -q -t 5 -T 2 >/tmp/udhcpc.log 2>&1; cat /tmp/udhcpc.log | tail -3" >/dev/null || true
like "a device got an address of the pool" "$(lease 'ip -4 -o addr show eth0')" "inet $SUBNET\.1[0-9][0-9]/24"
like "its router is the gateway" "$(lease 'ip route show default')" "default via $GW "
like "its DNS is the gateway" "$(lease 'cat /etc/resolv.conf')" "nameserver $GW"
check "it gets out" "$(lease 'curl -sS -m 10 -o /dev/null -w "%{http_code}" https://example.com 2>/dev/null || true')" 200
sleep 6
like "the gateway lists it as automatic" "$(gw 'fish gateway devices --json' | tr -d ' \n')" '"via":"auto","online":true'
like "and the hand-pointed device as manual" "$(gw 'fish gateway devices --json' | tr -d ' \n')" "\"ip\":\"$CLIENT\"[^}]*\"via\":\"manual\""
# Left out of the gateway: at its next lease it gets the real router as its
# router and DNS, and keeps its address, which fish keeps for it.
leased="$(lease 'ip -4 -o addr show eth0' | grep -oE "$SUBNET\.[0-9]+" | head -1)"
realrouter="$(gw 'ip route show default' | awk '{print $3; exit}')"
like "the leased device is left out" "$(gw "fish gateway device $leased bypass 2>&1; echo exit=\$?")" 'exit=0'
like "its address is kept for it" "$(gw 'cat /data/settings.json' | tr -d ' \n')" "\"gatewayDevices\":\[\{\"ip\":\"$leased\",\"mac\":\"[0-9a-f:]{17}\""
lease "udhcpc -i eth0 -n -q -t 5 -T 2 >/tmp/udhcpc.log 2>&1" >/dev/null || true
check "at its next lease, the same address" "$(lease 'ip -4 -o addr show eth0' | grep -oE "$SUBNET\.[0-9]+" | head -1)" "$leased"
like "with the real router as its router" "$(lease 'ip route show default')" "default via $realrouter "
like "and as its DNS" "$(lease 'cat /etc/resolv.conf')" "nameserver $realrouter"
like "it goes back in" "$(gw "fish gateway device $leased rules 2>&1; echo exit=\$?")" 'exit=0'
lease "udhcpc -i eth0 -n -q -t 5 -T 2 >/tmp/udhcpc.log 2>&1" >/dev/null || true
like "and has the gateway as its router again" "$(lease 'ip route show default')" "default via $GW "
# The router's DHCP comes back: fish says so.
router_dhcp
like "a second server is reported" "$(gw 'fish gateway check 2>&1')" "$NODE"
like "and shown as an error of the automatic step" "$(gw 'fish status --json' | tr -d ' \n')" '"wanted":true,"status":"error"'
docker exec fish-e2e-node pkill dnsmasq || true
gw 'fish gateway check' >/dev/null

echo "fish stops"
gw 'fish stop' >/dev/null
sleep 3
check "forwarding is back as it was" "$(forwarding)" 0
check "no core is left" "$(cores)" 0
check "nothing is left in the data folder" "$(gw 'ls /data | grep -c before || true')" 0
daemon
up || true
check "started again, the gateway is back by itself" "$(fetch)" 200
serving || true
like "and hands out addresses again" "$(gw 'ss -lun')" ':67 '
like "the device's lease is remembered" "$(gw 'cat /data/gateway-leases.json')" "$SUBNET\.1[0-9][0-9]"

echo "fish starts while the router hands out addresses again"
gw 'fish stop' >/dev/null
sleep 3
router_dhcp
daemon
up || true
sleep 9
check "it stays out" "$(gw 'ss -lun | grep -c ":67 " || true')" 0
like "and says who answers" "$(gw 'fish status --json' | tr -d ' \n')" "\"wanted\":true,\"status\":\"error\",\"detail\":\"$NODE"
check "the device pointed by hand is not touched by it" "$(fetch)" 200
docker exec fish-e2e-node pkill dnsmasq || true
serving 90 || true
like "it starts by itself once that is off" "$(gw 'ss -lun')" ':67 '

echo "fish is killed"
# The core is fish's child and may end with it; what counts is that the
# next start (a service manager's, in real life) brings everything back.
gw 'pkill -9 -x fish'
sleep 2
daemon
up || true
check "started again, one core" "$(cores)" 1
check "and the device still gets out" "$(fetch)" 200

echo "the machine restarts"
gw 'pkill -9 -x fish; pkill -9 -x mihomo; sleep 1; echo 0 > /proc/sys/net/ipv4/ip_forward'
daemon
up || true
check "forwarding is on again" "$(forwarding)" 1
check "the device gets out" "$(fetch)" 200

echo "the core is killed under fish"
gw 'pkill -9 -x mihomo'
sleep 6
check "fish started it again" "$(cores)" 1
check "the device gets out" "$(fetch)" 200
gw 'for i in 1 2 3; do pkill -9 -x mihomo; sleep 1; done'
sleep 14
check "and again after three in a row" "$(fetch)" 200

echo "the gateway is turned off"
gw 'fish gateway off' >/dev/null
sleep 2
check "forwarding is back as it was" "$(forwarding)" 0
like "port 53 is closed" "$(gw 'ss -lun | grep -c ":53 " || true')" '^0$'
like "and so is DHCP's" "$(gw 'ss -lun | grep -c ":67 " || true')" '^0$'
like "the next time starts at manual" "$(gw 'fish status --json' | tr -d ' \n')" '"auto":\{"supported":true,"wanted":false,"status":"off"'

echo
if [ "$fails" -gt 0 ]; then
  echo "$fails check(s) failed. The daemon's log:"
  gw 'tail -30 /var/log/fish.log' || true
  exit 1
fi
echo "all checks passed"
