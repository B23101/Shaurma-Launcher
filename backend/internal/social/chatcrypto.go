package social

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"shaurma-launcher-backend/internal/crashguard"
	"sync"
	"time"
)

var (
	ErrKeysPending      = errors.New("social:keys_pending")
	ErrKeysNeedRecovery = errors.New("social:keys_need_recovery")
	ErrDeviceRevoked    = errors.New("social:device_revoked")

	ErrRemoteNoKey       = errors.New("social:remote_no_key")
	ErrRemoteDisabled    = errors.New("social:remote_disabled")
	ErrRemoteUnavailable = errors.New("social:remote_unavailable")
)

// RemoteKey — версія ключа з сервера.
type RemoteKey struct {
	Version   int
	PublicB64 string
	SecretB64 string
	CreatedAt int64
}

// RemoteKeys — усі версії ключа чату акаунта.
type RemoteKeys struct {
	Keys    []RemoteKey
	Current int
}

// RemoteConflict — інший пристрій уже створив цю версію («перший виграє»): усиновіть Keys.
type RemoteConflict struct{ Keys *RemoteKeys }

func (e *RemoteConflict) Error() string { return "social:remote_conflict" }

// KeyServer — серверне сховище конвертів.
type KeyServer interface {
	GetKeys(ctx context.Context) (*RemoteKeys, error)
	PutKey(ctx context.Context, version int, publicB64, secretB64 string) (*RemoteKeys, error)
}

// Стан ключів для UI.
const (
	KeysReady        = "ready"
	KeysPending      = "pending"
	KeysNeedRecovery = "need_recovery"
)

// KeyStatus — що показати користувачу про ключі чату.
type KeyStatus struct {
	State    string `json:"state"`
	Managed  bool   `json:"managed"`
	Versions int    `json:"versions"`
	Offline  bool   `json:"offline"`
}

const (
	histTTL        = 10 * time.Minute
	peerTTL        = 15 * time.Second
	peerRefreshGap = 5 * time.Second
	resyncMinGap   = 30 * time.Second
	remoteTimeout  = 20 * time.Second
)

type peerHist struct {
	keys    []PublicKey
	fetched time.Time
}

// ChatCrypto зв'язує зв'язку ключів із реєстром публічних ключів Worker.
type ChatCrypto struct {
	ks     *KeyStore
	ring   *Keyring
	client *Client
	remote KeyServer
	ownID  func() string

	initMu sync.Mutex

	mu         sync.Mutex
	loaded     bool
	keys       []ringKey
	state      string
	managed    bool
	offline    bool
	needsSync  bool
	lastResync time.Time
	peers      map[string]SharedKey
	peerPub    map[string]PublicKey
	peerAt     map[string]time.Time
	peerRetry  map[string]time.Time
	localMode  bool
	pairs      map[string]SharedKey
	hist       map[string]peerHist
}

func NewChatCrypto(ks *KeyStore, client *Client) *ChatCrypto {
	c := &ChatCrypto{ks: ks, client: client, peers: map[string]SharedKey{}, peerPub: map[string]PublicKey{},
		peerAt: map[string]time.Time{}, peerRetry: map[string]time.Time{}, pairs: map[string]SharedKey{}, hist: map[string]peerHist{}}
	if ks != nil {
		c.ring = NewKeyring(ks.dir)
	}
	return c
}

// WithKeyServer вмикає серверні конверти.
func (c *ChatCrypto) WithKeyServer(r KeyServer, ownID func() string) *ChatCrypto {
	c.remote, c.ownID = r, ownID
	return c
}

// Status — стан ключів (для UI).
func (c *ChatCrypto) Status() KeyStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.state
	if st == "" {
		st = KeysPending
	}
	return KeyStatus{State: st, Managed: c.managed, Versions: len(c.keys), Offline: c.offline}
}

