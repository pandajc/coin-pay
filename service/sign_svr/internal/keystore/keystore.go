// Package keystore sign_svr 私钥库（td_v3 §6.3 方案 B：助记词制）
//
// 引擎：LevelDB（github.com/syndtr/goleveldb），目录 .data/sign_svr/（.gitignore）。
// value 一律 AES-256-GCM 密文（key = SHA256(SecretEncKey)，本地演示；生产换 KMS/HSM）。
//
// 任何私钥都不单独落盘：助记词加密存储，父/子私钥全部按需派生（内存即用即毁）。
//
// Key 空间（td_v3 §6.3 seed:{seq} + meta:seed:current 风格）：
//
//	seed:{seq}        → 加密 JSON{mnemonic, created_at}（多种子轮换预留，可多份）
//	meta:seed:current → 当前种子 seq（8B 大端）
//	meta:parent:index → BIP44 父地址索引高水位（8B 大端 = 下一个可用 index）
//	parent:{addr}     → 加密 JSON{addr, index, chain_id}（addr→BIP44 index 反查表，不含私钥）
//	audit:{seq}       → 审计事件 JSON（不含任何密钥材料）
package keystore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/syndtr/goleveldb/leveldb"
	"github.com/tyler-smith/go-bip39"
	"github.com/zeromicro/go-zero/core/logx"
)

// SeedRecord 种子记录（整条 JSON 加密落盘）
type SeedRecord struct {
	Mnemonic  string    `json:"mnemonic"` // 12 词助记词（唯一密钥材料）
	CreatedAt time.Time `json:"created_at"`
}

// ParentEntry 父地址反查表条目（不含私钥）
type ParentEntry struct {
	Addr    string `json:"addr"`     // 父地址
	Index   uint32 `json:"index"`    // BIP44 地址索引 m/44'/60'/0'/0/{index}
	ChainID int64  `json:"chain_id"` // 生成时归属链
	SeedSeq int64  `json:"seed_seq"` // 生成时所在种子（多种子轮换后按此种子派生补签）
}

// ErrNotFound 键不存在
var ErrNotFound = errors.New("keystore: not found")

const (
	valVer  = 0x01 // 密文版本：v1 = ver || nonce || ct
	nonceSz = 12
)

// Store 私钥库句柄
type Store struct {
	db   *leveldb.DB
	aead cipher.AEAD

	parentIdx atomic.Uint64 // 内存父索引高水位缓存
	mu        atomic.Bool   // mnemonic 引导单飞
}

// Open 打开（不存在自动创建）并绑定加密 key
func Open(dir, secretKey string) (*Store, error) {
	db, err := leveldb.OpenFile(dir, nil)
	if err != nil {
		return nil, fmt.Errorf("keystore: open leveldb %s: %w", dir, err)
	}
	sum := sha256.Sum256([]byte(secretKey))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("keystore: aes cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("keystore: gcm: %w", err)
	}
	s := &Store{db: db, aead: aead}
	if raw, err := db.Get([]byte("meta:parent:index"), nil); err == nil && len(raw) == 8 {
		s.parentIdx.Store(binary.BigEndian.Uint64(raw))
	}
	return s, nil
}

// CurrentMnemonicWithSeq 当前助记词 + 种子序号（登记到 ParentEntry 供轮换后补签）
func (s *Store) CurrentMnemonicWithSeq() (int64, string, error) {
	// 无种子时自动引导（GenerateParents 直调场景）
	if raw, gErr := s.db.Get([]byte("meta:seed:current"), nil); gErr != nil || len(raw) != 8 {
		if _, bErr := s.CurrentMnemonic(); bErr != nil {
			return 0, "", bErr
		}
	}
	raw, err := s.db.Get([]byte("meta:seed:current"), nil)
	if err != nil {
		return 0, "", err
	}
	if len(raw) != 8 {
		return 0, "", errors.New("keystore: bad current seed meta")
	}
	seq := int64(binary.BigEndian.Uint64(raw))
	rec, err := s.getSeed(seq)
	if err != nil {
		return 0, "", err
	}
	return seq, rec.Mnemonic, nil
}

