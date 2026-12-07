package utils

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims 是 JWT 载荷。Role 仅供参考，鉴权时以数据库中的最新角色为准；
// TokenVersion 与 User.TokenVersion 比对，不一致说明用户已修改密码，token 作废。
type Claims struct {
	UserID       uint   `json:"user_id"`
	Username     string `json:"username"`
	Role         string `json:"role"`
	TokenVersion int    `json:"tv"`
	jwt.RegisteredClaims
}

// TokenSubject 描述签发 token 所需的用户信息
type TokenSubject struct {
	UserID       uint
	Username     string
	Role         string
	TokenVersion int
}

// GenerateToken 为 subject 签发 HS256 JWT，有效期为 expireHours 小时。
func GenerateToken(subject TokenSubject, secret string, expireHours int) (string, error) {
	now := time.Now()
	claims := Claims{
		UserID:       subject.UserID,
		Username:     subject.Username,
		Role:         subject.Role,
		TokenVersion: subject.TokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(expireHours) * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// ParseToken 校验签名、算法与有效期，成功时返回 claims。
func ParseToken(tokenStr, secret string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		// 显式校验签名算法，防御 algorithm-confusion 攻击
		// （比如伪造 alg:none 或将 HS 与 RS 算法混用）
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}
	return nil, jwt.ErrSignatureInvalid
}
