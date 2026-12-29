package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"mk_parkir_v2/internal/http/middleware"
	"mk_parkir_v2/internal/modules/access"
)

var ErrCredentials = errors.New("Username atau kata sandi tidak sesuai.")
var ErrSetupClosed = errors.New("Akun awal sudah dibuat. Silakan masuk.")
var ErrStoreAccess = errors.New("Store tersebut tidak dapat diakses.")

type Service struct {
	DB        *sql.DB
	Access    *access.Service
	TTL       time.Duration
	dummyHash []byte
}

func NewService(db *sql.DB, permissions *access.Service, ttl time.Duration) (*Service, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte("invalid-login-placeholder"), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &Service{DB: db, Access: permissions, TTL: ttl, dummyHash: hash}, nil
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	var exists bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users)`).Scan(&exists)
	return !exists, err
}

func ValidateSetup(name, username, password, confirmation string) error {
	if len(strings.TrimSpace(name)) == 0 || utf8.RuneCountInString(name) > 150 {
		return errors.New("Nama wajib diisi, maksimal 150 karakter.")
	}
	if len(username) < 3 || len(username) > 50 {
		return errors.New("Username harus 3–50 karakter.")
	}
	for _, r := range username {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '.' || r == '-') {
			return errors.New("Username hanya boleh memakai huruf, angka, titik, garis bawah, atau tanda minus.")
		}
	}
	if utf8.RuneCountInString(password) < 6 || len(password) > 72 {
		return errors.New("Kata sandi minimal 6 karakter dan maksimal 72 byte.")
	}
	if password != confirmation {
		return errors.New("Konfirmasi kata sandi belum sama.")
	}
	return nil
}

func (s *Service) Setup(ctx context.Context, name, username, password, confirmation string) error {
	name, username = strings.TrimSpace(name), strings.TrimSpace(username)
	if err := ValidateSetup(name, username, password, confirmation); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var roleID uint64
	// Kunci role yang sama agar dua request setup tidak bisa membuat dua akun awal.
	if err := tx.QueryRowContext(ctx, `SELECT id FROM roles WHERE name='superadmin' FOR UPDATE`).Scan(&roleID); err != nil {
		return fmt.Errorf("role superadmin belum tersedia: %w", err)
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count != 0 {
		return ErrSetupClosed
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO users(name,username,password_hash) VALUES(?,?,?)`, name, username, hash)
	if err != nil {
		return err
	}
	userID, err := result.LastInsertId()
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO user_global_roles(user_id,role_id) VALUES(?,?)`, userID, roleID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_id,action,entity_type,entity_id) VALUES(?,'auth.bootstrap','users',?)`, userID, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) Login(ctx context.Context, username, password, oldToken string) (string, error) {
	if len(username) > 100 || len(password) > 72 {
		return "", ErrCredentials
	}
	var id uint64
	var hash string
	var active bool
	err := s.DB.QueryRowContext(ctx, `SELECT id,password_hash,is_active FROM users WHERE username=?`, strings.TrimSpace(username)).Scan(&id, &hash, &active)
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
		return "", ErrCredentials
	}
	if err != nil {
		return "", err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil || !active {
		return "", ErrCredentials
	}
	token, err := middleware.Token()
	if err != nil {
		return "", err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if oldToken != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, HashToken(oldToken)); err != nil {
			return "", err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES(?,?,?)`, HashToken(token), id, time.Now().UTC().Add(s.TTL)); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_id,action,entity_type,entity_id) VALUES(?,'auth.login','users',?)`, id, id); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) Identity(ctx context.Context, token string) (*access.Identity, error) {
	if len(token) != 64 {
		return nil, sql.ErrNoRows
	}
	var user access.User
	var sessionID, selectedShiftID uint64
	var store sql.NullInt64
	err := s.DB.QueryRowContext(ctx, `SELECT u.id,u.name,u.username,s.id,s.active_store_id,COALESCE(s.selected_shift_id,0) FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.expires_at>UTC_TIMESTAMP(6) AND u.is_active=1`, HashToken(token)).Scan(&user.ID, &user.Name, &user.Username, &sessionID, &store, &selectedShiftID)
	if err != nil {
		return nil, err
	}
	identity, err := s.Access.Resolve(ctx, user, sessionID, store)
	if err != nil {
		return nil, err
	}
	identity.SelectedShiftID = selectedShiftID
	return identity, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, HashToken(token))
	return err
}

func (s *Service) SwitchStore(ctx context.Context, identity *access.Identity, storeID uint64) error {
	allowed := false
	for _, store := range identity.Stores {
		if store.ID == storeID {
			allowed = true
			break
		}
	}
	if !allowed {
		return ErrStoreAccess
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE sessions SET active_store_id=?,selected_shift_id=NULL WHERE id=? AND user_id=?`, storeID, identity.SessionID, identity.User.ID)
	return err
}