// Init завантажує зв'язку ключів (за потреби питає сервер).
func (c *ChatCrypto) Init() error {
	c.mu.Lock()
	ok := c.loaded
	c.mu.Unlock()
	if ok {
		return nil
	}
	c.initMu.Lock()
	defer c.initMu.Unlock()
	c.mu.Lock()
	ok = c.loaded
	c.mu.Unlock()
	if ok {
		return nil
	}
	if c.remote == nil {
		return c.initLocalOnly()
	}
	return c.syncLocked()
}

// Resync перечитує ключі з сервера (не частіше за resyncMinGap).
func (c *ChatCrypto) Resync() {
	if c.remote == nil {
		return
	}
	c.mu.Lock()
	if time.Since(c.lastResync) < resyncMinGap {
		c.mu.Unlock()
		return
	}
	c.lastResync = time.Now()
	c.mu.Unlock()
	c.initMu.Lock()
	defer c.initMu.Unlock()
	_ = c.syncLocked()
}

// NeedsSync — працюємо з кешу, і варто повторити спробу синхронізації.
func (c *ChatCrypto) NeedsSync() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.needsSync || !c.loaded
}

func (c *ChatCrypto) loadLegacy() (*ringKey, error) {
	pub, sec, err := c.ks.Load()
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ringKey{version: 0, kind: kindLegacy, pub: pub, sec: sec, created: time.Now().UnixMilli()}, nil
}

func (c *ChatCrypto) loadRing() (*keyringFile, error) {
	f, err := c.ring.Load()
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return f, err
}

// initLocalOnly — режим без сервера ключів (тести, збірка без акаунтів): один локальний ключ.
func (c *ChatCrypto) initLocalOnly() error {
	pub, sec, err := c.ks.LoadOrCreate()
	if err != nil {
		return err
	}
	c.setKeys([]ringKey{{version: 0, kind: kindLegacy, pub: pub, sec: sec}}, KeysReady, false, false)
	return nil
}

// initLocalGuarded — сервер ключів вимкнено, а пристрій працює з локальним ключем.
func (c *ChatCrypto) initLocalGuarded(legacy *ringKey) error {
	c.mu.Lock()
	c.localMode = true
	c.mu.Unlock()
	if legacy != nil {
		return c.initLocalOnly()
	}
	published, found, perr := c.publishedKey()
	if perr != nil {
		return ErrKeysPending
	}
	if found && published != (PublicKey{}) {
		c.setKeys(nil, KeysNeedRecovery, false, false)
		return nil
	}
	return c.initLocalOnly()
}

func (c *ChatCrypto) setKeys(keys []ringKey, state string, managed, offline bool) {
	c.mu.Lock()
	c.keys, c.state, c.managed, c.offline = keys, state, managed, offline
	c.needsSync = offline
	c.loaded = true
	c.peers = map[string]SharedKey{}
	c.peerPub = map[string]PublicKey{}
	c.peerAt = map[string]time.Time{}
	c.pairs = map[string]SharedKey{}
	c.mu.Unlock()
}

// syncLocked — головна логіка.
func (c *ChatCrypto) syncLocked() error {
	legacy, err := c.loadLegacy()
	if err != nil {
		return err
	}
	ring, err := c.loadRing()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
	defer cancel()
	rk, err := c.remote.GetKeys(ctx)
	switch {
	case err == nil:
		return c.adopt(rk, legacy, ring)
	case errors.Is(err, ErrRemoteNoKey):
		return c.noServerKey(ctx, legacy, ring)
	case errors.Is(err, ErrRemoteDisabled):
		return c.initLocalGuarded(legacy)
	case errors.Is(err, ErrDeviceRevoked):
		return err
	default:
		return c.offlineFallback(legacy, ring)
	}
}

func decodeRemote(rk *RemoteKeys) ([]ringKey, error) {
	if rk == nil || len(rk.Keys) == 0 {
		return nil, ErrRemoteUnavailable
	}
	out := make([]ringKey, 0, len(rk.Keys))
	for _, k := range rk.Keys {
		pub, err := DecodePublicKey(k.PublicB64)
		if err != nil {
			return nil, ErrRemoteUnavailable
		}
		raw, err := b64StdDecodeExact(k.SecretB64, SecretKeyBytes)
		if err != nil {
			return nil, ErrRemoteUnavailable
		}
		var sec SecretKey
		copy(sec[:], raw)
		if d, ok := publicFromSecret(sec); !ok || d != pub {
			return nil, ErrRemoteUnavailable
		}
		out = append(out, ringKey{version: k.Version, kind: kindServer, pub: pub, sec: sec, created: k.CreatedAt})
	}
	return out, nil
}

