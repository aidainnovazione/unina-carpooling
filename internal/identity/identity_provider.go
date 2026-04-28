package identity

type UserInfo struct {
	Username string
	Email    string
	Phone    string
}

type IdentityProvider interface {
	GetUserInfo(org, username string) (*UserInfo, error)
}
