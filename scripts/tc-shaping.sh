#!/bin/bash
# Basic TC setup for uplink interface (Global shaper)
# Per-user shaping is handled dynamically by accel-ppp [shaper] module

IFACE=$1
MAX_RATE=${2:-1gbit}

if [ -z "$IFACE" ]; then
    echo "Usage: $0 <interface> [max_rate]"
    exit 1
fi

# Clean up old rules
tc qdisc del dev $IFACE root 2>/dev/null

# Root HTB qdisc
tc qdisc add dev $IFACE root handle 1: htb default 10

# Main class
tc class add dev $IFACE parent 1: classid 1:1 htb rate $MAX_RATE

# Default class for unclassified traffic (using fq_codel)
tc class add dev $IFACE parent 1:1 classid 1:10 htb rate $MAX_RATE
tc qdisc add dev $IFACE parent 1:10 handle 10: fq_codel

echo "TC Root queue initialized on $IFACE with rate $MAX_RATE"