// adopt усиновлює ключі сервера, зберігаючи локальні (спадкові) для розшифрування старого.
func (c *ChatCrypto) adopt(rk *RemoteKeys, legacy *ringKey, ring *keyringFile, extra ...ringKey) error {
	server, err := decodeRemote(rk)
	if err != nil {
		return c.offlineFallback(legacy, ring)
	}
	have := map[PublicKey]bool{}
	for _, k := range server {
		have[k.pub] = true
	}
	all := append([]ringKey(nil), server...)
	addLegacy := func(k ringKey) {
		if !have[k.pub] {
			have[k.pub] = true
			k.version, k.kind = 0, kindLegacy
			all = append(all, k)
		}
	}
	if legacy != nil {
		addLegacy(*legacy)
	}
	if ring != nil {
		for _, e := range ring.Entries {
			if k, ok := e.key(); ok {
				addLegacy(k)
			}
		}
	}
	for _, k := range extra {
		addLegacy(k)
	}
	cur := rk.Current
	ordered := orderKeys(all, cur)
	f := &keyringFile{Current: cur}
	for _, k := range ordered {
		f.Entries = append(f.Entries, k.entry())
	}
	_ = c.ring.Save(f)
	c.setKeys(ordered, KeysReady, true, false)
	return nil
}

// noServerKey — сервер каже «ключа нема».
func (c *ChatCrypto) noServerKey(ctx context.Context, legacy *ringKey, ring *keyringFile) error {
	if ring != nil {
		var srv []keyringEntry
		for _, e := range ring.Entries {
			if e.Kind == kindServer && e.Version >= 1 {
				srv = append(srv, e)
			}
		}
		if len(srv) > 0 {
			return c.reupload(ctx, srv, legacy, ring)
		}
	}
	published, found, perr := c.publishedKey()
	if perr != nil {
		return c.offlineFallback(legacy, ring)
	}
	switch {
	case !found:
		if legacy != nil {
			return c.uploadFirst(ctx, *legacy, legacy, ring)
		}
		pub, sec, err := GenerateIdentity()
		if err != nil {
			return err
		}
		return c.uploadFirst(ctx, ringKey{kind: kindServer, pub: pub, sec: sec, created: time.Now().UnixMilli()}, nil, ring)
	case legacy != nil && legacy.pub == published:
		return c.uploadFirst(ctx, *legacy, legacy, ring)
	default:
		var keys []ringKey
		if legacy != nil {
			keys = append(keys, *legacy)
		}
		c.setKeys(keys, KeysNeedRecovery, false, false)
		return nil
	}
}

func (c *ChatCrypto) publishedKey() (PublicKey, bool, error) {
	if c.ownID == nil || c.client == nil {
		return PublicKey{}, false, ErrKeysPending
	}
	id := c.ownID()
	if id == "" {
		return PublicKey{}, false, ErrKeysPending
	}
	pub, err := c.client.FetchPeerPublicKey(id)
	if errors.Is(err, ErrKeyNotFound) {
		return PublicKey{}, false, nil
	}
	if err != nil {
		return PublicKey{}, false, err
	}
	return pub, true, nil
}

func (c *ChatCrypto) uploadFirst(ctx context.Context, k ringKey, legacy *ringKey, ring *keyringFile) error {
	rk, err := c.remote.PutKey(ctx, 1, EncodePublicKey(k.pub), b64StdEncode(k.sec[:]))
	var cf *RemoteConflict
	switch {
	case err == nil:
		return c.adopt(rk, legacy, ring, k)
	case errors.As(err, &cf):
		return c.adopt(cf.Keys, legacy, ring, k)
	case errors.Is(err, ErrDeviceRevoked):
		return err
	default:
		return c.offlineFallback(legacy, ring)
	}
}

