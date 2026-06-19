# SignFlow — Project Explanation

> Interview-style walkthrough covering architecture, design decisions, data flow, and production considerations.

---

## 1. What is this project?

SignFlow is a **full-stack electronic signature platform** built entirely from scratch in Go — no DocuSign API, no third-party signing service. It replicates the core product experience of DocuSign:

- Users upload PDF documents and define who needs to sign them
- Recipients receive a unique link and sign directly in their browser by drawing on a canvas
- The system enforces signing order, tracks every action, and produces a final signed PDF with signatures visually overlaid at the correct positions

The entire backend is a single Go binary with no external runtime dependencies. The frontend is vanilla HTML, CSS, and JavaScript — no React, no build step, no CDN except PDF.js for document rendering.

---

## 2. Tech Stack Choices

| Layer | Technology | Why |
|---|---|---|
| Language | Go 1.21 | Statically typed, compiles to a single binary, excellent stdlib for HTTP and JSON |
| Router | `go-chi/chi` | Lightweight, idiomatic, supports URL params like `{id}` and `{token}` without bloat |
| Database | SQLite via `modernc.org/sqlite` | Pure-Go driver (no CGO), zero-config, perfect for a self-contained app |
| Auth | HMAC-SHA256 JWT (manual) + bcrypt | No JWT library needed beyond standard crypto; bcrypt for safe password storage |
| PDF rendering | PDF.js (browser, CDN) | Renders any PDF natively in the browser; lets us overlay fields as HTML divs |
| PDF generation | `pdfcpu` | Pure-Go PDF manipulation; used to stamp signature images onto the final document |
| Frontend | Vanilla JS + Fetch API | No framework overhead; the pages are simple enough that jQuery-era patterns work fine |

---

## 3. Database Schema

Five tables cover the entire domain:

```
users           — accounts (email, bcrypt password hash)
envelopes       — a signing package: title, owner, status, uploaded PDF path
recipients      — who needs to sign (name, email, sign order, unique token, status)
fields          — where to sign on which page (type, page, x%, y%, width%, height%, value)
audit_events    — append-only log of every action on every envelope
```

**Key design decisions:**

- **Fields store position as percentages (0–100)**, not pixels. This makes positions resolution-independent — the same coordinates work whether the PDF is rendered at 800px or 1600px wide.
- **Recipients have a unique `token` (UUID)** — this is their signing credential. They need no account; the URL itself is the authentication.
- **`sign_order`** enables sequential signing: recipient 2 cannot sign until recipient 1 has completed.
- **`audit_events` is append-only** — nothing is ever updated or deleted from it. This creates a tamper-evident record of the envelope's lifecycle.

---

## 4. Authentication

### For account holders (JWT)
- **Register**: email + password → bcrypt hash stored → JWT issued
- **Login**: bcrypt compare → JWT issued
- **JWT format**: HMAC-SHA256, claims `{sub: userID, exp: now+24h}`, signed with `JWT_SECRET` env var
- The token is stored in `localStorage` and sent as `Authorization: Bearer <token>` on every API call
- A `AuthMiddleware` chi middleware extracts and verifies the token before protected handlers run

### For recipients (token-in-URL)
- No account needed. The signing URL is `http://localhost:8080/sign/{token}`
- The token is a UUID generated when the recipient is added to an envelope
- Public API endpoints (`GET/POST /api/sign/{token}`) look up the recipient by token — if the token exists and the envelope is in a signable state, the request is allowed

This two-track auth model is exactly how DocuSign works: senders have accounts, signers just need the link.

---

## 5. Complete User Flow

### Sender side

**Step 1 — Upload**
The sender fills in a title, message, and uploads a PDF. The frontend sends a `multipart/form-data` POST to `/api/envelopes`. The handler saves the file to `uploads/{uuid}.pdf` and creates an envelope record with status `draft`.

**Step 2 — Add Recipients**
For each recipient the sender adds (name, email, sign order), the frontend POSTs to `/api/envelopes/{id}/recipients`. A UUID token is generated for each. No email is sent yet — that happens on Send.

