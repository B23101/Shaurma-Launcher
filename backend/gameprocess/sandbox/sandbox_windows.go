package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	containerName = "ShaurmaLauncher.MinecraftSandbox"

	procThreadAttributeSecurityCapabilities = 0x00020009
	procThreadAttributeHandleList           = 0x00020002

	hresultAlreadyExists = 0x800700B7

	fileGenericRead    = 0x00120089
	fileGenericWrite   = 0x00120116
	fileGenericExecute = 0x001200A0
	accessDelete       = 0x00010000

	rightsRead  = fileGenericRead | fileGenericExecute
	rightsWrite = rightsRead | fileGenericWrite | accessDelete

	// Атрибути й назви файлів, без вмісту і без успадкування: інакше Path.toRealPath у Java не працює.
	rightsParent = fileGenericRead | 0x20

	seDACLAutoInheritReq = 0x0100
)

var (
	userenv       = windows.NewLazySystemDLL("userenv.dll")
	firewallAPI   = windows.NewLazySystemDLL("FirewallAPI.dll")
	advapi32      = windows.NewLazySystemDLL("advapi32.dll")
	kernel32      = windows.NewLazySystemDLL("kernel32.dll")
	procCreate    = userenv.NewProc("CreateAppContainerProfile")
	procDerive    = userenv.NewProc("DeriveAppContainerSidFromAppContainerName")
	procFolder    = userenv.NewProc("GetAppContainerFolderPath")
	procNetGet    = firewallAPI.NewProc("NetworkIsolationGetAppContainerConfig")
	procNetSet    = firewallAPI.NewProc("NetworkIsolationSetAppContainerConfig")
	procSetKernel = advapi32.NewProc("SetKernelObjectSecurity")
	procHeap      = kernel32.NewProc("GetProcessHeap")
	procHeapFree  = kernel32.NewProc("HeapFree")
)

var mu sync.Mutex

type securityCapabilities struct {
	sid          *windows.SID
	capabilities *windows.SIDAndAttributes
	count        uint32
	reserved     uint32
}

// container створює профіль AppContainer (або бере наявний) і повертає його SID.
func container() (*windows.SID, error) {
	if err := procCreate.Find(); err != nil {
		return nil, ErrUnavailable
	}
	name, _ := windows.UTF16PtrFromString(containerName)
	desc, _ := windows.UTF16PtrFromString("Minecraft (Shaurma Launcher)")
	var sid *windows.SID
	hr, _, _ := procCreate.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(desc)), 0, 0, uintptr(unsafe.Pointer(&sid)))
	if uint32(hr) == hresultAlreadyExists {
		hr, _, _ = procDerive.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&sid)))
	}
	if int32(hr) < 0 || sid == nil {
		return nil, fmt.Errorf("AppContainer: 0x%08X", uint32(hr))
	}
	defer windows.FreeSid(sid)
	return sid.Copy()
}

func containerFolder(sid *windows.SID) (string, error) {
	s, _ := windows.UTF16PtrFromString(sid.String())
	var out *uint16
	if hr, _, _ := procFolder.Call(uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(&out))); int32(hr) < 0 {
		return "", fmt.Errorf("тека AppContainer: 0x%08X", uint32(hr))
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(out))
	return windows.UTF16PtrToString(out), nil
}

// Available — чи можна створити пісочницю.
func Available() error {
	_, err := container()
	return err
}

type grant struct {
	path    string
	rights  windows.ACCESS_MASK
	mode    windows.ACCESS_MODE
	inherit uint32
}

// setGrants замінює всі записи контейнера в списку доступу теки на вказані; порожній список — прибирає їх.
// Решта записів не змінюється.
func setGrants(sid *windows.SID, path string, grants []grant) error {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	old, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if sameGrants(sid, old, grants) {
		return nil
	}
	acl, err := mergeGrants(sid, old, grants)
	if err != nil {
		return err
	}
	err = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
	runtime.KeepAlive(sid)
	return err
}

// mergeGrants повертає список доступу, де записи контейнера замінено на grants, а решту збережено.
func mergeGrants(sid *windows.SID, old *windows.ACL, grants []grant) (*windows.ACL, error) {
	trustee := windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_UNKNOWN, TrusteeValue: windows.TrusteeValueFromSID(sid)}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{AccessMode: windows.REVOKE_ACCESS, Trustee: trustee}}, old)
	if err != nil || len(grants) == 0 {
		return acl, err
	}
	var ea []windows.EXPLICIT_ACCESS
	for _, g := range grants {
		ea = append(ea, windows.EXPLICIT_ACCESS{AccessPermissions: g.rights, AccessMode: g.mode, Inheritance: g.inherit, Trustee: trustee})
	}
	return windows.ACLFromEntries(ea, acl)
}

