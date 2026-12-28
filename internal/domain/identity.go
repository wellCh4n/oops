package domain

import "time"

type User struct {
	ID          string
	CreatedTime time.Time
	Username    string
	Email       string
	Password    string
	Role        UserRole
	AccessToken *string
	Enabled     bool
}

type ExternalAccount struct {
	ID             string
	CreatedTime    time.Time
	UserID         string
	Email          string
	Provider       ExternalAccountProvider
	ProviderUserID string
}

type Namespace struct {
	ID          string
	CreatedTime time.Time
	Name        string
	Description string
}
