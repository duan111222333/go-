package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	RoleAdmin      = "ADMIN"
	RoleDoctor     = "DOCTOR"
	RoleTechnician = "TECHNICIAN"
)

type User struct {
	Username     string `json:"username"`
	DisplayName  string `json:"display_name"`
	Role         string `json:"role"`
	PasswordHash string `json:"-"`
}

type Claims struct {
	Sub         string `json:"sub"`
	Role        string `json:"role"`
	DisplayName string `json:"display_name"`
	Iat         int64  `json:"iat"`
	Exp         int64  `json:"exp"`
}

type Service struct {
	secret []byte
	users  map[string]User
}

func NewServiceFromEnv() *Service {
	secret := strings.TrimSpace(os.Getenv("AUTH_SECRET"))
	if secret == "" {
		secret = "dev-secret-change-me"
	}

	users := parseUsers(os.Getenv("AUTH_USERS"))
	if len(users) == 0 {
		users = defaultUsers()
	}

	return &Service{secret: []byte(secret), users: users}
}

func defaultUsers() map[string]User {
	return map[string]User{
		"admin": {
			Username:     "admin",
			DisplayName:  "系统管理员",
			Role:         RoleAdmin,
			PasswordHash: passwordHash("admin123"),
		},
		"doctor": {
			Username:     "doctor",
			DisplayName:  "值班医生",
			Role:         RoleDoctor,
			PasswordHash: passwordHash("doctor123"),
		},
		"tech": {
			Username:     "tech",
			DisplayName:  "设备技师",
			Role:         RoleTechnician,
			PasswordHash: passwordHash("tech123"),
		},
	}
}

func parseUsers(raw string) map[string]User {
	users := map[string]User{}
	for _, item := range strings.Split(raw, ";") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.Split(item, ":")
		if len(parts) < 3 {
			continue
		}
		username := strings.TrimSpace(parts[0])
		password := parts[1]
		role := strings.ToUpper(strings.TrimSpace(parts[2]))
		displayName := username
		if len(parts) >= 4 && strings.TrimSpace(parts[3]) != "" {
			displayName = strings.TrimSpace(parts[3])
		}
		if username == "" || (role != RoleAdmin && role != RoleDoctor && role != RoleTechnician) {
			continue
		}
		users[username] = User{
			Username:     username,
			DisplayName:  displayName,
			Role:         role,
			PasswordHash: passwordHash(password),
		}
	}
	return users
}

func passwordHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func (s *Service) Authenticate(username, password string) (*User, error) {
	u, ok := s.users[username]
	if !ok {
		return nil, fmt.Errorf("invalid username or password")
	}
	if u.PasswordHash != passwordHash(password) {
		return nil, fmt.Errorf("invalid username or password")
	}
	return &u, nil
}

func (s *Service) IssueToken(user User, ttl time.Duration) (string, error) {
	now := time.Now().Unix()
	claims := Claims{
		Sub:         user.Username,
		Role:        user.Role,
		DisplayName: user.DisplayName,
		Iat:         now,
		Exp:         now + int64(ttl.Seconds()),
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	sig := signHMAC([]byte(encoded), s.secret)
	return encoded + "." + sig, nil
}

func (s *Service) VerifyToken(token string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid token")
	}
	encoded := parts[0]
	sig := parts[1]
	expected := signHMAC([]byte(encoded), s.secret)
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return nil, fmt.Errorf("invalid token signature")
	}
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("invalid token payload")
	}
	var claims Claims
	if err := json.Unmarshal(data, &claims); err != nil {
		return nil, fmt.Errorf("invalid token claims")
	}
	if time.Now().Unix() > claims.Exp {
		return nil, fmt.Errorf("token expired")
	}
	return &claims, nil
}

func signHMAC(msg, secret []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(msg)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