func (c *ChatCrypto) reupload(ctx context.Context, entries []keyringEntry, legacy *ringKey, ring *keyringFile) error {
	var last *RemoteKeys
	for _, e := range entries {
		rk, err := c.remote.PutKey(ctx, e.Version, e.PublicKey, e.SecretKey)
		var cf *RemoteConflict
		switch {
		case err == nil:
			last = rk
		case errors.As(err, &cf):
			return c.adopt(cf.Keys, legacy, ring)
		case errors.Is(err, ErrDeviceRevoked):
			return err
		default:
			return c.offlineFallback(legacy, ring)
		}
	}
	return c.adopt(last, legacy, ring)
}

// offlineFallback — сервер недоступний.
func (c *ChatCrypto) offlineFallback(legacy *ringKey, ring *keyringFile) error {
	var keys []ringKey
	cur := 0
	if ring != nil {
		cur = ring.Current
		for _, e := range ring.Entries {
			if k, ok := e.key(); ok {
				keys = append(keys, k)
			}
		}
	}
	if legacy != nil {
		dup := false
		for _, k := range keys {
			if k.pub == legacy.pub {
				dup = true
			}
		}
		if !dup {
			keys = append(keys, *legacy)
		}
	}
	if len(keys) == 0 {
		return ErrKeysPending
	}
	c.setKeys(orderKeys(keys, cur), KeysReady, ring != nil, true)
	return nil
}

// Rotate створює нову версію ключа чату (після «Це не я» / екстреної ротації).
func (c *ChatCrypto) Rotate(version int) error {
	if c.remote == nil {
		return ErrNotSupported
	}
	if err := c.Init(); err != nil {
		return err
	}
	c.initMu.Lock()
	defer c.initMu.Unlock()
	c.mu.Lock()
	if c.state != KeysReady || !c.managed {
		c.mu.Unlock()
		return ErrKeysPending
	}
	if version <= 0 {
		for _, k := range c.keys {
			if k.kind == kindServer && k.version >= version {
				version = k.version + 1
			}
		}
	}
	c.mu.Unlock()
	pub, sec, err := GenerateIdentity()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
	defer cancel()
	rk, err := c.remote.PutKey(ctx, version, EncodePublicKey(pub), b64StdEncode(sec[:]))
	var cf *RemoteConflict
	switch {
	case err == nil:
		return c.adoptFromRotation(rk)
	case errors.As(err, &cf):
		return c.adoptFromRotation(cf.Keys)
	default:
		return err
	}
}

func (c *ChatCrypto) adoptFromRotation(rk *RemoteKeys) error {
	legacy, err := c.loadLegacy()
	if err != nil {
		return err
	}
	ring, err := c.loadRing()
	if err != nil {
		return err
	}
	c.mu.Lock()
	extra := append([]ringKey(nil), c.keys...)
	c.mu.Unlock()
	return c.adopt(rk, legacy, ring, extra...)
}

// ResetKeys — користувач свідомо погодився почати чат «з чистого аркуша» (стан need_recovery).
func (c *ChatCrypto) ResetKeys() error {
	if c.remote == nil {
		return ErrNotSupported
	}
	c.initMu.Lock()
	defer c.initMu.Unlock()
	c.mu.Lock()
	st, local := c.state, c.localMode
	c.mu.Unlock()
	if st != KeysNeedRecovery {
		return ErrBadInput
	}
	if local {
		if err := c.initLocalOnly(); err != nil {
			return err
		}
		c.mu.Lock()
		c.localMode = true
		c.mu.Unlock()
		return nil
	}
	legacy, err := c.loadLegacy()
	if err != nil {
		return err
	}
	ring, err := c.loadRing()
	if err != nil {
		return err
	}
	pub, sec, err := GenerateIdentity()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
	defer cancel()
	return c.uploadFirst(ctx, ringKey{kind: kindServer, pub: pub, sec: sec, created: time.Now().UnixMilli()}, legacy, ring)
}

