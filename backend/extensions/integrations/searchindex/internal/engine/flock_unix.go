//go:build unix

package engine

import (
	"os"
	"syscall"
)

type fileStamp struct {
	exists    bool
	dev       uint64
	ino       uint64
	size      int64
	mtimeNano int64
}

func statFileStamp(path string) fileStamp {
	info, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	st := fileStamp{
		exists:    true,
		size:      info.Size(),
		mtimeNano: info.ModTime().UnixNano(),
	}
	if sys, ok := info.Sys().(*syscall.Stat_t); ok && sys != nil {
		st.dev = uint64(sys.Dev)
		st.ino = uint64(sys.Ino)
	}
	return st
}

func sameFileIdentity(a, b fileStamp) bool {
	if !a.exists || !b.exists {
		return false
	}
	if a.ino != 0 || b.ino != 0 {
		return a.dev == b.dev && a.ino == b.ino
	}
	return a.mtimeNano == b.mtimeNano
}

func lockFileShared(f *os.File) (func(), error) {
	if f == nil {
		return func() {}, nil
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) // Advisory lock release on open descriptor cannot leave corrupt state.
	}, nil
}

func lockFileExclusive(f *os.File) (func(), error) {
	if f == nil {
		return func() {}, nil
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) // Advisory lock release on open descriptor cannot leave corrupt state.
	}, nil
}