// sameGrants — чи власні (не успадковані) записи контейнера вже саме такі. Без цього кожен запуск
// проходив би всю теку збірки, щоб оновити права.
func sameGrants(sid *windows.SID, acl *windows.ACL, want []grant) bool {
	if acl == nil {
		return false
	}
	type entry struct {
		deny  bool
		mask  windows.ACCESS_MASK
		flags uint8
	}
	have := map[entry]bool{}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil {
			return false
		}
		if ace.Header.AceFlags&windows.INHERITED_ACE != 0 || ace.Header.AceType > windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}
		if (*windows.SID)(unsafe.Pointer(&ace.SidStart)).Equals(sid) {
			have[entry{ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE, ace.Mask, ace.Header.AceFlags}] = true
		}
	}
	if len(have) != len(want) {
		return false
	}
	for _, g := range want {
		if !have[entry{g.mode == windows.DENY_ACCESS, g.rights, uint8(g.inherit)}] {
			return false
		}
	}
	return true
}

func inheritFor(path string) uint32 {
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		return windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE
	}
	return windows.NO_INHERITANCE
}

// ReleaseParents прибирає записи пісочниці з батьківських тек указаних шляхів.
func ReleaseParents(paths []string) {
	mu.Lock()
	defer mu.Unlock()
	sid, err := container()
	if err != nil {
		return
	}
	for _, p := range paths {
		for d := filepath.Dir(clean(p)); d != filepath.Dir(d); d = filepath.Dir(d) {
			_ = setParent(sid, d, false)
		}
	}
}

// Release забирає в пісочниці доступ до тек. Так збірка не бачить файлів тієї, що запускалась раніше.
func Release(paths []string) error {
	mu.Lock()
	defer mu.Unlock()
	sid, err := container()
	if err != nil {
		return err
	}
	var first error
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if err := setGrants(sid, p, nil); err != nil && first == nil {
			first = fmt.Errorf("%s: %w", p, err)
		}
	}
	return first
}

// LocalServices перевіряє, чи може пісочниця звертатися до служб лаунчера на 127.0.0.1 (вхід в акаунт, скіни).
// Windows типово забороняє це всім AppContainer. set=true додає виняток лише для нашого контейнера;
// без прав адміністратора це може повернути ERROR_ACCESS_DENIED.
func LocalServices(set bool) error {
	sid, err := container()
	if err != nil {
		return err
	}
	if err := procNetGet.Find(); err != nil {
		return ErrUnavailable
	}
	var count uint32
	var list *windows.SIDAndAttributes
	if rc, _, _ := procNetGet.Call(uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&list))); rc != 0 {
		return syscall.Errno(rc)
	}
	heap, _, _ := procHeap.Call()
	cur := unsafe.Slice(list, count)
	defer func() {
		for _, e := range cur {
			procHeapFree.Call(heap, 0, uintptr(unsafe.Pointer(e.Sid)))
		}
		if list != nil {
			procHeapFree.Call(heap, 0, uintptr(unsafe.Pointer(list)))
		}
	}()
	next := make([]windows.SIDAndAttributes, 0, count+1)
	for _, e := range cur {
		if e.Sid.Equals(sid) {
			return nil
		}
		next = append(next, e)
	}
	if !set {
		return windows.ERROR_ACCESS_DENIED
	}
	next = append(next, windows.SIDAndAttributes{Sid: sid})
	rc, _, _ := procNetSet.Call(uintptr(len(next)), uintptr(unsafe.Pointer(&next[0])))
	runtime.KeepAlive(sid)
	if rc != 0 {
		return syscall.Errno(rc)
	}
	return nil
}

// storage готує домашню й тимчасову теки пісочниці.
func storage(sid *windows.SID, s Spec) (home, temp string, err error) {
	folder, err := containerFolder(sid)
	if err != nil {
		return "", "", err
	}
	home, temp = s.Home, filepath.Join(folder, "Temp")
	if home == "" {
		home = filepath.Join(folder, "Home")
	}
	for _, d := range []string{home, temp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return "", "", err
		}
	}
	return home, temp, nil
}

