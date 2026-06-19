# SignFlow

A self-hosted electronic signature platform built in Go. Upload PDFs, place signature fields visually, send signing links to recipients, and get back a completed PDF — no DocuSign account or external API required.

![Sign In](https://img.shields.io/badge/Go-1.21-blue) ![SQLite](https://img.shields.io/badge/Database-SQLite-green) ![License](https://img.shields.io/badge/License-MIT-gray)

---

## Features

- **Document upload** — upload any PDF as the document to be signed
- **Visual field placement** — drag signature, initials, date, and text fields onto PDF pages
- **Multi-recipient signing** — add multiple signers with a configurable signing order
- **No-account signing** — recipients sign via a unique link, no registration needed
- **Signature canvas** — recipients draw their signature with mouse or touch
- **Sequential signing** — each recipient is notified only after the previous one completes
- **Signed PDF download** — completed PDF with signatures stamped at the correct positions
- **Audit trail** — every action logged with timestamp and IP address

---

## Quick Start

### Prerequisites

- [Go 1.21+](https://go.dev/dl/)
- No other dependencies — SQLite is bundled as a pure-Go driver

### Run locally

```bash
git clone https://github.com/kevin19661960-jpg/signflow-go.git
cd signflow-go
go run .
```

Open **http://localhost:8080** in your browser.

### Optional environment variables

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | HTTP port to listen on |
| `JWT_SECRET` | `change-me-in-prod` | Secret key for signing JWT tokens — **change this in production** |

```bash
JWT_SECRET=my-secret-key PORT=3000 go run .
```

---

## How to Use

### 1. Create an account

Go to **http://localhost:8080** and click **Create Account**.

Fill in your name, email, and password, then click **Create Account**. You'll be taken to your dashboard automatically.

---

### 2. Create a new envelope

Click **New Envelope** on the dashboard. The creation flow has three steps.

---

#### Step 1 — Upload Document

- Give your envelope a **title** (e.g. "Employment Agreement")
- Add an optional **message** that recipients will see
- Click **Choose PDF** and select a PDF file from your computer
- Click **Next: Add Recipients**

---

#### Step 2 — Add Recipients

Add everyone who needs to sign the document.

- Enter the recipient's **name** and **email**
- Set the **Sign Order** — recipients with order `1` sign first, then `2`, and so on. Use the same number for people who can sign in parallel.
- Click **Add Recipient** to add them to the list
- Repeat for all signers
- Click **Next: Place Fields** when done

> **Tip:** You can have as many recipients as you need. The signing order controls the sequence — recipient 2 only receives their link after recipient 1 has signed.

---

#### Step 3 — Place Fields

This step lets you mark exactly where each person needs to sign on the document.

1. **Select a recipient** from the colored buttons on the left panel — their color shows which fields belong to them
2. **Select a field type** from the toolbar:
   - **Signature** — a drawn signature
   - **Initials** — short initials
   - **Date** — auto-fills with the signing date
   - **Text** — free-form text input
3. **Click on a page** to drop the field at that location — you can also drag to reposition it
4. Repeat for all recipients and all required fields
5. Click **Send Envelope** when done

> **Tip:** Each recipient must have at least one field before you can send.

---

### 3. Share the signing links

After sending, you'll be taken to the **Envelope Detail** page.

Under the **Recipients** section, each person has a **Copy Link** button. Share that link with the recipient via email, Slack, or any other channel — they do not need a SignFlow account.

---

### 4. Recipient signs the document

When a recipient opens their signing link they will see:

1. The document rendered in the browser (no PDF app needed)
2. Their assigned fields highlighted in yellow
3. A **Submit Signature** button at the bottom

**To sign a signature or initials field:**
- Click the field
- A signature pad modal opens
- Draw your signature with your mouse or finger (touch supported)
- Click **Clear** to start over, or **Accept** to confirm
- The signature preview appears in the field

**Date fields** auto-fill with today's date.

**Text fields** are inline — just click and type.

Once all required fields are filled, click **Submit Signature**. A confirmation screen confirms the signing was successful.

**To decline:** click the **Decline to Sign** link at the bottom of the page. The sender will be notified.

---

### 5. Track progress

Back on the **Envelope Detail** page you can see:

- **Status badge** — Draft / Sent / Completed / Voided / Declined
- **Recipients table** — each recipient's current status and when they signed
- **Audit Trail** — a full timeline of every action on the envelope
- **Download** button — appears when all recipients have signed; downloads the final PDF with signatures overlaid

---

### 6. Void an envelope

If you need to cancel a sent envelope, open the **Envelope Detail** page and click **Void Envelope**. The envelope is permanently cancelled and recipients can no longer sign.

---

## Project Structure

```
signflow-go/
├── main.go                        ← HTTP server, all route registrations
├── go.mod / go.sum
├── internal/
│   ├── auth/jwt.go                ← JWT signing/verification, bcrypt helpers
│   ├── db/db.go                   ← SQLite schema + query helpers
│   └── handlers/
│       ├── auth.go                ← Register, login, /me
│       ├── envelope.go            ← Envelope CRUD, recipients, fields, send, void
│       ├── sign.go                ← Public signing endpoints (no auth needed)
│       ├── pdf.go                 ← Serve raw PDF + generate signed PDF
│       └── middleware.go          ← JWT auth middleware
├── frontend/
│   ├── index.html                 ← Login / Register
│   ├── dashboard.html             ← Envelope list
│   ├── send.html                  ← 3-step envelope creation wizard
│   ├── envelope.html              ← Detail, audit trail, download
│   └── sign.html                  ← Recipient signing page (public)
├── static/
│   ├── css/app.css
│   └── js/
│       ├── api.js                 ← Fetch wrapper with auth header
│       ├── dashboard.js
│       ├── send.js                ← PDF viewer + drag-and-drop field placement
│       ├── envelope.js
│       └── sign.js                ← Signature canvas + field submission
├── data/                          ← SQLite database (auto-created)
└── uploads/                       ← Uploaded PDFs (auto-created)
```

---

## API Reference

All authenticated endpoints require `Authorization: Bearer <token>` in the request header. The token is returned from `/api/auth/login` and `/api/auth/register`.

### Auth

| Method | Endpoint | Auth | Description |
|---|---|---|---|
| POST | `/api/auth/register` | No | Create account |
| POST | `/api/auth/login` | No | Login |
| GET | `/api/auth/me` | Yes | Get current user |

### Envelopes

| Method | Endpoint | Auth | Description |
|---|---|---|---|
| GET | `/api/envelopes` | Yes | List all envelopes |
| POST | `/api/envelopes` | Yes | Create envelope (multipart: `file`, `title`, `message`) |
| GET | `/api/envelopes/{id}` | Yes | Get envelope with recipients and fields |
| DELETE | `/api/envelopes/{id}` | Yes | Delete a draft envelope |
| POST | `/api/envelopes/{id}/send` | Yes | Send envelope to recipients |
| POST | `/api/envelopes/{id}/void` | Yes | Void a sent envelope |
| GET | `/api/envelopes/{id}/document` | Yes | Stream the original PDF |
| GET | `/api/envelopes/{id}/download` | Yes | Stream the completed signed PDF |
| GET | `/api/envelopes/{id}/audit` | Yes | Get audit trail events |

### Recipients & Fields

| Method | Endpoint | Auth | Description |
|---|---|---|---|
| POST | `/api/envelopes/{id}/recipients` | Yes | Add recipient (`name`, `email`, `sign_order`) |
| DELETE | `/api/envelopes/{id}/recipients/{rid}` | Yes | Remove recipient |
| POST | `/api/envelopes/{id}/fields` | Yes | Add field (`type`, `page`, `x`, `y`, `width`, `height`, `recipient_id`) |
| DELETE | `/api/envelopes/{id}/fields/{fid}` | Yes | Remove field |

### Signing (public — no auth)

| Method | Endpoint | Description |
|---|---|---|
| GET | `/api/sign/{token}` | Get envelope info and fields for this recipient |
| GET | `/api/sign/{token}/document` | Stream the PDF |
| POST | `/api/sign/{token}` | Submit signed fields (`{fields: [{id, value}]}`) |
| POST | `/api/sign/{token}/decline` | Decline to sign |

---

## For More Detail

See [EXPLANATION.md](EXPLANATION.md) for a deep-dive into the architecture, authentication model, coordinate system translation, signed PDF generation, and production considerations — written in interview style.
