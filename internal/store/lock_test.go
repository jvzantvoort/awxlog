package store

import "testing"

func TestTryLockExclusive(t *testing.T) {
	dir := t.TempDir()
	unlock, ok, err := TryLock(dir)
	if err != nil || !ok {
		t.Fatalf("first lock: %v %v", ok, err)
	}
	if _, ok2, _ := TryLock(dir); ok2 {
		t.Error("second lock on same folder must fail")
	}
	unlock()
	u2, ok3, _ := TryLock(dir)
	if !ok3 {
		t.Error("lock not released")
	}
	u2()
}