**Step 3 — Place Fields**
This is the most technically interesting UI piece. The frontend:
1. Fetches the PDF and renders each page to a `<canvas>` using PDF.js
2. Each canvas is wrapped in a `position: relative` container
3. The sender drags field types (Signature, Initials, Date, Text) from a sidebar toolbar and drops them onto the page
4. Each dropped field becomes an absolutely-positioned `<div>` — its position is calculated as a percentage of the canvas dimensions
5. A color is assigned per recipient so it's visually clear who needs to fill what
6. Each field is POSTed to `/api/envelopes/{id}/fields` with `{type, page, x, y, width, height, recipient_id}`

**Send**
When the sender clicks "Send Envelope", the frontend POSTs to `/api/envelopes/{id}/send`. The handler:
- Validates at least one recipient exists
- Sets envelope status to `sent`
- Sets recipients with `sign_order = 1` to status `sent` (activating them)
- Logs a `sent` audit event

The sender then copies the signing links from the envelope detail page and shares them manually (email, Slack, etc.).

---

### Recipient side

The recipient opens `/sign/{token}`. This is a fully public page — no login, no cookie.

1. `GET /api/sign/{token}` returns the envelope info, the recipient's assigned fields, and their current status
2. PDF pages are rendered with PDF.js
3. Fields the recipient must complete are overlaid at their stored percentage positions — converted back to `left: x%`, `top: y%` CSS on the canvas container
4. **Signature/Initials fields**: clicking opens a modal with an HTML5 Canvas signature pad. The user draws with mouse or touch. `requestPointerLock` is used for smooth cursor tracking. On "Accept", `canvas.toDataURL('image/png')` captures the drawing as a base64 PNG data URL and stores it as the field's value.
5. **Date fields**: auto-populate with today's date
6. **Text fields**: inline `<input>` element
7. On "Submit", `POST /api/sign/{token}` sends `{fields: [{id, value}]}` — the values are the drawn signatures or text

The sign handler:
- Saves each field value to the `fields` table
- Marks the recipient as `signed` with timestamp and IP address
- Logs a `signed` audit event
- Checks if all recipients have signed → if yes, marks envelope `completed` and logs a `completed` event
- Otherwise, finds the next `sign_order` group and sets those recipients to `sent`

---

## 6. Signed PDF Generation

When the envelope is completed, `GET /api/envelopes/{id}/download` generates the final PDF on the fly:

1. **Read page dimensions** using pdfcpu's `api.PageDimsFile` — this gives us each page's width and height in PDF points (1 pt = 1/72 inch)
2. **For each signature/initials field** that has a value:
   - Decode the base64 PNG string back to bytes
   - Write to a temp file
   - Convert the field's percentage position to absolute PDF points:
     ```
     pdfX = (x / 100) * pageWidth
     pdfY = pageHeight - (y / 100) * pageHeight - fieldHeightPts  // flip Y axis
     ```
     The flip is required because PDF coordinates originate at bottom-left while browser coordinates originate at top-left.
   - Stamp the image onto the correct page using pdfcpu's watermark API
3. **For text/date fields**, use pdfcpu's text watermark to write the value at the same converted position
4. Stream the resulting PDF bytes back as `application/pdf`

---

## 7. Audit Trail

Every meaningful event is written to `audit_events`:

| Action | When |
|---|---|
| `created` | Envelope saved as draft |
| `sent` | Sender clicks Send |
| `viewed` | Recipient opens the signing page |
| `signed` | Recipient submits their fields |
| `declined` | Recipient clicks Decline |
| `completed` | Last recipient signs |
| `voided` | Sender voids the envelope |

The audit log is displayed as a timeline on the envelope detail page. Because it is append-only, it provides a non-repudiable history that could be used as legal evidence.

---

## 8. Frontend Architecture

The frontend is **server-rendered pages with client-side data fetching** — not a SPA, but not fully server-rendered either. Each HTML file is a standalone page that:

1. Checks for a JWT in `localStorage` on load
2. Fetches its data from the API with `Authorization: Bearer <token>`
3. Builds the DOM programmatically in JS

`static/js/api.js` is a thin wrapper that attaches the auth header to every fetch call and handles 401 responses by redirecting to login.

The most complex JS file is `send.js` (~400 lines):
- Manages the 3-step wizard state machine
- Integrates PDF.js for rendering
- Implements drag-and-drop field placement with mouse event tracking
- Assigns recipient colors and renders color-coded field previews
- Coordinates API calls in sequence (create envelope → add recipients → add fields → send)

