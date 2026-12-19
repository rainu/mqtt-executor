#!/usr/bin/env python3
"""Exercise a built binary against a local MQTT handshake stub; synthetic data only."""
import os, pathlib, socket, struct, subprocess, sys, tempfile
binary = os.path.abspath(sys.argv[1])
secret = " synthetic:$'\\\\\"" 
with tempfile.TemporaryDirectory() as directory:
    root = pathlib.Path(directory)
    password = root / "password"
    password.write_text(secret + "\n")
    password.chmod(0o600)
    config = root / "config.json"
    config.write_text("{}")
    with socket.socket() as server:
        server.bind(("127.0.0.1", 0))
        server.listen(1)
        server.settimeout(10)
        args = [binary, "-broker", "tcp://127.0.0.1:%s" % server.getsockname()[1],
                "-config", str(config), "-user", "server-master", "-password-file", str(password)]
        assert all(secret not in a for a in args)
        assert all(secret not in v for v in os.environ.values())
        process = subprocess.Popen(args, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        try:
            connection, _ = server.accept()
            with connection:
                connection.settimeout(5)
                def receive(n):
                    data = b""
                    while len(data) < n:
                        chunk = connection.recv(n-len(data))
                        if not chunk: raise AssertionError("short MQTT packet")
                        data += chunk
                    return data
                assert receive(1) == b"\x10"
                remaining, multiplier = 0, 1
                while True:
                    byte = receive(1)[0]
                    remaining += (byte & 127) * multiplier
                    if not byte & 128: break
                    multiplier *= 128
                packet = receive(remaining)
                flags = packet[7]
                assert flags & 0xC0 == 0xC0
                offset = 10
                fields = []
                while offset < len(packet):
                    length = struct.unpack("!H",packet[offset:offset+2])[0]
                    offset += 2
                    fields.append(packet[offset:offset+length])
                    offset += length
                assert fields[-2:] == [b"server-master", secret.encode()]
                connection.sendall(b"\x20\x02\x00\x00")
                process.terminate()
                stdout, stderr = process.communicate(timeout=10)
                assert secret.encode() not in stdout+stderr
        finally:
            if process.poll() is None: process.kill(); process.communicate()
    for extra in [["-password", "conflict"], ["-password=", "-password-file", str(password)]]:
        result = subprocess.run(args + extra, capture_output=True, timeout=5)
        assert result.returncode != 0
        assert secret.encode() not in result.stdout+result.stderr
    password.write_text("")
    result = subprocess.run(args, capture_output=True, timeout=5)
    assert result.returncode != 0
print("Binary MQTT handshake, exact password bytes, conflicts, and empty-file checks passed")

