package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

type operationGrant struct {
	user, sid string
	expires   time.Time
}

// Grants exist only in the privileged process and never contain passwords.
type grantStore struct {
	sync.Mutex
	grants   map[string]operationGrant
	attempts map[string][]time.Time
}

func (g *grantStore) permitAttempt(user string, now time.Time) bool {
	user = strings.ToLower(user)
	g.Lock()
	defer g.Unlock()
	if g.attempts == nil {
		g.attempts = map[string][]time.Time{}
	}
	for key, times := range g.attempts {
		if len(times) == 0 || now.Sub(times[len(times)-1]) >= time.Minute {
			delete(g.attempts, key)
		}
	}
	if len(g.attempts) >= 256 && g.attempts[user] == nil {
		return false
	}
	times := g.attempts[user]
	if len(times) >= 5 {
		return false
	}
	g.attempts[user] = append(times, now)
	return true
}

func (g *grantStore) clearAttempts(user string) {
	g.Lock()
	delete(g.attempts, strings.ToLower(user))
	g.Unlock()
}

func (g *grantStore) issue(user, sid string, now time.Time) (string, time.Time, error) {
	if !validUser.MatchString(user) || sid == "" {
		return "", time.Time{}, fmt.Errorf("invalid identity")
	}
	g.Lock()
	defer g.Unlock()
	if g.grants == nil {
		g.grants = map[string]operationGrant{}
	}
	for token, grant := range g.grants {
		if !now.Before(grant.expires) || (grant.user == user && grant.sid == sid) {
			delete(g.grants, token)
		}
	}
	if len(g.grants) >= 128 {
		return "", time.Time{}, fmt.Errorf("authorization limit reached")
	}
	token, expires := randomID(), now.Add(5*time.Minute)
	g.grants[token] = operationGrant{user, sid, expires}
	time.AfterFunc(5*time.Minute, func() { g.revoke(token) })
	return token, expires, nil
}

func (g *grantStore) valid(token, user, sid string, now time.Time) bool {
	g.Lock()
	defer g.Unlock()
	grant, ok := g.grants[token]
	if !ok || !now.Before(grant.expires) {
		delete(g.grants, token)
		return false
	}
	return grant.user == user && grant.sid == sid
}

func (g *grantStore) revoke(token string) {
	g.Lock()
	delete(g.grants, token)
	g.Unlock()
}
