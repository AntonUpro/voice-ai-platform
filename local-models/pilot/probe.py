"""Runs inside the caller container. Keep connections until the gateway stops."""
import socket
import sys
import time
import urllib.error
import urllib.request
import uuid

address = ("127.0.0.1", 9092)
peers = []
for admission in sys.stdin.read().split():
    peer = socket.create_connection(address, timeout=18)
    peer.sendall(b"\x01\x00\x10" + uuid.UUID(admission).bytes)
    peers.append(peer)
if len(peers) != 5 or any(p.recv(323, socket.MSG_WAITALL)[:3] != b"\x10\x01@" for p in peers):
    raise RuntimeError("missing question audio")
print("active")
start = time.monotonic()
while time.monotonic()-start < 4:
    try:
        urllib.request.urlopen("http://127.0.0.1:9093/health/ready", timeout=1).close()
    except urllib.error.HTTPError as error:
        if error.code == 503:
            break
        raise
    time.sleep(0.05)
else:
    raise RuntimeError("readiness stayed positive")
try:
    socket.create_connection(address, timeout=1).close()
except ConnectionRefusedError:
    pass
else:
    raise RuntimeError("gateway still accepts connections")
draining = time.monotonic()
for peer in peers:
    while peer.recv(8192):
        pass
    if not 9 < time.monotonic()-draining < 13:
        raise RuntimeError("unexpected grace period")