// Setup відкриває потрібні теки й каже, чого бракує: батьківські теки, права яких змінює лише адміністратор,
// і доступ до служб лаунчера на 127.0.0.1. Обидва дозволи даються один раз (SetupElevated).
func Setup(s Spec) (adminDirs []string, services bool, err error) {
	mu.Lock()
	defer mu.Unlock()
	sid, err := container()
	if err != nil {
		return nil, false, err
	}
	home, _, err := storage(sid, s)
	if err != nil {
		return nil, false, err
	}
	if adminDirs, err = applyAccess(sid, s, home); err != nil {
		return nil, false, err
	}
	return adminDirs, s.Network && LocalServices(true) != nil, nil
}

// SetupElevated дає разові дозволи. Викликається в окремому процесі, запущеному від імені адміністратора.
func SetupElevated(dirs []string) error {
	sid, err := container()
	if err != nil {
		return err
	}
	if len(dirs) > 64 {
		return errors.New("забагато тек")
	}
	for _, d := range dirs {
		fi, err := os.Lstat(d)
		if err != nil || !fi.IsDir() || !filepath.IsAbs(d) || strings.HasPrefix(d, `\\`) {
			return fmt.Errorf("некоректна тека: %s", d)
		}
		if err := setParent(sid, filepath.Clean(d), true); err != nil {
			return fmt.Errorf("%s: %w", d, err)
		}
	}
	return LocalServices(true)
}

// Start запускає процес в AppContainer.
func Start(s Spec) (*os.Process, error) {
	mu.Lock()
	defer mu.Unlock()
	sid, err := container()
	if err != nil {
		return nil, err
	}
	home, temp, err := storage(sid, s)
	if err != nil {
		return nil, err
	}
	if _, err := applyAccess(sid, s, home); err != nil {
		return nil, err
	}

	var caps []windows.SIDAndAttributes
	if s.Network {
		for _, id := range []string{"S-1-15-3-1", "S-1-15-3-2", "S-1-15-3-3"} { // інтернет, вхідні з'єднання, локальна мережа
			c, err := windows.StringToSid(id)
			if err != nil {
				return nil, err
			}
			caps = append(caps, windows.SIDAndAttributes{Sid: c, Attributes: windows.SE_GROUP_ENABLED})
		}
	}
	sc := &securityCapabilities{sid: sid, count: uint32(len(caps))}
	if len(caps) > 0 {
		sc.capabilities = &caps[0]
	}

	null, err := os.Open(os.DevNull)
	if err != nil {
		return nil, err
	}
	defer null.Close()
	out := s.Log
	if out == nil {
		if out, err = os.OpenFile(os.DevNull, os.O_WRONLY, 0); err != nil {
			return nil, err
		}
		defer out.Close()
	}
	self := windows.CurrentProcess()
	var in, outH windows.Handle
	if err := windows.DuplicateHandle(self, windows.Handle(null.Fd()), self, &in, 0, true, windows.DUPLICATE_SAME_ACCESS); err != nil {
		return nil, err
	}
	defer windows.CloseHandle(in)
	if err := windows.DuplicateHandle(self, windows.Handle(out.Fd()), self, &outH, 0, true, windows.DUPLICATE_SAME_ACCESS); err != nil {
		return nil, err
	}
	defer windows.CloseHandle(outH)
	handles := []windows.Handle{in, outH}

	attrs, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	if err := attrs.Update(procThreadAttributeSecurityCapabilities, unsafe.Pointer(sc), unsafe.Sizeof(*sc)); err != nil {
		return nil, err
	}
	if err := attrs.Update(procThreadAttributeHandleList, unsafe.Pointer(&handles[0]), uintptr(len(handles))*unsafe.Sizeof(handles[0])); err != nil {
		return nil, err
	}
	si := &windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(*si))
	si.Flags = windows.STARTF_USESTDHANDLES
	si.StdInput, si.StdOutput, si.StdErr = in, outH, outH

	exe, err := windows.UTF16PtrFromString(s.Exe)
	if err != nil {
		return nil, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{s.Exe}, s.Args...)))
	if err != nil {
		return nil, err
	}
	dir, err := windows.UTF16PtrFromString(s.Dir)
	if err != nil {
		return nil, err
	}
	env, err := envBlock(append(s.Env, "USERPROFILE="+home, "HOME="+home, "TEMP="+temp, "TMP="+temp, "HOMEPATH="+home, "HOMEDRIVE="))
	if err != nil {
		return nil, err
	}
	var pi windows.ProcessInformation
	flags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_NO_WINDOW)
	err = windows.CreateProcess(exe, line, nil, nil, true, flags, &env[0], dir, &si.StartupInfo, &pi)
	runtime.KeepAlive(sc)
	runtime.KeepAlive(caps)
	runtime.KeepAlive(handles)
	runtime.KeepAlive(sid)
	if err != nil {
		return nil, fmt.Errorf("запуск у пісочниці: %w", err)
	}
	defer windows.CloseHandle(pi.Thread)
	go holdCursor(pi.Process, pi.ProcessId)
	return os.FindProcess(int(pi.ProcessId))
}

