import ctypes
import os
import signal
import socket
import sys

PR_SET_PTRACER = 0x59616D61
PR_SET_PTRACER_ANY = -1
PTRACE_SEIZE = 0x4206


def stay():
    while True:
        signal.pause()


def withhold_exit_status(pid):
    libc = ctypes.CDLL(None, use_errno=True)
    libc.ptrace.argtypes = [ctypes.c_long, ctypes.c_long, ctypes.c_void_p, ctypes.c_void_p]
    libc.ptrace.restype = ctypes.c_long
    if libc.ptrace(PTRACE_SEIZE, pid, None, None) != 0:
        os._exit(1)


def first_call_never_exits(tool):
    held = socket.socket(socket.AF_UNIX)
    try:
        held.bind(f"\0t2-stuck-{tool}")
    except OSError:
        os.execv(f"/usr/bin/{tool}", [tool, *sys.argv[1:]])

    ctypes.CDLL(None).prctl(PR_SET_PTRACER, ctypes.c_long(PR_SET_PTRACER_ANY), 0, 0, 0)
    seized, seizing = os.pipe()
    helper = os.getpid()
    if os.fork() == 0:
        withhold_exit_status(helper)
        os.write(seizing, b"1")
        os.close(seizing)
        stay()
    os.close(seizing)
    if os.read(seized, 1) != b"1":
        sys.exit("the stand-in could not hold back its own exit status")
    stay()
