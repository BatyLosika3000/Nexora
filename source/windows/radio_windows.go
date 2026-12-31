package main

// Only this audited, fixed C ABI is used for radio operations. The DLL is
// loaded from the executable directory; no PATH/current-directory lookup.
// Native WinRT objects stay on native workers, not Go goroutines or callbacks.
import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	radioPublisher = 1
	radioScanner   = 2
	radioGatt      = 3
)

type radioAPI struct {
	open, read, write, stop, close uintptr
}

var radioOnce sync.Once
var radioNative radioAPI
var nativeModule windows.Handle
var radioLoadErr error

func loadRadio() (radioAPI, error) {
	radioOnce.Do(func() {
		exe, err := os.Executable()
		if err != nil {
			radioLoadErr = err
			return
		}
		// An absolute path and an explicit search policy for dependent DLLs.
		path := filepath.Join(filepath.Dir(exe), "Nexora.Radio.dll")
		// Hold a read-only handle that denies writes/deletes until the verified
		// image is mapped by Windows. Reject an accidentally mixed DLL build.
		path16, err := windows.UTF16PtrFromString(path)
		if err != nil {
			radioLoadErr = err
			return
		}
		fileHandle, err := windows.CreateFile(path16, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
		if err != nil {
			radioLoadErr = fmt.Errorf("Nexora.Radio.dll: %w", err)
			return
		}
		file := os.NewFile(uintptr(fileHandle), path)
		defer file.Close()
		hash := sha256.New()
		// The native module is under 1 MiB; refuse unexpectedly large input.
		size, err := io.Copy(hash, io.LimitReader(file, 16<<20))
		if err != nil || size == 16<<20 || hex.EncodeToString(hash.Sum(nil)) != radioDLLSHA256 {
			radioLoadErr = fmt.Errorf("%s", localText("Nexora.Radio.dll: контрольная сумма не совпадает. Используй EXE и DLL из одного архива"))
			return
		}
		module, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
		if err != nil {
			radioLoadErr = fmt.Errorf("Nexora.Radio.dll: %w", err)
			return
		}
		success := false
		defer func() {
			if !success {
				windows.FreeLibrary(module)
			}
		}()
		names := []string{"PB_RadioVersion", "PB_RadioOpen", "PB_RadioRead", "PB_RadioWrite", "PB_RadioStop", "PB_RadioClose"}
		var addrs [6]uintptr
		for i, name := range names {
			addrs[i], err = windows.GetProcAddress(module, name)
			if err != nil {
				radioLoadErr = fmt.Errorf("WinRT ABI %s: %w", name, err)
				return
			}
		}
		version, _, _ := syscall.SyscallN(addrs[0])
		if uint32(version) != 1 {
			radioLoadErr = fmt.Errorf(localText("несовместимая версия Nexora.Radio.dll: %d"), uint32(version))
			return
		}
		nativeModule = module
		radioNative = radioAPI{addrs[1], addrs[2], addrs[3], addrs[4], addrs[5]}
		success = true // keep module loaded for all active native handles
	})
	return radioNative, radioLoadErr
}

type radioSession struct {
	api      radioAPI
	handle   uintptr // protected by mu for all writes/stop/close
	mu       sync.Mutex
	stopping chan struct{}
	once     sync.Once
	lines    chan string
	done     chan struct{}
}

func openRadio(mode uint32, first, second string) (*radioSession, error) {
	api, err := loadRadio()
	if err != nil {
		return nil, err
	}
	a, err := windows.UTF16PtrFromString(first)
	if err != nil {
		return nil, err
	}
	b, err := windows.UTF16PtrFromString(second)
	if err != nil {
		return nil, err
	}
	var code uint32
	handle, _, _ := syscall.SyscallN(api.open, uintptr(mode), uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(&code)))
	runtime.KeepAlive(a)
	runtime.KeepAlive(b)
	runtime.KeepAlive(&code)
	if handle == 0 {
		return nil, fmt.Errorf(localText("WinRT: ошибка запуска (%d)"), code)
	}
	s := &radioSession{api: api, handle: handle, stopping: make(chan struct{}), lines: make(chan string, 128), done: make(chan struct{})}
	go s.readLoop(handle)
	return s, nil
}

func (s *radioSession) readLoop(handle uintptr) {
	defer close(s.done)
	defer close(s.lines)
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		syscall.SyscallN(s.api.stop, handle)
		syscall.SyscallN(s.api.close, handle)
		s.handle = 0
	}()
	buffer := make([]byte, 1024)
	for {
		select {
		case <-s.stopping:
			return
		default:
		}
		raw, _, _ := syscall.SyscallN(s.api.read, handle, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), 1000)
		runtime.KeepAlive(buffer)
		n := int32(raw)
		if n == 0 {
			continue
		}
		if n < 0 || int(n) >= len(buffer) {
			return
		}
		select {
		case s.lines <- string(buffer[:n]):
		case <-s.stopping:
			return
		}
	}
}

func (s *radioSession) stop() {
	s.once.Do(func() {
		close(s.stopping)
		s.mu.Lock()
		if s.handle != 0 {
			syscall.SyscallN(s.api.stop, s.handle)
		}
		s.mu.Unlock()
	})
	<-s.done
}
func (s *radioSession) send(ticket string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handle == 0 || (len(ticket) != 24 && ticket != "SUB" && !(len(ticket) > 1 && len(ticket) <= 43705 && ticket[0] == 'D')) {
		return fmt.Errorf("%s", localText("WinRT: GATT недоступен"))
	}
	select {
	case <-s.stopping:
		return context.Canceled
	default:
	}
	data := []byte(ticket)
	n, _, _ := syscall.SyscallN(s.api.write, s.handle, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	runtime.KeepAlive(data)
	if int32(n) != 1 {
		return fmt.Errorf("%s", localText("WinRT: GATT не принял билет"))
	}
	return nil
}
