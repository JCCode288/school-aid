package web

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Claims hold only the person, the school and the session. Rights are read on every request.
type Claims struct {
	UserID    uuid.UUID `json:"uid"`
	SchoolID  uuid.UUID `json:"sch"`
	SessionID uuid.UUID `json:"sid"`
	jwt.RegisteredClaims
}

type Tokens struct {
	key []byte
	ttl time.Duration
}

func NewTokens(key []byte) *Tokens { return &Tokens{key: key, ttl: 15 * time.Minute} }

func (t *Tokens) Issue(user, school, session uuid.UUID, now time.Time) (string, time.Time, error) {
	exp := now.Add(t.ttl)
	c := Claims{UserID: user, SchoolID: school, SessionID: session, RegisteredClaims: jwt.RegisteredClaims{
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(exp),
	}}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(t.key)
	return s, exp, err
}

var ErrTokenExpired = errors.New("token expired")

func (t *Tokens) Parse(token string) (Claims, error) {
	var c Claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if errors.Is(err, jwt.ErrTokenExpired) {
		return c, ErrTokenExpired
	}
	return c, err
}