// applyAccess відкриває теки для контейнера. Повертає батьківські теки, права яких змінить лише адміністратор.
func applyAccess(sid *windows.SID, s Spec, home string) (admin []string, err error) {
	give := func(p string, rights windows.ACCESS_MASK) error {
		if err := setGrants(sid, p, []grant{{rights: rights, mode: windows.GRANT_ACCESS, inherit: inheritFor(p)}}); err != nil {
			return fmt.Errorf("доступ до %s: %w", p, err)
		}
		return nil
	}
	for _, p := range existing(s.ReadOnly) {
		// Програми й Java в системних теках уже відкриті для всіх AppContainer, а права там змінює лише адміністратор.
		if err := give(p, rightsRead); err != nil && !(errors.Is(err, windows.ERROR_ACCESS_DENIED) && systemPath(p)) {
			return nil, err
		}
	}
	for _, p := range existing(append([]string{home}, s.ReadWrite...)) {
		if err := give(p, rightsWrite); err != nil {
			return nil, err
		}
	}
	// Java звіряє кожну теку шляху до jar, а в корені диска ще й дізнається властивості тому (File.createTempFile),
	// тож свій запис потрібен усім батьківським текам разом із коренем.
	granted := existing(append(append([]string{home}, s.ReadWrite...), s.ReadOnly...))
	done := map[string]bool{}
	for _, p := range granted {
		for d := filepath.Dir(p); !done[d]; d = filepath.Dir(d) {
			done[d] = true
			if !coveredBy(d, granted) {
				if err := setParent(sid, d, true); errors.Is(err, windows.ERROR_ACCESS_DENIED) {
					admin = append(admin, d)
				} else if err != nil {
					return nil, fmt.Errorf("доступ до %s: %w", d, err)
				}
			}
		}
	}
	return admin, nil
}

func coveredBy(p string, dirs []string) bool {
	for _, d := range dirs {
		if inside(p, d) {
			return true
		}
	}
	return false
}

// setParent додає (або прибирає) запис «лише атрибути» для самої теки. SetNamedSecurityInfo тут не годиться:
// він переписує права всього дерева, а це може бути весь профіль користувача.
func setParent(sid *windows.SID, dir string, add bool) error {
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(name, windows.READ_CONTROL|windows.WRITE_DAC, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	old, _, err := sd.DACL()
	if err != nil {
		return err
	}
	var want []grant
	if add {
		want = []grant{{rights: rightsParent, mode: windows.GRANT_ACCESS}}
	}
	if sameGrants(sid, old, want) {
		return nil
	}
	control, _, err := sd.Control()
	if err != nil {
		return err
	}
	acl, err := mergeGrants(sid, old, want)
	if err != nil {
		return err
	}
	next, err := windows.NewSecurityDescriptor()
	if err != nil {
		return err
	}
	if err := next.SetDACL(acl, true, false); err != nil {
		return err
	}
	const keep = windows.SE_DACL_AUTO_INHERITED | windows.SE_DACL_PROTECTED
	if err := next.SetControl(keep|seDACLAutoInheritReq, control&keep|seDACLAutoInheritReq); err != nil {
		return err
	}
	ok, _, err := procSetKernel.Call(uintptr(h), uintptr(windows.DACL_SECURITY_INFORMATION), uintptr(unsafe.Pointer(next)))
	runtime.KeepAlive(acl)
	runtime.KeepAlive(sid)
	if ok == 0 {
		return err
	}
	return nil
}

func systemPath(p string) bool {
	for _, env := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)"} {
		if d := os.Getenv(env); d != "" && inside(p, d) {
			return true
		}
	}
	return false
}

func envBlock(env []string) ([]uint16, error) {
	last := map[string]int{}
	for i, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		last[strings.ToUpper(k)] = i
	}
	var out []uint16
	for i, kv := range env {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || k == "" || last[strings.ToUpper(k)] != i {
			continue
		}
		u, err := windows.UTF16FromString(kv)
		if err != nil {
			return nil, err
		}
		out = append(out, u...)
	}
	return append(out, 0), nil
}