`sign.js` (~350 lines):
- Signature canvas with mouse and touch event support
- Field overlay positioning from percentage to CSS
- Modal management for signature capture
- Validation before submit (all required fields must have values)

---

## 9. Security Model

| Threat | Mitigation |
|---|---|
| Password theft | bcrypt with cost factor 10 — brute-force infeasible |
| JWT forgery | HMAC-SHA256 with server-side secret; no algorithm confusion possible |
| Signing without authorization | Each recipient has a UUID token; UUID v4 has 122 bits of entropy — not guessable |
| XSS via field values | `textContent` used everywhere in JS, never `innerHTML` with unsanitized data |
| Signing out of order | Handler checks `sign_order`; only the lowest active order can currently sign |
| Re-signing a completed envelope | Handler checks recipient status is `pending` or `sent` before accepting submission |
| Accessing another user's envelope | All authenticated handlers verify `envelope.owner_id == logged_in_user_id` |

---

## 10. API Design

The API follows REST conventions throughout:

```
POST   /api/auth/register             → 201 {id, email, name, token}
POST   /api/auth/login                → 200 {id, email, name, token}

GET    /api/envelopes                 → 200 [{envelope}]
POST   /api/envelopes                 → 201 {envelope}   (multipart)
GET    /api/envelopes/{id}            → 200 {envelope, recipients, fields}
DELETE /api/envelopes/{id}            → 204
POST   /api/envelopes/{id}/send       → 200
POST   /api/envelopes/{id}/void       → 200
GET    /api/envelopes/{id}/document   → PDF bytes
GET    /api/envelopes/{id}/download   → signed PDF bytes
GET    /api/envelopes/{id}/audit      → 200 [{event}]

POST   /api/envelopes/{id}/recipients        → 201 {recipient}
DELETE /api/envelopes/{id}/recipients/{rid}  → 204
POST   /api/envelopes/{id}/fields            → 201 {field}
DELETE /api/envelopes/{id}/fields/{fid}      → 204

GET    /api/sign/{token}              → 200 {envelope, recipient, fields}
GET    /api/sign/{token}/document     → PDF bytes
POST   /api/sign/{token}             → 200   (submit signatures)
POST   /api/sign/{token}/decline      → 200
```

All error responses are JSON: `{"error": "human-readable message"}`.

---

## 11. What I Would Add for Production

1. **Email notifications** — SMTP/SendGrid to actually deliver signing links to recipients automatically on Send, and notify the sender when each person completes
2. **Persistent storage** — swap `uploads/` for S3 or GCS; SQLite for PostgreSQL
3. **HTTPS** — required for legally valid electronic signatures in most jurisdictions; add via `autocert` or a reverse proxy
4. **Webhook events** — POST to a configured URL on `signed` / `completed` so downstream systems (CRMs, ERPs) can react in real time
5. **Template library** — save frequently used field layouts as reusable templates
6. **In-person signing mode** — kiosk flow where the sender hands the device to the recipient (no email link needed)
7. **Certificate of completion** — append a summary page to the signed PDF listing each signer's name, email, IP, timestamp, and signature image
8. **Rate limiting** — per-IP and per-user limits on signing attempts to prevent token enumeration
9. **Field validation rules** — required vs optional, min/max length for text fields, date format constraints
10. **Bulk send** — send one document to many independent signers simultaneously (like DocuSign's PowerForms)

---

## 12. Key Interview Takeaways

- **Zero external services required** — the entire app runs with `go run .` and nothing else. No database server, no message queue, no cloud storage.
- **Coordinate system translation** — storing field positions as percentages and converting between browser pixels, CSS layout, and PDF points at the right moments is a real geometric challenge that this app solves correctly.
- **Two-party auth model** — the distinction between JWT-authenticated senders and token-authenticated recipients is a deliberate design that mirrors how real e-signature products work.
- **Sequential signing enforcement** — the state machine in the sign handler correctly gates each recipient behind the previous one's completion, handling arbitrary signing orders.
- **Append-only audit log** — treating the event log as immutable from day one is an architectural choice with real legal and compliance implications, not an afterthought.
