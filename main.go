package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v2"
	"github.com/golang-jwt/jwt/v5"
)

type AppendClaim struct {
	Key   string      `json:"key"`
	Value interface{} `json:"value"`
}

type ActionResponse struct {
	AppendClaims []*AppendClaim `json:"append_claims,omitempty"`
}

// ==========================================

type hostHeaderTransport struct {
	Transport http.RoundTripper
	Host      string
}

func (t *hostHeaderTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Host = t.Host
	return t.Transport.RoundTrip(req)
}

var jwks *keyfunc.JWKS

func initJWKS() {
	jwksURL := os.Getenv("ZITADEL_JWKS_URL")
	if jwksURL == "" {
		jwksURL = "http://zitadel:8080/oauth/v2/keys"
	}

	targetHost := os.Getenv("ZITADEL_INSTANCE_HOST")
	customTransport := http.DefaultTransport
	if targetHost != "" {
		customTransport = &hostHeaderTransport{
			Transport: http.DefaultTransport,
			Host:      targetHost,
		}
	}

	options := keyfunc.Options{
		Client: &http.Client{
			Transport: customTransport,
			Timeout:   time.Second * 10,
		},
		RefreshInterval:  time.Hour,
		RefreshRateLimit: time.Minute * 5,
		RefreshTimeout:   time.Second * 10,
	}

	var err error
	jwks, err = keyfunc.Get(jwksURL, options)
	if err != nil {
		log.Fatalf("Failed to create JWKS from resource at the given URL: %v", err)
	}
}

func flatRolesHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Unable to read body", http.StatusBadRequest)
		return
	}

	tokenString := strings.Trim(string(bodyBytes), `"`)

	var claims jwt.MapClaims
	token, err := jwt.ParseWithClaims(tokenString, &claims, jwks.Keyfunc)

	if err != nil || !token.Valid {
		log.Printf("❌ Failed to verify JWT: %v", err)
		http.Error(w, "Unauthorized: Invalid token signature", http.StatusUnauthorized)
		return
	}

	var allRoles []string

	if userGrants, ok := claims["user_grants"].([]interface{}); ok {
		for _, g := range userGrants {
			if grantMap, ok := g.(map[string]interface{}); ok {
				if roles, ok := grantMap["roles"].([]interface{}); ok {
					for _, r := range roles {
						if roleStr, ok := r.(string); ok {
							allRoles = append(allRoles, roleStr)
						}
					}
				}
			}
		}
	}

	if len(allRoles) == 0 {
		if userInfo, ok := claims["userinfo"].(map[string]interface{}); ok {
			if rolesMap, ok := userInfo["urn:zitadel:iam:org:project:roles"].(map[string]interface{}); ok {
				for roleName := range rolesMap {
					allRoles = append(allRoles, roleName)
				}
			}
		}
	}

	uniqueRoles := make(map[string]bool)
	var finalRoles []string
	for _, r := range allRoles {
		if !uniqueRoles[r] {
			uniqueRoles[r] = true
			finalRoles = append(finalRoles, r)
		}
	}

	// 🚨 支持通过逗号分隔多个 Claim Name (例如: "roles,groups")
	claimNamesEnv := os.Getenv("CLAIM_NAME")
	if claimNamesEnv == "" {
		claimNamesEnv = "roles"
	}
	claimNames := strings.Split(claimNamesEnv, ",")

	if len(finalRoles) > 0 {
		var appendClaims []*AppendClaim

		// 循环为每个声明名称组装数组
		for _, name := range claimNames {
			cleanName := strings.TrimSpace(name)
			if cleanName != "" {
				appendClaims = append(appendClaims, &AppendClaim{
					Key:   cleanName,
					Value: finalRoles,
				})
			}
		}

		log.Printf("✅ Successfully flattened %d roles into claims: %v", len(finalRoles), claimNamesEnv)

		respPayload := ActionResponse{
			AppendClaims: appendClaims,
		}

		respBytes, _ := json.Marshal(respPayload)
		log.Printf("📤 [DEBUG] Sending MULTI-CLAIM response back: %s", string(respBytes))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(respBytes)
		return
	}

	log.Println("⚠️ Webhook triggered, but NO roles were found in user_grants or userinfo!")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{}`))
}

func main() {
	initJWKS()
	http.HandleFunc("/action/flat-roles", flatRolesHandler)
	port := "8081"
	log.Printf("Zitadel Secure JWT Webhook Server is listening on port %s...", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