// ShouldRotate 当前种子派生地址数达阈值（多种子自动轮换，td_v3 §6.2）
func (s *Store) ShouldRotate(threshold int64) bool {
	if threshold <= 0 {
		return false
	}
	return int64(s.parentIdx.Load()) >= threshold
}

// RotateSeed 生成新种子并切换（旧种子保留用于旧地址补签）
func (s *Store) RotateSeed() (string, error) {
	mnemonic, err := bip39Generate()
	if err != nil {
		return "", err
	}
	seq, err := s.nextSeedSeq()
	if err != nil {
		return "", err
	}
	if err := s.putSeed(seq, &SeedRecord{Mnemonic: mnemonic, CreatedAt: time.Now()}); err != nil {
		return "", err
	}
	var cur [8]byte
	binary.BigEndian.PutUint64(cur[:], uint64(seq))
	if err := s.db.Put([]byte("meta:seed:current"), cur[:], nil); err != nil {
		return "", err
	}
	s.Audit("rotate_seed", fmt.Sprintf("seed:%d", seq), "种子轮换")
	logx.Infof("[sign_svr] 种子已轮换 → seed:%d", seq)
	return mnemonic, nil
}

// MnemonicBySeq 指定种子序号的助记词（旧地址补签用）
func (s *Store) MnemonicBySeq(seq int64) (string, error) {
	rec, err := s.getSeed(seq)
	if err != nil {
		return "", err
	}
	return rec.Mnemonic, nil
}

// CurrentMnemonic 取当前助记词；首次调用自动生成（td_v3 "sign_svr init" 自动引导）
func (s *Store) CurrentMnemonic() (string, error) {
	raw, err := s.db.Get([]byte("meta:seed:current"), nil)
	if errors.Is(err, leveldb.ErrNotFound) {
		return s.bootstrapMnemonic()
	}
	if err != nil {
		return "", fmt.Errorf("keystore: get current seed: %w", err)
	}
	rec, err := s.getSeed(int64(binary.BigEndian.Uint64(raw)))
	if err != nil {
		return "", err
	}
	return rec.Mnemonic, nil
}

