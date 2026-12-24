// Blueitz links this transport directly into the macOS executable.
package main

/*
#include <stdlib.h>
extern void BZFrameReady(void);
*/
import "C"

import (
	"context"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"blueitz/pb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/emptypb"
)

type session struct {
	ctx        context.Context
	cancel     context.CancelFunc
	conn       *grpc.ClientConn
	api        pb.EmulatorControllerClient
	stopFrames context.CancelFunc // guarded by clientMu
}

var clientMu sync.Mutex
var current *session
var imageMu sync.Mutex

type pixels struct {
	data                    unsafe.Pointer
	width, height, rotation C.int
}

var frame *pixels

func dropFrame() {
	if frame != nil {
		BZRelease(frame.data, C.size_t(frame.width)*C.size_t(frame.height)*4)
		frame = nil
	}
}

func active() *session {
	clientMu.Lock()
	defer clientMu.Unlock()
	return current
}

//export BZDisconnect
func BZDisconnect() {
	clientMu.Lock()
	old := current
	current = nil
	clientMu.Unlock()
	if old != nil {
		old.cancel()
		old.conn.Close()
	}
	imageMu.Lock()
	dropFrame()
	imageMu.Unlock()
}

//export BZConnect
func BZConnect(port C.int, token *C.char) C.int {
	BZDisconnect()
	if port < 1 || port > 65535 || C.GoString(token) == "" {
		return 0
	}
	conn, err := grpc.NewClient("passthrough:///127.0.0.1:"+strconv.Itoa(int(port)),
		grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithDisableRetry(),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(20<<20)),
		grpc.WithInitialWindowSize(8<<20), grpc.WithInitialConnWindowSize(12<<20))
	if err != nil {
		return 0
	}
	ctx, cancel := context.WithCancel(metadata.AppendToOutgoingContext(context.Background(), "authorization", "Bearer "+C.GoString(token)))
	s := &session{ctx: ctx, cancel: cancel, conn: conn, api: pb.NewEmulatorControllerClient(conn)}
	clientMu.Lock()
	current = s
	clientMu.Unlock()
	BZSetVisible(1)
	return 1
}

// Stop only the display feed. Input, VM health and the Android device stay live.
//
//export BZSetVisible
func BZSetVisible(visible C.int) {
	clientMu.Lock()
	defer clientMu.Unlock()
	s := current
	if s == nil {
		return
	}
	if visible == 0 {
		if s.stopFrames != nil {
			s.stopFrames()
			s.stopFrames = nil
			imageMu.Lock()
			dropFrame()
			imageMu.Unlock()
		}
	} else if s.stopFrames == nil {
		ctx, stop := context.WithCancel(s.ctx)
		s.stopFrames = stop
		go s.watch(ctx)
	}
}

func (s *session) watch(ctx context.Context) {
	// Fall back to inline pixels on older or sandboxed emulator builds.
	if m := mapSurface(); m != nil {
		s.receive(ctx, m)
		m.close()
	}
	for ctx.Err() == nil {
		s.receive(ctx, nil)
		select {
		case <-ctx.Done():
			return
		case <-time.After(350 * time.Millisecond):
		}
	}
}

func (s *session) receive(parent context.Context, m *surface) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	stream, err := s.api.StreamScreenshot(ctx, m.format())
	if err != nil {
		return
	}
	for {
		msg, err := stream.Recv()
		if err != nil || ctx.Err() != nil {
			return
		}
		f := msg.GetFormat()
		if f == nil || f.Width == 0 || f.Height == 0 || f.Width > 4096 || f.Height > 4096 {
			continue
		}
		n := int(f.Width) * int(f.Height) * 4
		data := msg.Image
		if m != nil && len(data) == 0 {
			m.unlink()
			if n > len(m.pixels) {
				return
			}
			data = m.pixels[:n]
		}
		if len(data) != n {
			return
		}
		next := &pixels{snapshot(data), C.int(f.Width), C.int(f.Height), C.int(f.GetRotation().GetRotation())}
		imageMu.Lock()
		if ctx.Err() != nil {
			imageMu.Unlock()
			BZRelease(next.data, C.size_t(n))
			return
		}
		notify := frame == nil
		dropFrame()
		frame = next
		imageMu.Unlock()
		if notify {
			C.BZFrameReady()
		}
	}
}

//export BZRead
func BZRead(w, h, r *C.int) unsafe.Pointer {
	imageMu.Lock()
	currentFrame := frame
	frame = nil
	imageMu.Unlock()
	if currentFrame == nil {
		return nil
	}
	*w, *h, *r = currentFrame.width, currentFrame.height, currentFrame.rotation
	return currentFrame.data
}

func call(op func(context.Context, pb.EmulatorControllerClient) error) C.int {
	s := active()
	if s == nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(s.ctx, 2200*time.Millisecond)
	defer cancel()
	if op(ctx, s.api) != nil {
		return 0
	}
	return 1
}

//export BZStatus
func BZStatus() C.int {
	var result C.int = -1
	call(func(ctx context.Context, api pb.EmulatorControllerClient) error {
		data, err := api.GetStatus(ctx, &emptypb.Empty{})
		if err == nil {
			result = 0
			if data.GetBooted() {
				result = 1
			}
		}
		return err
	})
	return result
}

//export BZTouch
func BZTouch(x, y, pressed, secondX, secondY C.int) C.int {
	pressure := int32(pressed) * 700
	contacts := []*pb.Touch{{X: int32(x), Y: int32(y), Pressure: pressure, Identifier: 0}}
	if secondX >= 0 && secondY >= 0 {
		contacts = append(contacts, &pb.Touch{X: int32(secondX), Y: int32(secondY), Pressure: pressure, Identifier: 1})
	}
	return call(func(ctx context.Context, api pb.EmulatorControllerClient) error {
		_, err := api.SendTouch(ctx, &pb.TouchEvent{Touches: contacts})
		return err
	})
}

//export BZKey
func BZKey(name *C.char, kind C.int) C.int {
	key := &pb.KeyboardEvent{EventType: pb.KeyboardEvent_KeyEventType(kind), Key: C.GoString(name)}
	return call(func(ctx context.Context, api pb.EmulatorControllerClient) error {
		_, err := api.SendKey(ctx, key)
		return err
	})
}

//export BZRotate
func BZRotate(angle C.int) C.int {
	return call(func(ctx context.Context, api pb.EmulatorControllerClient) error {
		_, err := api.SetPhysicalModel(ctx, &pb.PhysicalModelValue{Target: pb.PhysicalModelValue_ROTATION, Value: &pb.ParameterValue{Data: []float32{0, 0, float32(angle)}}, Interpolation: pb.PhysicalModelValue_STEP})
		return err
	})
}

//export BZSetClip
func BZSetClip(text *C.char) C.int {
	return call(func(ctx context.Context, api pb.EmulatorControllerClient) error {
		_, err := api.SetClipboard(ctx, &pb.ClipData{Text: C.GoString(text)})
		return err
	})
}

//export BZGetClip
func BZGetClip() *C.char {
	var value *C.char
	call(func(ctx context.Context, api pb.EmulatorControllerClient) error {
		r, err := api.GetClipboard(ctx, &emptypb.Empty{})
		if err == nil {
			value = C.CString(r.Text)
		}
		return err
	})
	return value
}

//export BZShutdown
func BZShutdown() C.int {
	return call(func(ctx context.Context, api pb.EmulatorControllerClient) error {
		_, err := api.SetVmState(ctx, &pb.VmRunState{State: pb.VmRunState_SHUTDOWN})
		return err
	})
}

func main() {}
