import { constants, closeSync, fstatSync, fsyncSync, openSync, writeSync } from "node:fs";

// The development API log is retained, bounded and never truncated on restart.
// On capacity/write failure, the caller stops startup/operation and preserves it.
export function openPrivateAPILog(path, maxBytes = 64 * 1024 * 1024) {
  const fd = openSync(path, constants.O_WRONLY | constants.O_APPEND | constants.O_CREAT | constants.O_NOFOLLOW | constants.O_NONBLOCK, 0o600);
  try {
    const info = fstatSync(fd);
    if (!info.isFile() || info.uid !== process.getuid() || (info.mode & 0o077) || info.nlink !== 1 || info.size >= maxBytes)
      throw new Error("API log requires a private regular file within its retained capacity.");
  } catch (error) { closeSync(fd); throw error; }
  let closed = false;
  return {
    write(chunk) {
      if (closed || fstatSync(fd).size + chunk.length > maxBytes) throw new Error("Retained API log capacity reached; preserve the file and arrange reviewed archival.");
      let offset = 0;
      while (offset < chunk.length) offset += writeSync(fd, chunk, offset, chunk.length - offset);
    },
    close() {
      if (closed) return;
      closed = true;
      try { fsyncSync(fd); } finally { closeSync(fd); }
    },
  };
}