// PublicKeyB64 — поточний публічний ключ (base64).
func (c *ChatCrypto) PublicKeyB64() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loaded || len(c.keys) == 0 {
		return ""
	}
	return EncodePublicKey(c.keys[0].pub)
}

// PublishOwnKey: якщо ключ керує сервер — він сам публікує публічну частину разом із конвертом.
func (c *ChatCrypto) PublishOwnKey() error {
	if err := c.Init(); err != nil {
		return err
	}
	c.mu.Lock()
	managed, st := c.managed, c.state
	c.mu.Unlock()
	if managed || st != KeysReady {
		return nil
	}
	err := c.client.RegisterOwnPublicKey(c.PublicKeyB64())
	var ae *APIError
	if errors.As(err, &ae) && ae.Code == "key_managed" {
		return nil
	}
	return err
}

func (c *ChatCrypto) ready() ([]ringKey, error) {
	if err := c.Init(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.keys) == 0 {
		if c.state == KeysNeedRecovery {
			return nil, ErrKeysNeedRecovery
		}
		return nil, ErrKeysPending
	}
	return append([]ringKey(nil), c.keys...), nil
}

// sharedWith — спільний секрет «мій поточний × його поточний» (з кеша; ключ друга береться один раз).
func (c *ChatCrypto) sharedWith(accountID string) (SharedKey, error) {
	keys, err := c.ready()
	if err != nil {
		return SharedKey{}, err
	}
	if !ValidAccountID(accountID) {
		return SharedKey{}, ErrBadInput
	}
	c.mu.Lock()
	sk, ok := c.peers[accountID]
	fresh := ok && time.Since(c.peerAt[accountID]) < peerTTL
	c.mu.Unlock()
	if fresh {
		return sk, nil
	}

	pub, err := c.client.FetchPeerPublicKey(accountID)
	if err != nil {
		if ok {
			return sk, nil
		}
		return SharedKey{}, err
	}
	sk = Precompute(pub, keys[0].sec)
	c.mu.Lock()
	c.peers[accountID] = sk
	c.peerPub[accountID] = pub
	c.peerAt[accountID] = time.Now()
	c.mu.Unlock()
	return sk, nil
}

// plainNonce — позначка «простого» режиму в полі nonce: поле ciphertext тоді містить base64(UTF-8 текст).
var plainNonce = base64.StdEncoding.EncodeToString([]byte("shaurma-plain-v1"))

// EncryptFor готує текст до відправки.
func (c *ChatCrypto) EncryptFor(accountID, text string) (ciphertextB64, nonceB64 string, err error) {
	if !ValidAccountID(accountID) {
		return "", "", ErrBadInput
	}
	clean := CleanMessage(text, MaxPlaintextBytes)
	if clean == "" {
		return "", "", ErrBadInput
	}
	if len([]byte(clean)) > MaxPlaintextBytes {
		return "", "", ErrCryptoTooLarge
	}
	return base64.StdEncoding.EncodeToString([]byte(clean)), plainNonce, nil
}

// encryptE2E — старий режим (NaCl box, ключі пристроїв).
func (c *ChatCrypto) encryptE2E(accountID, text string) (ciphertextB64, nonceB64 string, err error) {
	clean := CleanMessage(text, MaxPlaintextBytes)
	if clean == "" {
		return "", "", ErrBadInput
	}
	if len([]byte(clean)) > MaxPlaintextBytes {
		return "", "", ErrCryptoTooLarge
	}
	c.mu.Lock()
	notReady := c.loaded && c.state == KeysNeedRecovery
	c.mu.Unlock()
	if notReady {
		return "", "", ErrKeysNeedRecovery
	}
	sk, err := c.sharedWith(accountID)
	if err != nil {
		return "", "", err
	}
	return Encrypt(sk, []byte(clean))
}

