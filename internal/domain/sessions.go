package domain

type SessionStatus string

const (
	Active  SessionStatus = "active"
	Revoked SessionStatus = "revoked"
	Expired SessionStatus = "expired"
)
