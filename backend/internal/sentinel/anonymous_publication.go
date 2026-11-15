package sentinel

import (
	"errors"
	"io"
	"os"
	"strings"

	"noc.local/platform/internal/spoolpublish"
)

var ErrAnonymousPublication = errors.New("sentinel_anonymous_publication_unavailable")

// anonymousPrivateWrite has no visible incomplete staging. Successful return
// means the exact file and directory were fsynced, not host/media durability.
// A directory/link failure never authorizes overwriting or deleting a record.
func anonymousPrivateWrite(directory *os.File, name string, raw []byte) error {
	if name == "" || name == "." || name == ".." || len(name) > 255 || strings.ContainsAny(name, "/\x00") || len(raw) == 0 {
		return ErrQueueIntegrity
	}
	f, err := spoolpublish.OpenAnonymous(directory)
	if err != nil {
		return errors.Join(ErrAnonymousPublication, err)
	}
	defer f.Close()
	n, err := f.Write(raw)
	if err != nil {
		return err
	}
	if n != len(raw) {
		return io.ErrShortWrite
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = linkAnonymousAt(f, directory, name); err != nil {
		// Preserve a fully written ambiguous/conflicting candidate for review
		// when the filesystem can retain it. It has never received an ACK.
		id, idErr := newUUID()
		if idErr != nil {
			return errors.Join(ErrAnonymousPublication, err, idErr)
		}
		retainErr := linkAnonymousAt(f, directory, ".state-"+id+".tmp")
		return errors.Join(ErrAnonymousPublication, err, retainErr, directory.Sync())
	}
	if err = directory.Sync(); err != nil {
		return err
	}
	return f.Close()
}

// /proc/self/fd with AT_SYMLINK_FOLLOW links an O_TMPFILE inode without
// CAP_DAC_READ_SEARCH. The source descriptor belongs to this private writer;
// destination lookup stays relative to its pinned queue directory.
func linkAnonymousAt(file, directory *os.File, name string) error {
	return spoolpublish.LinkAnonymous(file, directory, name)
}