func (s *Store) bootstrapMnemonic() (string, error) {
	if !s.mu.CompareAndSwap(false, true) { // 并发首调只引导一次，输者重读
		for i := 0; i < 50; i++ {
			if raw, err := s.db.Get([]byte("meta:seed:current"), nil); err == nil && len(raw) == 8 {
				rec, gErr := s.getSeed(int64(binary.BigEndian.Uint64(raw)))
				if gErr == nil {
					return rec.Mnemonic, nil
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
		return "", errors.New("keystore: bootstrap race")
	}
	defer s.mu.Store(false)

	mnemonic, err := bip39Generate()
	if err != nil {
		return "", err
	}
	seq, err := s.nextSeedSeq()
	if err != nil {
		return "", err
	}
	if err := s.putSeed(seq, &SeedRecord{Mnemonic: mnemonic, CreatedAt: time.Now()}); err != nil {
		return "", err
	}
	var cur [8]byte
	binary.BigEndian.PutUint64(cur[:], uint64(seq))
	if err := s.db.Put([]byte("meta:seed:current"), cur[:], nil); err != nil {
		return "", fmt.Errorf("keystore: set current seed: %w", err)
	}
	s.Audit("bootstrap_seed", fmt.Sprintf("seed:%d", seq), "12 词助记词已生成并加密落库")
	logx.Infof("[sign_svr] 新助记词已生成（seed:%d，AES-GCM 加密存 %s）", seq, "LevelDB")
	return mnemonic, nil
}

func (s *Store) nextSeedSeq() (int64, error) {
	raw, err := s.db.Get([]byte("meta:seed:seq"), nil)
	var last int64
	if err == nil && len(raw) == 8 {
		last = int64(binary.BigEndian.Uint64(raw))
	} else if err != nil && !errors.Is(err, leveldb.ErrNotFound) {
		return 0, err
	}
	return last + 1, nil
}

func (s *Store) getSeed(seq int64) (*SeedRecord, error) {
	sealed, err := s.db.Get([]byte(fmt.Sprintf("seed:%d", seq)), nil)
	if err != nil {
		return nil, fmt.Errorf("keystore: get seed %d: %w", seq, err)
	}
	plain, err := s.decrypt(sealed)
	if err != nil {
		return nil, err
	}
	var rec SeedRecord
	if err := json.Unmarshal(plain, &rec); err != nil {
		return nil, fmt.Errorf("keystore: unmarshal seed: %w", err)
	}
	return &rec, nil
}

func (s *Store) putSeed(seq int64, rec *SeedRecord) error {
	plain, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	sealed, err := s.encrypt(plain)
	if err != nil {
		return err
	}
	if err := s.db.Put([]byte(fmt.Sprintf("seed:%d", seq)), sealed, nil); err != nil {
		return fmt.Errorf("keystore: put seed: %w", err)
	}
	var raw [8]byte
	binary.BigEndian.PutUint64(raw[:], uint64(seq))
	return s.db.Put([]byte("meta:seed:seq"), raw[:], nil)
}

// NextParentIndex 分配下一个 BIP44 父地址索引（单调递增，跨批不重复）
func (s *Store) NextParentIndex() uint32 {
	return uint32(s.parentIdx.Add(1)) - 1 // 首次调用返回 0
}

// PutParent 登记父地址反查表（addr→index）并持久化高水位
func (s *Store) PutParent(e *ParentEntry) error {
	plain, err := json.Marshal(e)
	if err != nil {
		return err
	}
	sealed, err := s.encrypt(plain)
	if err != nil {
		return err
	}
	if err := s.db.Put([]byte("parent:"+e.Addr), sealed, nil); err != nil {
		return fmt.Errorf("keystore: put parent: %w", err)
	}
	var raw [8]byte
	binary.BigEndian.PutUint64(raw[:], s.parentIdx.Load())
	return s.db.Put([]byte("meta:parent:index"), raw[:], nil)
}

// GetParent 由父地址反查 BIP44 index
func (s *Store) GetParent(addr string) (*ParentEntry, error) {
	sealed, err := s.db.Get([]byte("parent:"+addr), nil)
	if errors.Is(err, leveldb.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("keystore: get parent: %w", err)
	}
	plain, err := s.decrypt(sealed)
	if err != nil {
		return nil, err
	}
	var e ParentEntry
	if err := json.Unmarshal(plain, &e); err != nil {
		return nil, fmt.Errorf("keystore: unmarshal parent: %w", err)
	}
	return &e, nil
}

// WalletRecord 平台钱包记录（sweep/fee/cold/operator；整条 JSON 加密落盘）
type WalletRecord struct {
	Addr string `json:"addr"` // ETH EOA 地址
	Priv []byte `json:"priv"` // 32B 原始私钥（不出本库）
}

// WalletRefs 平台钱包 key_ref 全集（refund=退款出金钱包：固定单一来源，扫链按 from 识别退款交易）
var WalletRefs = []string{"sweep", "fee", "operator", "cold", "refund"}

// WalletKey LevelDB key：wallet:{ref}
func WalletKey(ref string) []byte {
	return []byte("wallet:" + ref)
}

// EnsureWallet 取平台钱包：优先导入私钥（ImportedPriv，本地 anvil 预置地址），
// 未导入则随机生成（启动引导；地址后续配置到合约/对账）
func (s *Store) EnsureWallet(ref string, importedPriv []byte) (*WalletRecord, error) {
	if importedPriv != nil {
		return s.importWallet(ref, importedPriv)
	}
	if rec, err := s.GetWallet(ref); err == nil {
		return rec, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	priv, err := crypto.GenerateKey()
	if err != nil {
		return nil, fmt.Errorf("keystore: generate wallet %s: %w", ref, err)
	}
	rec := &WalletRecord{
		Addr: crypto.PubkeyToAddress(priv.PublicKey).Hex(),
		Priv: crypto.FromECDSA(priv),
	}
	plain, err := json.Marshal(rec)
	if err != nil {
		return nil, err
	}
	sealed, err := s.encrypt(plain)
	if err != nil {
		return nil, err
	}
	if err := s.db.Put(WalletKey(ref), sealed, nil); err != nil {
		return nil, fmt.Errorf("keystore: put wallet %s: %w", ref, err)
	}
	s.Audit("bootstrap_wallet", "wallet:"+ref, rec.Addr)
	return rec, nil
}

// importWallet 导入（配置注入的本地 anvil 预置私钥）；已存在同钥则跳过
func (s *Store) importWallet(ref string, privBytes []byte) (*WalletRecord, error) {
	if existing, err := s.GetWallet(ref); err == nil {
		if hexEq(existing.Priv, privBytes) {
			return existing, nil
		}
		logx.Errorf("[sign_svr] wallet:%s 已存在且与导入私钥不一致，保留原值（请核对 .data 目录）", ref)
		return existing, nil
	}
	priv, err := crypto.ToECDSA(privBytes)
	if err != nil {
		return nil, fmt.Errorf("keystore: import wallet %s: %w", ref, err)
	}
	rec := &WalletRecord{
		Addr: crypto.PubkeyToAddress(priv.PublicKey).Hex(),
		Priv: crypto.FromECDSA(priv),
	}
	plain, _ := json.Marshal(rec)
	sealed, err := s.encrypt(plain)
	if err != nil {
		return nil, err
	}
	if err := s.db.Put(WalletKey(ref), sealed, nil); err != nil {
		return nil, err
	}
	s.Audit("import_wallet", "wallet:"+ref, rec.Addr)
	logx.Infof("[sign_svr] wallet:%s 已导入（%s）", ref, rec.Addr)
	return rec, nil
}

func hexEq(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// GetWallet 读平台钱包（仅 sign_svr 内部签名路径使用）
func (s *Store) GetWallet(ref string) (*WalletRecord, error) {
	sealed, err := s.db.Get(WalletKey(ref), nil)
	if errors.Is(err, leveldb.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("keystore: get wallet: %w", err)
	}
	plain, err := s.decrypt(sealed)
	if err != nil {
		return nil, err
	}
	var rec WalletRecord
	if err := json.Unmarshal(plain, &rec); err != nil {
		return nil, fmt.Errorf("keystore: unmarshal wallet: %w", err)
	}
	return &rec, nil
}

// Audit 追加审计事件（不含任何密钥材料）
func (s *Store) Audit(action, ref, detail string) {
	body, _ := json.Marshal(map[string]any{
		"ts": time.Now().Format(time.RFC3339), "action": action, "ref": ref, "detail": detail,
	})
	sealed, err := s.encrypt(body)
	if err != nil {
		logx.Errorf("keystore: audit seal: %v", err)
		return
	}
	seq := time.Now().UnixNano()
	if err := s.db.Put([]byte(fmt.Sprintf("audit:%d", seq)), sealed, nil); err != nil {
		logx.Errorf("keystore: audit put: %v", err)
	}
}

func (s *Store) encrypt(plain []byte) ([]byte, error) {
	nonce := make([]byte, nonceSz)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("keystore: nonce: %w", err)
	}
	out := make([]byte, 0, 1+nonceSz+len(plain)+s.aead.Overhead())
	out = append(out, valVer)
	out = append(out, nonce...)
	out = s.aead.Seal(out, nonce, plain, nil)
	return out, nil
}

func (s *Store) decrypt(sealed []byte) ([]byte, error) {
	if len(sealed) < 1+nonceSz+s.aead.Overhead() || sealed[0] != valVer {
		return nil, errors.New("keystore: bad ciphertext envelope")
	}
	plain, err := s.aead.Open(nil, sealed[1:1+nonceSz], sealed[1+nonceSz:], nil)
	if err != nil {
		return nil, fmt.Errorf("keystore: open gcm: %w", err)
	}
	return plain, nil
}

// Close 落盘关闭
func (s *Store) Close() error {
	return s.db.Close()
}

// bip39Generate 解耦依赖（方便单测替换）
var bip39Generate = func() (string, error) {
	entropy, err := bip39.NewEntropy(128)
	if err != nil {
		return "", err
	}
	return bip39.NewMnemonic(entropy)
}
