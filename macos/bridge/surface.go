package main

/*
#include <sys/mman.h>
#include <fcntl.h>
#include <unistd.h>
#include <stdlib.h>
static int newSurface(char *name, size_t size) {
    int fd = shm_open(name, O_CREAT|O_EXCL|O_RDWR, 0600);
    if (fd < 0) return -1;
    if (ftruncate(fd, size) != 0) {
        close(fd);
        shm_unlink(name);
        return -1;
    }
    return fd;
}
*/
import "C"
import (
	"blueitz/pb"
	"crypto/rand"
	"encoding/hex"
	"syscall"
	"unsafe"
)

// The portrait and landscape buffers contain the same number of pixels.
// Use private, randomly named shared memory. Unlink on first successful
// delivery so only these two processes can keep using the mapping.
const frameSize = 720 * 1440 * 4

type surface struct {
	name   *C.char
	pixels []byte
}

func mapSurface() *surface {
	var id [11]byte
	rand.Read(id[:])
	name := C.CString("/bz_" + hex.EncodeToString(id[:]))
	fd := int(C.newSurface(name, frameSize))
	if fd < 0 {
		C.free(unsafe.Pointer(name))
		return nil
	}
	defer syscall.Close(fd)
	m := &surface{name: name}
	data, err := syscall.Mmap(fd, 0, frameSize, syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		m.unlink()
		return nil
	}
	m.pixels = data
	return m
}
func (m *surface) unlink() {
	if m.name != nil {
		C.shm_unlink(m.name)
		C.free(unsafe.Pointer(m.name))
		m.name = nil
	}
}
func (m *surface) close() {
	m.unlink()
	syscall.Munmap(m.pixels)
}
func (m *surface) format() *pb.ImageFormat {
	f := &pb.ImageFormat{Format: pb.ImageFormat_RGBA8888}
	if m != nil {
		f.Transport = &pb.ImageTransport{Channel: pb.ImageTransport_MMAP, Handle: C.GoString(m.name)}
	}
	return f
}

// Keep at most three native frame allocations when the compositor releases
// frames. No extra copy is needed for Core Graphics or for screenshots.
var idleBuffers = make(chan unsafe.Pointer, 3)

func snapshot(data []byte) unsafe.Pointer {
	if len(data) == frameSize {
		select {
		case p := <-idleBuffers:
			copy(unsafe.Slice((*byte)(p), frameSize), data)
			return p
		default:
		}
	}
	return C.CBytes(data)
}

//export BZRelease
func BZRelease(ptr unsafe.Pointer, n C.size_t) {
	if ptr == nil {
		return
	}
	if n == frameSize {
		select {
		case idleBuffers <- ptr:
			return
		default:
		}
	}
	C.free(ptr)
}
