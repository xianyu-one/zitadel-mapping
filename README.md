# Zitadel Action V2: Flatten Roles Webhook

A lightweight, secure, and blazing-fast Go-based webhook for [Zitadel](https://zitadel.com/ "null") Action V2.

This microservice extracts complex, nested user grants/roles from Zitadel's payload and flattens them into simple string arrays (e.g., `["admin", "user"]`). It makes your Zitadel instance instantly compatible via OIDC with third-party applications like **Planka, Komga, Gitea, Nextcloud, Kanboard**, and many others that expect standard `groups` or `roles` claims.

## 📖 Background

By default, Zitadel issues roles in a nested JSON structure like this:

```
"urn:zitadel:iam:org:project:roles": {
  "planka-admin": {"domain": "sso.example.com"},
  "it-tools": {"domain": "sso.example.com"}
}
```

However, most standard OIDC client applications expect a flat array:

```
"groups": ["planka-admin", "it-tools"]
```

In Zitadel V4/V5, the legacy **Action V1 (embedded JavaScript/Goja)** is deprecated in favor of **Action V2 (External Webhooks)**. This repository provides a drop-in, production-ready Action V2 Webhook to handle this exact transformation securely.

## ✨ Features

- **Blazing Fast & Lightweight**: Written in pure Go, compiles to a tiny Docker image.
    
- **Highly Secure**: Fully implements Zitadel's JWT payload verification. It fetches Zitadel's public keys (JWKS) and rigorously verifies the signature of every incoming request.
    
- **Multi-Claim Support**: Can inject the flattened roles into multiple claim fields simultaneously (e.g., mapping to both `roles` and `groups` in one pass).
    
- **Zero-Downtime Key Rotation**: Automatically caches and refreshes Zitadel's JWKS in the background.
    
- **Internal Network Native**: Designed to run inside the same Docker network as Zitadel, avoiding public exposure and TLS certificate headaches.
    

## 🚀 Deployment (Docker Compose)

The recommended way to deploy this webhook is alongside your Zitadel instance using Docker Compose.

Add the following service to your existing Zitadel `docker-compose.yml`:

```
services:
  # ... your existing zitadel service ...

  action-webhook:
    build: ./webhook # Directory containing the Go code and Dockerfile
    restart: unless-stopped
    networks:
      - zitadel # Must be in the same network as your Zitadel container
    environment:
      # URL to fetch Zitadel's public keys. Use the internal HTTP address.
      - ZITADEL_JWKS_URL=http://zitadel:8080/oauth/v2/keys
      
      # IMPORTANT: If Zitadel returns 404 for internal requests, set this to your public Zitadel domain
      # The Go app will forge the Host header to trick Zitadel into recognizing the tenant.
      - ZITADEL_INSTANCE_HOST=sso.your-domain.com
      
      # Comma-separated list of claim names to inject the flattened roles into.
      - CLAIM_NAME=roles,groups
    depends_on:
      zitadel:
        condition: service_healthy

networks:
  zitadel:
    driver: bridge
```

## ⚙️ Zitadel Configuration Guide (Crucial!)

Once the container is running, you must configure Zitadel to use it. **Please follow these steps carefully, as Action V2 is very strict about its configuration.**

### 1. Create the Target

1. Go to **Zitadel Console** -> Your Instance -> **Actions** -> **Targets**.
    
2. Click **New**.
    
3. **Name**: `mapping_roles` (or any name you prefer).
    
4. **Endpoint**: `http://action-webhook:8081/action/flat-roles` _(Use the internal Docker DNS name)_.
    
5. **Type**: **`REST Call`** (⚠️ **CRITICAL**: Do _NOT_ select `REST Webhook`. If you select Webhook, Zitadel will ignore the response data!).
    
6. **Payload Type**: **`JSON Web Token (JWT)`** (⚠️ **CRITICAL**: The Go app strictly requires a signed JWT to ensure security. It will reject plain JSON).
    
7. **Timeout**: `10s`.
    
8. Click **Save**.
    

### 2. Create the Executions

To ensure the roles are injected into both the Access Token and the UserInfo endpoint (used by apps like Planka), you should create two executions.

1. Go to **Actions** -> **Executions** -> Click **New**.
    
2. **Condition**: Select **`Function`**.
    
3. **Target**: Select your `mapping_roles` target.
    
4. **Function Name**: Select **`preuserinfo`**.
    
5. Repeat the process and create a second execution for **`preaccesstoken`**.
    

## 🧐 How it works

1. An OIDC client requests a login.
    
2. Zitadel pauses token generation and sends a POST request to our Webhook. The payload is a signed JWT.
    
3. The Go app intercepts the request, overrides the `Host` header (if configured), and fetches Zitadel's public keys (JWKS) to verify the JWT signature.
    
4. It parses the nested `user_grants` or `userinfo` objects from the payload.
    
5. It extracts all role strings, deduplicates them, and packages them into the strict `appendClaims` array format required by Zitadel V2:
    
    ```
    {
      "append_claims": [
        {"key": "roles", "value": ["admin", "user"]},
        {"key": "groups", "value": ["admin", "user"]}
      ]
    }
    ```
    
6. Zitadel receives the response and seamlessly injects the custom claims into the final OIDC token/userinfo response.