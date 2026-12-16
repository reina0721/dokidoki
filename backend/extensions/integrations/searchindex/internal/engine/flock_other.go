//go:build !unix

package engine

import "os"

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
	return fileStamp{
		exists:    true,
		size:      info.Size(),
		mtimeNano: info.ModTime().UnixNano(),
	}
}

func sameFileIdentity(a, b fileStamp) bool {
	return a.exists && b.exists && a.mtimeNano == b.mtimeNano
}

func lockFileShared(_ *os.File) (func(), error)    { return func() {}, nil }
func lockFileExclusive(_ *os.File) (func(), error) { return func() {}, nil }
