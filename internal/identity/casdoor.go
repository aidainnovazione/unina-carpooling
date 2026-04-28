package identity

import (
	"context"
	"fmt"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
)

// UserInfo struct is defined in identity_provider.go

// certificate is required by InitConfig, but if not used, pass an empty string
func InitCasdoor(endpoint, clientId, clientSecret, org, app string) {
	casdoorsdk.InitConfig(endpoint, clientId, clientSecret, "", org, app)
}

func GetUserInfo(ctx context.Context, username string) (*UserInfo, error) {
	user, err := casdoorsdk.GetUser(username)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, fmt.Errorf("user %s not found", username)
	}
	return &UserInfo{
		Username: user.Name,
		Email:    user.Email,
		Phone:    user.Phone,
	}, nil
}
