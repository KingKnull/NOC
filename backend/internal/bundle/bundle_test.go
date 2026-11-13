package bundle

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSignedBundleRejectsTamperingExtraFilesAndWrongSigner(t *testing.T) {
	root := t.TempDir()
	priv := filepath.Join(t.TempDir(), "private.pem")
	pub := filepath.Join(t.TempDir(), "public.pem")
	if err := Keygen(priv, pub); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "app.tar")
	if err := os.WriteFile(file, []byte("offline image"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Seal(root, "test-release", priv); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(root, pub); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("tampered image"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(root, pub); err == nil {
		t.Fatal("tampered content accepted")
	}
	_ = os.WriteFile(file, []byte("offline image"), 0600)
	_ = os.WriteFile(filepath.Join(root, "extra.txt"), []byte("undeclared"), 0600)
	if _, err := Verify(root, pub); err == nil {
		t.Fatal("extra file accepted")
	}
	_ = os.Remove(filepath.Join(root, "extra.txt"))
	otherPriv, otherPub := filepath.Join(t.TempDir(), "private.pem"), filepath.Join(t.TempDir(), "public.pem")
	if err := Keygen(otherPriv, otherPub); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(root, otherPub); err == nil {
		t.Fatal("wrong signer accepted")
	}
	if err := os.Symlink(file, filepath.Join(root, "linked.tar")); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(root, pub); err == nil {
		t.Fatal("symlink accepted")
	}
}
