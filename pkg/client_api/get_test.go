package client_api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/knadh/koanf/providers/confmap"
	"github.com/sisukasco/commons/crypto"
	"github.com/sisukasco/henki/pkg/client_api"
	"github.com/sisukasco/henki/pkg/service"
	dtesting "github.com/sisukasco/henki/pkg/testing"
	"github.com/sisukasco/henki/pkg/usersvc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var svc *service.Service

// clientKey signs for the API client "testclient", which the service is told
// to trust.
var clientKey string

func TestMain(m *testing.M) {
	dtesting.InitService(m, "../../conf-dev.yaml", func(s *service.Service) {
		svc = s
		keys := crypto.GeneratePKCKeys()
		clientKey = keys.PrivateKey
		err := s.Konf.Load(confmap.Provider(map[string]interface{}{
			"apiClients.testclient.verificationKey": keys.PublicKey,
		}, "."), nil)
		if err != nil {
			panic(err)
		}
	}, func() {})
}

func getUser(t *testing.T, ca *client_api.ClientApi, userID string, key string) *httptest.ResponseRecorder {
	params := &client_api.GetUserRequest{Client: "testclient", UserID: userID, APIKey: "testclient"}
	body, err := json.Marshal(params)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/client/get/user", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		sig, err := crypto.GenerateSignature(params, key)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Signature "+sig)
	}
	w := httptest.NewRecorder()
	ca.GetUser(w, req)
	return w
}

// A client that emails the user without being asked, such as a new form's
// default notification, has to know whether the address is confirmed
// (simfatic/dockform#83).
func TestGetUserSaysWhetherTheEmailIsConfirmed(t *testing.T) {
	usvc := usersvc.New(svc)
	ca := client_api.NewClientApi(svc, usvc)

	user, err := dtesting.SignupUser(t, svc)
	require.NoError(t, err)

	w := getUser(t, ca, user.ID, clientKey)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	// The field is there and false, not left out.
	raw := map[string]interface{}{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
	assert.Equal(t, false, raw["email_confirmed"], "a new sign-up is not confirmed")
	assert.Equal(t, user.Email, raw["email"])

	require.NoError(t, svc.DB.Q.ConfirmUserEmailByID(context.Background(), user.ID))

	w = getUser(t, ca, user.ID, clientKey)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	resp := &client_api.GetUserResponse{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), resp))
	assert.True(t, resp.EmailConfirmed)
	assert.Equal(t, user.Email, resp.Email)
}

func TestGetUserNeedsTheClientsSignature(t *testing.T) {
	usvc := usersvc.New(svc)
	ca := client_api.NewClientApi(svc, usvc)

	user, err := dtesting.SignupUser(t, svc)
	require.NoError(t, err)

	w := getUser(t, ca, user.ID, "")
	assert.Equal(t, http.StatusForbidden, w.Code)

	w = getUser(t, ca, user.ID, crypto.GeneratePKCKeys().PrivateKey)
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.NotContains(t, w.Body.String(), user.Email)
}
