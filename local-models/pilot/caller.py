"""Loopback-only SIP caller for the isolated pilot PBX. No external routes."""
import audioop  # The local speech image pins Python 3.11.
import concurrent.futures
import json
import math
import re
import select
import socket
import struct
import sys
import time
import urllib.request
import uuid

HOST = "127.0.0.1"
PBX = (HOST, 5062)
clock = time.monotonic


def answer():
    req = urllib.request.Request(
        "http://pilot-speech:8000/tts",
        json.dumps({"text": "Да.", "format": "raw"}).encode(),
        {"Content-Type": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=30) as res:
        pcm = audioop.ratecv(res.read(), 2, 1, 48000, 8000, None)[0]
    return audioop.lin2ulaw(pcm, 2)


def message(lines, body=""):
    return "\r\n".join([*lines, f"Content-Length: {len(body)}", "", body]).encode()


def invite(sip, rtp, admission):
    local = f"{HOST}:{sip.getsockname()[1]}"
    uri = f"sip:9{uuid.UUID(admission)}@{HOST}:5062"
    tag = uuid.uuid4().hex
    headers = [
        f"From: <sip:pilot@{HOST}>;tag={tag}",
        f"Call-ID: {tag}",
        f"Contact: <sip:pilot@{local}>",
        "Max-Forwards: 5",
    ]
    via = f"Via: SIP/2.0/UDP {local};branch=z9hG4bK"
    sdp = (f"v=0\r\no=- 1 1 IN IP4 {HOST}\r\ns=pilot\r\nc=IN IP4 {HOST}\r\nt=0 0\r\n"
           f"m=audio {rtp.getsockname()[1]} RTP/AVP 0\r\na=rtpmap:0 PCMU/8000\r\na=sendrecv\r\n")
    sip.sendto(message([f"INVITE {uri} SIP/2.0", via+tag, *headers,
                        f"To: <{uri}>", "CSeq: 1 INVITE", "Content-Type: application/sdp"], sdp), PBX)
    while True:
        reply = sip.recv(16000).decode()
        if not reply.startswith("SIP/2.0 1"):
            break
    if not reply.startswith("SIP/2.0 200"):
        raise ValueError(reply.splitlines()[0])
    to = re.search(r"To: (.*)\r", reply)[1]
    contact = re.search(r"Contact: <([^>]+)>", reply)[1]
    sip.sendto(message([f"ACK {contact} SIP/2.0", via+uuid.uuid4().hex,
                        *headers, f"To: {to}", "CSeq: 1 ACK"]), PBX)
    return int(re.search(r"m=audio (\d+)", reply)[1])


def loud(data):
    return audioop.rms(audioop.ulaw2lin(data, 2), 2) > 400


def exchange(sip, rtp, port, audio):
    start = clock()
    first = None
    sent, received = [], []
    for i in range(1750):
        offset = (i-first-15)*160 if first is not None else -1
        data = audio[offset:offset+160] if offset >= 0 else b""
        if data and loud(data):
            sent.append(clock())
        rtp.sendto(struct.pack("!BBHII", 128, 0, i, 160*i, 12345) +
                   data.ljust(160, b"\xff"), (HOST, port))
        until = start + (i+1)*0.02
        while True:
            ready, _, _ = select.select([rtp, sip], [], [], max(0, until-clock()))
            if not ready:
                break
            if rtp in ready and loud(rtp.recv(2048)[12:]):
                received.append(clock())
                if first is None:
                    first = i
            if sip in ready:
                req = sip.recv(8192).decode()
                if req.startswith("BYE "):
                    headers = [h for h in req.splitlines()
                               if h.startswith(("Via:", "From:", "To:", "Call-ID:", "CSeq:"))]
                    sip.sendto(message(["SIP/2.0 200 OK", *headers]), PBX)
                    if not sent:
                        raise ValueError("no speech sent")
                    # The gateway waits 600 ms of silence before final ASR.
                    end = sent[-1]+0.02
                    response = next((t for t in received if t >= end+0.5), None)
                    question = [t for t in received if t < end+0.5]
                    overlap = any(sent[0]-0.06 <= t <= sent[0] for t in question)
                    stop = max(0, question[-1]+0.02-sent[0]) if overlap else None
                    return (response-end if response else None), stop
    raise TimeoutError("no BYE")


def call(admission):
    try:
        with socket.socket(type=socket.SOCK_DGRAM) as sip, socket.socket(type=socket.SOCK_DGRAM) as rtp:
            for sock in (sip, rtp):
                sock.bind((HOST, 0))
                sock.settimeout(4)
            port = invite(sip, rtp, admission)
            return exchange(sip, rtp, port, speech)
    except Exception as exc:
        print(type(exc).__name__, file=sys.stderr)
        return None, None


def summary(values):
    samples = sorted(v for v in values if v is not None)
    if not samples:
        return {"count": 0}
    return {"count": len(samples), **{
        f"p{p}_ms": round(samples[math.ceil(p*len(samples)/100)-1]*1000, 1)
        for p in (50, 95)}}


if __name__ == "__main__":
    speech = answer()
    ids = sys.stdin.read().split()
    results = []
    with concurrent.futures.ThreadPoolExecutor(5) as pool:
        for i in range(0, len(ids), 5):
            results.extend(pool.map(call, ids[i:i+5]))
            print("attempts", len(results), flush=True)
    response, interrupt = zip(*results)
    print(json.dumps({"response": summary(response), "interrupt": summary(interrupt),
                      "errors": response.count(None)}))
    if None in response:
        sys.exit(1)
