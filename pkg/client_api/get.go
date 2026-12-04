package client_api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/sisukasco/commons/crypto"
	"github.com/sisukasco/commons/http_utils"
)

type GetUserRequest struct {
	Client string `json:"client"`
	UserID string `json:"user_id"`
	APIKey string `json:"api_key"`
}

type GetUserResponse struct {
	Email     string `json:"email"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	// EmailConfirmed is true when the user has proved the address is theirs:
	// by the link in the confirmation email, or by signing up with Google.
	// A client that acts on the address without the user asking, such as a
	// form that starts emailing its owner, must look at it first
	// (simfatic/dockform#83).
	EmailConfirmed bool `json:"email_confirmed"`
}

func (ca *ClientApi) GetUser(w http.ResponseWriter, r *http.Request) {
	http_utils.HandleCall(ca.handleGetUser, w, r)
}

func (ca *ClientApi) VerifyClientRequest(clientName string, r *http.Request, message interface{}) error {

	signx, err := http_utils.ExtractSignature(r)
	if err != nil {
		return http_utils.ForbiddenError("Signature is required for this request")
	}
	log.Printf("VerifyClientRequest clientName %s", clientName)
	clientKey := "apiClients." + clientName

	if !ca.svc.Konf.Exists(clientKey) {
		log.Printf("VerifyClientRequest config client key does not exist. %v", clientKey)
		return http_utils.ForbiddenError("Client name is not recognised " + clientName)
	}

	verificationKey := ca.svc.Konf.String(clientKey + ".verificationKey")
	if len(verificationKey) < 5 {
		log.Printf("verificationKey is empty! ")
		return errors.New("client signature is not set. ")
	}

	err = crypto.VerifySignature(message, verificationKey, signx)
	if err != nil {
		log.Printf("VerifySignature failed.")
		return http_utils.ForbiddenError("Bad signature for this request").WithInternalError(err)
	}

	return nil
}

func (ca *ClientApi) handleGetUser(w http.ResponseWriter,
	r *http.Request) (interface{}, error) {

	ur := &GetUserRequest{}

	jsonDecoder := json.NewDecoder(r.Body)
	defer r.Body.Close()

	err := jsonDecoder.Decode(ur)
	if err != nil {
		return nil, err
	}

	err = ca.VerifyClientRequest(ur.Client, r, ur)
	if err != nil {
		return nil, err
	}
	user, err := ca.svc.DB.Q.GetUser(r.Context(), ur.UserID)
	if err != nil {
		return nil, err
	}

	resp := &GetUserResponse{
		Email:          user.Email,
		FirstName:      user.FirstName,
		LastName:       user.LastName,
		EmailConfirmed: user.ConfirmedAt.Valid,
	}

	return resp, nil
}
