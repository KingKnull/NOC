"""Probe existing native development locks without changing retained state."""
import fcntl
import json
import os
import stat
import sys


def open_directory(path):
    if not isinstance(path, str) or not path.startswith('/') or path == '/' or os.path.normpath(path) != path:
        raise ValueError('invalid_directory')
    fd = os.open('/', os.O_RDONLY | os.O_DIRECTORY | os.O_CLOEXEC)
    try:
        for part in path[1:].split('/'):
            next_fd = os.open(part, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC, dir_fd=fd)
            os.close(fd)
            fd = next_fd
        info = os.fstat(fd)
        if info.st_uid != os.geteuid() or info.st_mode & 0o077:
            raise ValueError('unsafe_directory')
        return fd
    except BaseException:
        os.close(fd)
        raise


def check(locks):
    if not isinstance(locks, list) or not 2 <= len(locks) <= 4:
        raise ValueError('invalid_locks')
    for lock in locks:
        if not isinstance(lock, dict) or set(lock) != {'directory', 'name'} or lock['name'] not in ('instance.lock', '.collector.lock'):
            raise ValueError('invalid_lock')
        try:
            directory = open_directory(lock['directory'])
        except FileNotFoundError:
            continue  # First enrollment may not have created this state yet.
        try:
            try:
                fd = os.open(lock['name'], os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK | os.O_CLOEXEC, dir_fd=directory)
            except FileNotFoundError:
                continue
            try:
                info = os.fstat(fd)
                if not stat.S_ISREG(info.st_mode) or info.st_uid != os.geteuid() or info.st_mode & 0o077 or info.st_nlink != 1:
                    raise ValueError('unsafe_lock')
                fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
            finally:
                os.close(fd)
        finally:
            os.close(directory)


if __name__ == '__main__':
    try:
        check(json.loads(sys.stdin.buffer.read(32769)))
    except BlockingIOError:
        sys.exit(3)
    except (OSError, ValueError, TypeError, KeyError):
        sys.exit(1)
