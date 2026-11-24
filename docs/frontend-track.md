# Frontend track (deferred)

Do not mix these issues with Go API slices. Start after install/auth/library/dialogue APIs are stable enough for a thin client.

## Goals

- Landing for **754Studio** (new visual world; not a copy of the old Blade landing).
- Client cabinet against `/v1/*` APIs.
- Studio admin UI against `/v1/studio/*`.
- One-line embed:

```html
<script src="https://YOUR_HOST/install.js" data-key="INSTALL_KEY" async></script>
```

- Lawyer-authored offer / privacy / consent pages for the new legal entity.

## Suggested later issues

| ID | Title |
|----|-------|
| AIC-F1 | Landing 754Studio shell |
| AIC-F2 | Auth screens (register/login/reset) |
| AIC-F3 | Cabinet: sites, library, persona, test dialogue |
| AIC-F4 | Cabinet: threads, inquiries, notifications, billing |
| AIC-F5 | Studio admin UI |
| AIC-F6 | `install.js` Shadow DOM widget calling new install API |
| AIC-F7 | Legal pages (after lawyer texts) |

## Constraints

- Do not ship old `widget.js` / `w.js` unchanged.
- Do not paste old brand, teal/amber obligation as requirement, or old legal entity.
- Keep install as one async script tag.
