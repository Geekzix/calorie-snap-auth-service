# Registration OTP flow

OTP routes are under `/api/v1/auth`. Use HTTPS outside local development.

```mermaid
sequenceDiagram
    participant C as Client
    participant A as Auth API
    participant D as PostgreSQL
    participant N as Notification sender
    C->>A: POST /check-email
    A->>D: Look up normalized email
    A-->>C: {exists:false}
    C->>A: POST /register/request-otp
    A->>D: Check resend limits; save HMAC and expiry
    A->>N: Send code over selected channel
    N-->>C: OTP
    C->>A: POST /register/verify-otp
    A->>D: HMAC submitted code; compare; consume challenge
    A-->>C: Short-lived registration_token
    C->>A: POST /register with token and account fields
    A->>D: Consume token and create account in one transaction
    A-->>C: 201 Created
```

## 1. Check email

`POST /api/v1/auth/check-email`

```json
{"email":"person@example.com"}
```

Returns `{"exists":false}` when the address is available. The OTP request checks again to avoid relying on a stale check.

## 2. Request or resend a code

`POST /api/v1/auth/register/request-otp`

```json
{"purpose":"register","channel":"email","destination":"person@example.com"}
```

`channel` can be `email`, `sms`, or `push`. The destination is normalized, then the service serializes requests for that destination, checks configured resend limits and lockout, invalidates the previous challenge, and stores a new challenge. The database stores an HMAC-SHA-256 of the code, not the code. The notification sender receives the plaintext code to deliver it.

## 3. Verify the code

`POST /api/v1/auth/register/verify-otp`

```json
{"purpose":"register","channel":"email","destination":"person@example.com","code":"012345"}
```

The server recomputes `HMAC-SHA-256(OTP_HMAC_KEY, purpose || NUL || channel || NUL || destination || NUL || code)` and compares it in constant time with the stored value. A wrong code increments attempts; an expired, exhausted, or used challenge is rejected. A valid code is consumed and returns a short-lived, single-use `registration_token`.

## 4. Register

`POST /api/v1/auth/register`

```json
{
  "email":"person@example.com",
  "phone":"09123456789",
  "display_name":"Person Example",
  "password":"Strong-pass1",
  "registration_token":"<token returned by verify-otp>"
}
```

The grant must match the verified email or phone destination. For push, pass the exact device destination as `verification_destination`. Token consumption and user creation share a transaction, so the token cannot be replayed. Email-channel verification marks the user email verified.

## Settings and delivery

Set `OTP_HMAC_KEY` to stable random secret material (`openssl rand -hex 32`). `OTP_TTL`, `OTP_MAX_ATTEMPTS`, `OTP_RESEND_LIMIT`, `OTP_RESEND_WINDOW`, `OTP_LOCK_DURATION`, and `REGISTRATION_TOKEN_TTL` are loaded through `config.OTP`. The current `mock` sender logs codes only in development; production startup rejects mock delivery until a real channel provider is wired.