// DecryptFrom розшифровує отримане від/для співрозмовника.
func (c *ChatCrypto) DecryptFrom(accountID, ciphertextB64, nonceB64 string) (string, error) {
	if nonceB64 == plainNonce {
		if len(ciphertextB64) > maxCiphertextB64Len {
			return "", ErrCryptoDecryptFail
		}
		raw, derr := base64.StdEncoding.DecodeString(ciphertextB64)
		if derr != nil || len(raw) == 0 || len(raw) > MaxPlaintextBytes {
			return "", ErrCryptoDecryptFail
		}
		clean := CleanMessage(string(raw), MaxPlaintextBytes)
		if clean == "" {
			return "", ErrCryptoDecryptFail
		}
		return clean, nil
	}
	keys, err := c.ready()
	if err != nil {
		return "", err
	}
	if !ValidAccountID(accountID) {
		return "", ErrBadInput
	}
	if sk, err := c.sharedWith(accountID); err == nil {
		if pt, e := Decrypt(sk, ciphertextB64, nonceB64); e == nil {
			return string(pt), nil
		}
	} else if errors.Is(err, ErrBadInput) || errors.Is(err, ErrDeviceRevoked) {
		return "", err
	}
	if pt, ok := c.decryptSlow(accountID, ciphertextB64, nonceB64, keys); ok {
		return pt, nil
	}
	if c.refreshPeer(accountID) {
		if sk, err := c.sharedWith(accountID); err == nil {
			if pt, e := Decrypt(sk, ciphertextB64, nonceB64); e == nil {
				return string(pt), nil
			}
		}
		if pt, ok := c.decryptSlow(accountID, ciphertextB64, nonceB64, keys); ok {
			return pt, nil
		}
	}
	{
		_f := c.Resync
		go func() {
			defer crashguard.Recover("c.Resync")
			_f()
		}()
	}
	return "", ErrCryptoDecryptFail
}

// refreshPeer скидає кеш ключів співрозмовника.
func (c *ChatCrypto) refreshPeer(accountID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.peerRetry[accountID]) < peerRefreshGap {
		return false
	}
	c.peerRetry[accountID] = time.Now()
	delete(c.peers, accountID)
	delete(c.peerPub, accountID)
	delete(c.peerAt, accountID)
	delete(c.hist, accountID)
	return true
}

func (c *ChatCrypto) peerKeys(accountID string) []PublicKey {
	c.mu.Lock()
	h, ok := c.hist[accountID]
	cur, haveCur := c.peerPub[accountID]
	c.mu.Unlock()
	if !ok || time.Since(h.fetched) > histTTL {
		keys, err := c.client.FetchPeerKeyHistory(accountID)
		if err != nil {
			keys = nil
		}
		h = peerHist{keys: keys, fetched: time.Now()}
		c.mu.Lock()
		c.hist[accountID] = h
		c.mu.Unlock()
	}
	var out []PublicKey
	seen := map[PublicKey]bool{}
	if haveCur {
		out = append(out, cur)
		seen[cur] = true
	}
	for _, k := range h.keys {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

func (c *ChatCrypto) decryptSlow(accountID, ct, nonce string, keys []ringKey) (string, bool) {
	for _, peer := range c.peerKeys(accountID) {
		for _, mine := range keys {
			ck := EncodePublicKey(mine.pub) + "|" + EncodePublicKey(peer)
			c.mu.Lock()
			sk, ok := c.pairs[ck]
			c.mu.Unlock()
			if !ok {
				sk = Precompute(peer, mine.sec)
				c.mu.Lock()
				c.pairs[ck] = sk
				c.mu.Unlock()
			}
			if pt, err := Decrypt(sk, ct, nonce); err == nil {
				return string(pt), true
			}
		}
	}
	return "", false
}

// Forget стерти спільні секрети співрозмовника.
func (c *ChatCrypto) Forget(accountID string) {
	c.mu.Lock()
	delete(c.peers, accountID)
	delete(c.peerPub, accountID)
	delete(c.peerAt, accountID)
	delete(c.hist, accountID)
	c.mu.Unlock()
}
