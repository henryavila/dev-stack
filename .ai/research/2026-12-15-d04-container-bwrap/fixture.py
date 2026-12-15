"""Fixtures do experimento D04: servidores de socket e sondas.

Uso:
  fixture.py serve-unix <socket>...   ouve em cada socket Unix e responde "pong"
  fixture.py serve-tcp <arquivo>      ouve em 127.0.0.1, porta livre, e a grava
  fixture.py ping-unix <socket>       conecta, lê a resposta e sai 0 com "pong"
  fixture.py ping-tcp <porta>         idem, por TCP em 127.0.0.1
  fixture.py tiocsti                  tenta TIOCSTI no stdin e diz o resultado

Não imprime caminho nem nome de máquina: só o resultado.
"""

import errno
import fcntl
import os
import selectors
import socket
import sys
import termios


def serve(listeners):
    sel = selectors.DefaultSelector()
    for s in listeners:
        s.listen(8)
        sel.register(s, selectors.EVENT_READ)
    while True:
        for key, _ in sel.select():
            conn, _ = key.fileobj.accept()
            try:
                conn.sendall(b"pong\n")
            finally:
                conn.close()


def serve_unix(paths):
    listeners = []
    for p in paths:
        if os.path.exists(p):
            os.unlink(p)
        s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        s.bind(p)
        os.chmod(p, 0o666)
        listeners.append(s)
    serve(listeners)


def serve_tcp(port_file):
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(("127.0.0.1", 0))
    with open(port_file + ".tmp", "w") as f:
        f.write(str(s.getsockname()[1]))
    os.rename(port_file + ".tmp", port_file)
    serve([s])


def ping(family, addr):
    s = socket.socket(family, socket.SOCK_STREAM)
    s.settimeout(5)
    try:
        s.connect(addr)
        data = s.recv(16)
    except OSError as e:
        print("ping: erro %s" % errno.errorcode.get(e.errno, e.errno))
        return 1
    finally:
        s.close()
    print("ping: " + data.decode().strip())
    return 0 if data.startswith(b"pong") else 1


def tiocsti():
    if not os.isatty(0):
        print("tiocsti: stdin não é TTY")
        return 2
    try:
        fcntl.ioctl(0, termios.TIOCSTI, b"#")
    except OSError as e:
        print("tiocsti: negado %s" % errno.errorcode.get(e.errno, e.errno))
        return 1
    print("tiocsti: injetou no terminal")
    return 0


def main(argv):
    if len(argv) < 2:
        print(__doc__)
        return 2
    cmd, args = argv[1], argv[2:]
    if cmd == "serve-unix" and args:
        serve_unix(args)
    elif cmd == "serve-tcp" and len(args) == 1:
        serve_tcp(args[0])
    elif cmd == "ping-unix" and len(args) == 1:
        return ping(socket.AF_UNIX, args[0])
    elif cmd == "ping-tcp" and len(args) == 1:
        return ping(socket.AF_INET, ("127.0.0.1", int(args[0])))
    elif cmd == "tiocsti" and not args:
        return tiocsti()
    else:
        print(__doc__)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
