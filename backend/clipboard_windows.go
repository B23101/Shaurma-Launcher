package main

import (
	"errors"
	"image"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// Над-начення копіювання у системний буфер обміну Windows через Win32 API.
var (
	user32               = syscall.NewLazyDLL("user32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procGetClipboardData = user32.NewProc("GetClipboardData")
	procIsFmtAvailable   = user32.NewProc("IsClipboardFormatAvailable")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
)

const (
	cfUnicodeText = uintptr(13)
	cfDIB         = uintptr(8)
	gmemMoveable  = uintptr(0x0002)
)

func openClipboardRetrying() error {
	for i := 0; i < 5; i++ {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			return nil
		}
		time.Sleep(60 * time.Millisecond)
	}
	return errors.New("буфер обміну зайнятий іншою програмою")
}

// setClipboardText кладе UTF-16 текст у системний буфер обміну.
func setClipboardText(text string) error {
	if err := openClipboardRetrying(); err != nil {
		return err
	}
	defer procCloseClipboard.Call()

	if r, _, _ := procEmptyClipboard.Call(); r == 0 {
		return errors.New("не вдалось очистити буфер обміну")
	}

	utf16s := utf16.Encode([]rune(text))
	if len(utf16s) == 0 {
		return nil
	}
	utf16s = append(utf16s, 0)
	nBytes := len(utf16s) * 2

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(nBytes))
	if hMem == 0 {
		return errors.New("не вдалось виділити пам'ять для буфера обміну")
	}
	owned := false
	defer func() {
		if !owned {
			procGlobalFree.Call(hMem)
		}
	}()

	pMem, _, _ := procGlobalLock.Call(hMem)
	if pMem == 0 {
		return errors.New("не вдалось заблокувати пам'ять буфера обміну")
	}
	var memPtr unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&memPtr)) = pMem
	dst := unsafe.Slice((*uint16)(memPtr), len(utf16s))
	copy(dst, utf16s)
	procGlobalUnlock.Call(hMem)

	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem); r == 0 {
		return errors.New("не вдалось записати текст у буфер обміну")
	}
	owned = true
	return nil
}

// CopyToClipboard — метод, доступний фронтенду (call 'CopyToClipboard').
func (a *App) CopyToClipboard(text string) error {
	return setClipboardText(text)
}

// clipboardMaxChars — верхня межа довжини прочитаного тексту (UTF-16 символів).
const clipboardMaxChars = 1 << 20

var (
	procGetClipboardSeq = user32.NewProc("GetClipboardSequenceNumber")

	clipCacheMu   sync.Mutex
	clipCacheSeq  uintptr
	clipCacheText string
	clipCacheOK   bool
)

// getClipboardText читає текст (CF_UNICODETEXT) із системного буфера обміну.
func getClipboardText() (text string, err error) {
	defer func() {
		if r := recover(); r != nil {
			text, err = "", errors.New("не вдалось прочитати буфер обміну")
		}
	}()

	seq, _, _ := procGetClipboardSeq.Call()
	if seq != 0 {
		clipCacheMu.Lock()
		if clipCacheOK && clipCacheSeq == seq {
			t := clipCacheText
			clipCacheMu.Unlock()
			return t, nil
		}
		clipCacheMu.Unlock()
	}

	if r, _, _ := procIsFmtAvailable.Call(cfUnicodeText); r == 0 {
		storeClipCache(seq, "")
		return "", nil
	}
	if err := openClipboardRetrying(); err != nil {
		return "", err
	}
	defer procCloseClipboard.Call()

	hMem, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if hMem == 0 {
		return "", errors.New("не вдалось прочитати буфер обміну")
	}
	pMem, _, _ := procGlobalLock.Call(hMem)
	if pMem == 0 {
		return "", errors.New("не вдалось заблокувати пам'ять буфера обміну")
	}
	defer procGlobalUnlock.Call(hMem)

	var memPtr unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&memPtr)) = pMem
	n := 0
	for n < clipboardMaxChars && *(*uint16)(unsafe.Add(memPtr, n*2)) != 0 {
		n++
	}
	u16 := make([]uint16, n)
	for i := 0; i < n; i++ {
		u16[i] = *(*uint16)(unsafe.Add(memPtr, i*2))
	}
	out := string(utf16.Decode(u16))
	storeClipCache(seq, out)
	return out, nil
}

func storeClipCache(seq uintptr, text string) {
	if seq == 0 {
		return
	}
	clipCacheMu.Lock()
	clipCacheSeq, clipCacheText, clipCacheOK = seq, text, true
	clipCacheMu.Unlock()
}

// clipboardText — метод для фронтенду.
func (a *App) clipboardText() string {
	if safeModeActive() {
		return ""
	}
	s, err := getClipboardText()
	if err != nil {
		return ""
	}
	return s
}

// setClipboardImage кладе растрове зображення у буфер обміну Windows як CF_DIB (BITMAPINFOHEADER + пікселі).
func setClipboardImage(img image.Image) error {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return errors.New("порожнє зображення")
	}
	const bytesPerPixel = 3
	rowSize := (w*bytesPerPixel + 3) &^ 3
	pixelBytes := rowSize * h

	const headerSize = 40
	buf := make([]byte, headerSize+pixelBytes)

	putU32 := func(off int, v uint32) {
		buf[off] = byte(v)
		buf[off+1] = byte(v >> 8)
		buf[off+2] = byte(v >> 16)
		buf[off+3] = byte(v >> 24)
	}
	putU16 := func(off int, v uint16) {
		buf[off] = byte(v)
		buf[off+1] = byte(v >> 8)
	}
	putU32(0, uint32(headerSize))
	putU32(4, uint32(w))
	putU32(8, uint32(h))
	putU16(12, 1)
	putU16(14, uint16(bytesPerPixel*8))
	putU32(16, 0)
	putU32(20, uint32(pixelBytes))

	for y := 0; y < h; y++ {
		dstRow := headerSize + (h-1-y)*rowSize
		for x := 0; x < w; x++ {
			r, g, b, _ := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			o := dstRow + x*bytesPerPixel
			buf[o] = byte(b >> 8)
			buf[o+1] = byte(g >> 8)
			buf[o+2] = byte(r >> 8)
		}
	}

	if err := openClipboardRetrying(); err != nil {
		return err
	}
	defer procCloseClipboard.Call()

	if r, _, _ := procEmptyClipboard.Call(); r == 0 {
		return errors.New("не вдалось очистити буфер обміну")
	}

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(buf)))
	if hMem == 0 {
		return errors.New("не вдалось виділити пам'ять для буфера обміну")
	}
	owned := false
	defer func() {
		if !owned {
			procGlobalFree.Call(hMem)
		}
	}()

	pMem, _, _ := procGlobalLock.Call(hMem)
	if pMem == 0 {
		return errors.New("не вдалось заблокувати пам'ять буфера обміну")
	}
	var memPtr unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&memPtr)) = pMem
	dst := unsafe.Slice((*byte)(memPtr), len(buf))
	copy(dst, buf)
	procGlobalUnlock.Call(hMem)

	if r, _, _ := procSetClipboardData.Call(cfDIB, hMem); r == 0 {
		return errors.New("не вдалось записати зображення у буфер обміну")
	}
	owned = true
	return nil
}
