package paper

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenStoreReadOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dir with space#1")
	path := filepath.Join(dir, "ledger.db")
	if _, err := OpenStoreReadOnly(path); !os.IsNotExist(err) {
		t.Fatalf("missing ledger: err=%v, want not-exist", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("read-only open must not create directories")
	}
	rw, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	b := NewBroker(1000, 4, 0)
	if _, err := b.Open("XUSDT", "long", 100, 10, 2, 9, 12, 1); err != nil {
		t.Fatal(err)
	}
	if err := rw.Save(b, SessionState{}); err != nil {
		t.Fatal(err)
	}
	rw.Close()

	ro, err := OpenStoreReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	got, _, ok, err := ro.Load()
	if err != nil || !ok || got.Positions["XUSDT"] == nil {
		t.Fatalf("load: ok=%v err=%v %+v", ok, err, got)
	}
	if err := ro.SetKilled(true); err == nil {
		t.Fatal("write through read-only store succeeded")
	}
	if err := ro.Save(got, SessionState{}); err == nil {
		t.Fatal("save through read-only store succeeded")
	}
}
