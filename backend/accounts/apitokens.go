package accounts

import (
	"errors"
	"strings"
	"time"
)

// API tokens let tools act as a user without a browser session — today
// the MCP endpoint (/api/mcp), which coding agents such as opencode call
// with "Authorization: Bearer <token>". A token is good for that endpoint
// only (see api.authenticate), is stored as a SHA-256 hash like session
// tokens, is shown once at creation and stays valid until its owner
// revokes it or the account is deactivated.

// APIToken is a user's named token.
type APIToken struct {
	ID         string    `json:"id"`
	UserID     string    `json:"userId"`
	Name       string    `json:"name"`
	TokenHash  string    `json:"tokenHash"`
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt,omitzero"`
}

// APITokenPrefix starts every token, so a leaked one is recognizable (and
// secret scanners can flag it).
const APITokenPrefix = "nxt_"

const (
	maxTokenName     = 60
	maxTokensPerUser = 20
	defaultTokenName = "MCP client"
)

var (
	ErrTokenInvalid  = errors.New("API token invalid or revoked")
	ErrTooManyTokens = errors.New("you have the maximum number of API tokens; revoke one first")
)

// CreateAPIToken creates a token for the user and returns it (the only
// time it is visible) with its record.
func (s *Store) CreateAPIToken(userID, name string) (string, APIToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok, err := s.activeUser(userID); err != nil {
		return "", APIToken{}, err
	} else if !ok {
		return "", APIToken{}, ErrNotFound
	}
	tokens, err := s.tokens.load()
	if err != nil {
		return "", APIToken{}, err
	}
	n := 0
	for _, t := range tokens {
		if t.UserID == userID {
			n++
		}
	}
	if n >= maxTokensPerUser {
		return "", APIToken{}, ErrTooManyTokens
	}
	token := APITokenPrefix + randomToken()
	rec := APIToken{
		ID:        randomID(),
		UserID:    userID,
		Name:      tokenName(name),
		TokenHash: hashToken(token),
		CreatedAt: s.now().UTC(),
	}
	if err := s.tokens.save(append(tokens, rec)); err != nil {
		return "", APIToken{}, err
	}
	return token, rec, nil
}

// APITokenUser resolves a token to its record and active user. Use is
// recorded at most hourly.
func (s *Store) APITokenUser(token string) (APIToken, User, error) {
	if !strings.HasPrefix(token, APITokenPrefix) {
		return APIToken{}, User{}, ErrTokenInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tokens, err := s.tokens.load()
	if err != nil {
		return APIToken{}, User{}, err
	}
	hash := hashToken(token)
	for i, t := range tokens {
		if t.TokenHash != hash {
			continue
		}
		user, ok, err := s.activeUser(t.UserID)
		if err != nil {
			return APIToken{}, User{}, err
		}
		if !ok {
			return APIToken{}, User{}, ErrTokenInvalid
		}
		if now := s.now().UTC(); now.Sub(t.LastUsedAt) > touchEvery {
			tokens[i].LastUsedAt = now
			t.LastUsedAt = now
			_ = s.tokens.save(tokens)
		}
		return t, user, nil
	}
	return APIToken{}, User{}, ErrTokenInvalid
}

// APITokens returns the user's tokens, newest first.
func (s *Store) APITokens(userID string) ([]APIToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tokens, err := s.tokens.load()
	if err != nil {
		return nil, err
	}
	out := []APIToken{}
	for i := len(tokens) - 1; i >= 0; i-- {
		if tokens[i].UserID == userID {
			out = append(out, tokens[i])
		}
	}
	return out, nil
}

// DeleteAPIToken revokes one of the user's tokens; it stops working with
// the next request. Other users' tokens are ErrNotFound.
func (s *Store) DeleteAPIToken(userID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tokens, err := s.tokens.load()
	if err != nil {
		return err
	}
	for i := range tokens {
		if tokens[i].ID == id && tokens[i].UserID == userID {
			return s.tokens.save(append(tokens[:i:i], tokens[i+1:]...))
		}
	}
	return ErrNotFound
}

func tokenName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return defaultTokenName
	}
	if r := []rune(name); len(r) > maxTokenName {
		name = string(r[:maxTokenName])
	}
	return name
}
