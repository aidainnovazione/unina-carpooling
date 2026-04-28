package identity

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

type CasdoorIdentityProvider struct {
	endpoint     string
	clientId     string
	clientSecret string
}

type casdoorUserResponse struct {
	Status string       `json:"status"`
	Msg    string       `json:"msg"`
	Data   casdoorUser  `json:"data"`
}

type casdoorUser struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

func NewCasdoorIdentityProvider(endpoint, clientId, clientSecret, org, app string) (*CasdoorIdentityProvider, error) {
	return &CasdoorIdentityProvider{
		endpoint:     endpoint,
		clientId:     clientId,
		clientSecret: clientSecret,
	}, nil
}

func (c *CasdoorIdentityProvider) GetUserInfo(org, username string) (*UserInfo, error) {
	apiURL := fmt.Sprintf("%s/api/get-user?id=%s/%s",
		c.endpoint, url.QueryEscape(org), url.QueryEscape(username))

	req, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.clientId, c.clientSecret)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result casdoorUserResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if result.Status != "ok" {
		return nil, fmt.Errorf("casdoor: %s", result.Msg)
	}

	return &UserInfo{
		Username: result.Data.Name,
		Email:    result.Data.Email,
		Phone:    result.Data.Phone,
	}, nil
}
